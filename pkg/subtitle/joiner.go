package subtitle

import (
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

////////////////////////////////////////////////////////////////////////////////
// TYPES

// Joiner joins short cues, such as the segments of a transcription, into
// cues which are easier to read, and writes them. A cue is joined with the
// next, in turn, until the next is spoken by another speaker, or in another
// language, or starts
// after a pause, or would make the cue too long, or have too much text, to
// read. A joined cue's text is wrapped into lines, with its speaker's
// label in SubRip, where it's shown.
//
// The texts of joined cues are put together with the Separator between
// them, which is a space. Without one, they're put together as they are,
// for text whose cues have their own spaces, such as whisper.cpp's
// segments, and text without spaces between words, such as Chinese. Runs
// of whitespace are then one space, and the cue's text is trimmed.
type Joiner struct {
	w         *Writer
	cue       *Cue     // The cue being joined, or nil
	text      []string // Its text, a part for each cue joined
	err       error    // The first error writing
	Pause     time.Duration
	Max       time.Duration
	Chars     int
	Line      int
	Separator string
}

////////////////////////////////////////////////////////////////////////////////
// GLOBALS

const (
	DefaultPause = time.Second     // The pause before a cue which isn't joined
	DefaultMax   = 7 * time.Second // The longest a joined cue is
	DefaultChars = 84              // The most characters of a joined cue's text
	DefaultLine  = 42              // The most characters of a line of a cue, unless it's one word

	DefaultSeparator = " " // Put between the texts of joined cues
)

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

// NewJoiner returns a joiner of cues, which writes them to w, with the
// defaults, which can be changed before the first cue is added
func NewJoiner(w *Writer) *Joiner {
	return &Joiner{w: w, Pause: DefaultPause, Max: DefaultMax, Chars: DefaultChars, Line: DefaultLine, Separator: DefaultSeparator}
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC FUNCTIONS

// Write writes the segments, such as those of a transcription, as
// subtitles in the format, joined into cues as a Joiner joins them, or
// returns an error wrapping ErrFormat when the format isn't SRT or VTT
func Write(w io.Writer, format Format, segments []Cue) error {
	writer, err := NewWriter(w, format)
	if err != nil {
		return err
	}
	joiner := NewJoiner(writer)
	for i := range segments {
		if err := joiner.Add(&segments[i]); err != nil {
			return err
		}
	}
	return joiner.Close()
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC METHODS

// Add joins the cue to the cue being joined, or writes that, and starts
// another, when the cue isn't joined with it. A cue without text is
// skipped, but without a separator, its whitespace is kept between the
// texts it's between, in the cue being joined. Returns the first error
// writing a cue, which is returned again by each call after it.
func (j *Joiner) Add(cue *Cue) error {
	if j.err != nil {
		return j.err
	}
	text := cue.Text
	if strings.TrimSpace(text) == "" {
		if j.Separator == "" && j.cue != nil && text != "" {
			j.text = append(j.text, text)
		}
		return nil
	}
	if j.cue != nil && !j.joins(cue, text) {
		if err := j.flush(); err != nil {
			return err
		}
	}
	if j.cue == nil {
		j.cue = &Cue{Start: cue.Start, End: cue.End, Speaker: cue.Speaker, Language: cue.Language}
	}
	j.text = append(j.text, text)
	j.cue.End = max(j.cue.End, cue.End)
	return nil
}

// Close writes the cue being joined, and closes the writer, returning the
// first error writing
func (j *Joiner) Close() error {
	if j.err != nil {
		return j.err
	} else if err := j.flush(); err != nil {
		return err
	}
	return j.w.Close()
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE METHODS

// joins returns true when the cue, with its text, joins the cue being
// joined: when it's spoken by the same speaker, in the same language,
// without a pause, and the
// joined cue isn't too long, and hasn't too many characters
func (j *Joiner) joins(cue *Cue, text string) bool {
	return cue.Speaker == j.cue.Speaker &&
		cue.Language == j.cue.Language &&
		cue.Start-j.cue.End < j.Pause &&
		cue.End-j.cue.Start <= j.Max &&
		utf8.RuneCountInString(j.joined(append(j.text[:len(j.text):len(j.text)], text))) <= j.Chars
}

// joined returns the texts put together with the separator, with runs of
// whitespace as one space, trimmed
func (j *Joiner) joined(text []string) string {
	return strings.Join(strings.Fields(strings.Join(text, j.Separator)), " ")
}

// flush writes the cue being joined, with its text wrapped into lines,
// with room for its speaker's label on the first, in SubRip
func (j *Joiner) flush() error {
	if j.cue == nil {
		return nil
	}
	cue := j.cue
	label := 0
	if cue.Speaker != "" && j.w.format == SRT {
		label = utf8.RuneCountInString(cue.Speaker) + 2
	}
	cue.Text = strings.Join(wrap(j.joined(j.text), j.Line, label), "\n")
	j.cue, j.text = nil, nil
	j.err = j.w.Write(cue)
	return j.err
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE FUNCTIONS

// wrap returns the text as lines of words, each of at most the width in
// characters, unless it's one word which is longer, and the first with
// room for a label of the length before it
func wrap(text string, width, label int) []string {
	var lines []string
	var line string
	used, length := label, 0
	for _, word := range strings.Fields(text) {
		n := utf8.RuneCountInString(word)
		switch {
		case line == "":
			line, length = word, n
		case used+length+1+n > width:
			lines, line, length, used = append(lines, line), word, n, 0
		default:
			line, length = line+" "+word, length+1+n
		}
	}
	return append(lines, line)
}
