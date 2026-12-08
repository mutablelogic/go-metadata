package subtitle

import (
	"bufio"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	// Packages
	charmap "golang.org/x/text/encoding/charmap"
	unicode "golang.org/x/text/encoding/unicode"
	transform "golang.org/x/text/transform"
)

////////////////////////////////////////////////////////////////////////////////
// TYPES

// Reader reads the cues of subtitles, in SubRip or WebVTT format, a cue at
// a time. It's lenient, as subtitles are often written by hand: the text
// can be UTF-8, UTF-16 with a byte order mark, or Windows-1252, a cue can
// follow another without a blank line, and a cue whose end can't be read
// has an end of zero.
type Reader struct {
	scanner *bufio.Scanner
	format  Format
	line    int      // The lines read
	cue     *Cue     // The cue being read, or nil
	lines   []string // Its lines of text
	id      string   // The line before a cue's timing, which is its id
	skip    bool     // In a WebVTT block which isn't a cue, until a blank line
}

////////////////////////////////////////////////////////////////////////////////
// GLOBALS

const (
	// MaxLineSize is the longest line of subtitles which is read
	MaxLineSize = 1 << 20
)

// reTiming matches the timing of a cue, such as 00:01:02,500 -->
// 00:01:04,000, whose start and end are their hours, which WebVTT can leave
// out, minutes, seconds and milliseconds. A full stop is accepted for the
// comma, as some SubRip files have one, and the end, and a WebVTT cue's
// settings after it, are optional.
var reTiming = regexp.MustCompile(`^\s*(?:(\d+):)?(\d{1,2}):(\d{1,2})[,.](\d{1,3})\s*-->\s*(?:(?:(\d+):)?(\d{1,2}):(\d{1,2})[,.](\d{1,3}))?`)

// reNumber matches a SubRip cue's number
var reNumber = regexp.MustCompile(`^\s*\d+\s*$`)

// reVoice matches a WebVTT voice, which starts a cue's text, such as
// <v Fred> or <v.loud Fred>, and its end
var reVoice = regexp.MustCompile(`^<v(?:\.[^\s>]*)?\s+([^>]*)>`)

// reLanguage matches a WebVTT language span, which starts a cue's text,
// after its voice, such as <lang fr> or <lang.loud en-GB>
var reLanguage = regexp.MustCompile(`^<lang(?:\.[^\s>]*)?\s+([^\s>]+)\s*>`)

// reLanguageTag matches the start and end tags of a WebVTT language span
var reLanguageTag = regexp.MustCompile(`<lang[\s.>][^>]*>?|</lang\s*>`)

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

// NewReader returns a reader of the cues of the subtitles read from r
func NewReader(r io.Reader) *Reader {
	scanner := bufio.NewScanner(utf16Reader(r))
	scanner.Buffer(make([]byte, 0, 64*1024), MaxLineSize)
	return &Reader{scanner: scanner, format: SRT}
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC FUNCTIONS

// Parse returns the cues of the subtitles, in SubRip or WebVTT format, in
// the order they're in, as a Reader reads them
func Parse(r io.Reader) ([]Cue, error) {
	var cues []Cue
	reader := NewReader(r)
	for {
		cue, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return cues, nil
		} else if err != nil {
			return nil, err
		}
		cues = append(cues, *cue)
	}
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC METHODS

// Format returns the format of the subtitles: VTT once the WebVTT header
// is read, which is the first line, or else SRT
func (r *Reader) Format() Format {
	return r.format
}

// Next returns the next cue, or io.EOF when there are no more. A cue
// without text is skipped. Returns the error reading the subtitles, which
// is returned again by each call after it.
func (r *Reader) Next() (*Cue, error) {
	for r.scanner.Scan() {
		text := decode(r.scanner.Bytes())
		if r.line == 0 {
			text = strings.TrimPrefix(text, "\uFEFF")
			if text == "WEBVTT" || strings.HasPrefix(text, "WEBVTT ") || strings.HasPrefix(text, "WEBVTT\t") {
				r.format = VTT
			}
		}
		r.line++
		text = strings.TrimRight(text, " \t\r")

		// A WebVTT block which isn't a cue, a NOTE, STYLE or REGION, is
		// skipped to the blank line which ends it, whatever is in it
		if r.skip {
			r.skip = strings.TrimSpace(text) != ""
			continue
		} else if r.format == VTT && r.cue == nil && r.id == "" && isBlock(text) {
			r.skip = true
			continue
		}

		switch start, end, ok := parseTiming(text); {
		case ok:
			// A cue's number is on the line before its timing, which is the
			// last line of the previous cue, when there's no blank line
			// between them
			if r.cue != nil && len(r.lines) > 0 && reNumber.MatchString(r.lines[len(r.lines)-1]) {
				r.id, r.lines = r.lines[len(r.lines)-1], r.lines[:len(r.lines)-1]
			}
			cue := r.finish()
			r.cue, r.id = &Cue{Id: strings.TrimSpace(r.id), Start: start, End: end}, ""
			if cue != nil {
				return cue, nil
			}
		case strings.TrimSpace(text) == "":
			// A blank line ends a cue, or a WebVTT block, such as a NOTE
			cue := r.finish()
			r.id = ""
			if cue != nil {
				return cue, nil
			}
		case r.cue != nil:
			r.lines = append(r.lines, text)
		default:
			// The line before a cue's timing, or the header, or a block
			// which isn't a cue
			r.id = text
		}
	}
	if err := r.scanner.Err(); err != nil {
		return nil, err
	} else if cue := r.finish(); cue != nil {
		return cue, nil
	}
	return nil, io.EOF
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE METHODS

// finish returns the cue being read, with its text, speaker and language, or nil when
// there's none, or it has no text
func (r *Reader) finish() *Cue {
	cue, lines := r.cue, r.lines
	r.cue, r.lines = nil, nil
	if cue == nil || strings.TrimSpace(strings.Join(lines, "")) == "" {
		return nil
	}
	if match := reVoice.FindStringSubmatch(lines[0]); match != nil {
		cue.Speaker = strings.TrimSpace(match[1])
		lines[0] = lines[0][len(match[0]):]
		last := len(lines) - 1
		lines[last] = strings.TrimSuffix(lines[last], "</v>")
	}

	// A language span is the cue's language, when it's around all its text,
	// with the spans inside it kept
	cue.Text = strings.Join(lines, "\n")
	if match := reLanguage.FindStringSubmatch(cue.Text); match != nil {
		if inner := cue.Text[len(match[0]):]; closesAtEnd(inner) {
			cue.Language, cue.Text = match[1], strings.TrimSuffix(inner, "</lang>")
		}
	}
	return cue
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE FUNCTIONS

// closesAtEnd returns true when the text after a language span's start
// tag ends with the tag which ends it, so the span is around all of it
func closesAtEnd(text string) bool {
	depth := 1
	for _, loc := range reLanguageTag.FindAllStringIndex(text, -1) {
		if text[loc[0]+1] == '/' {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			return loc[1] == len(text) && text[loc[0]:loc[1]] == "</lang>"
		}
	}
	return false
}

// isBlock returns true when the line starts a WebVTT block which isn't a
// cue: a NOTE, STYLE or REGION
func isBlock(line string) bool {
	keyword, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	keyword, _, _ = strings.Cut(keyword, "\t")
	return keyword == "NOTE" || keyword == "STYLE" || keyword == "REGION"
}

// parseTiming returns the start and end of a cue, from its timing, and
// false when the line isn't one. The end is zero when it can't be read, or
// is before the start.
func parseTiming(line string) (time.Duration, time.Duration, bool) {
	match := reTiming.FindStringSubmatch(line)
	if match == nil {
		return 0, 0, false
	}
	start, ok := parseTime(match[1:5])
	if !ok {
		return 0, 0, false
	}
	end, ok := parseTime(match[5:9])
	if !ok || end < start {
		end = 0
	}
	return start, end, true
}

// parseTime returns the time of its hours, which can be empty, minutes,
// seconds and milliseconds, or false when there's none
func parseTime(parts []string) (time.Duration, bool) {
	var values [4]int
	for i, part := range parts {
		if part == "" && i == 0 {
			continue
		}
		value, err := strconv.Atoi(part)
		if err != nil {
			return 0, false
		}
		values[i] = value
	}
	ms := values[3]
	for n := len(parts[3]); n < 3; n++ {
		ms *= 10
	}
	return time.Duration(values[0])*time.Hour + time.Duration(values[1])*time.Minute + time.Duration(values[2])*time.Second + time.Duration(ms)*time.Millisecond, true
}

// utf16Reader returns a reader of the text as UTF-8, when it's UTF-16, which
// it is when it starts with UTF-16's byte order mark, in the byte order the
// mark is in, or otherwise the text
func utf16Reader(r io.Reader) io.Reader {
	buffered := bufio.NewReader(r)
	bom, _ := buffered.Peek(2)
	switch {
	case len(bom) == 2 && bom[0] == 0xFF && bom[1] == 0xFE:
		return transform.NewReader(buffered, unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder())
	case len(bom) == 2 && bom[0] == 0xFE && bom[1] == 0xFF:
		return transform.NewReader(buffered, unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM).NewDecoder())
	default:
		return buffered
	}
}

// decode returns the line as UTF-8: as it is, when it's UTF-8, or otherwise
// from Windows-1252, which older subtitles are often in
func decode(line []byte) string {
	if utf8.Valid(line) {
		return string(line)
	}
	if decoded, err := charmap.Windows1252.NewDecoder().Bytes(line); err == nil {
		return string(decoded)
	}
	return strings.ToValidUTF8(string(line), "\uFFFD")
}
