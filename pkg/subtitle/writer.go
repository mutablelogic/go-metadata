package subtitle

import (
	"fmt"
	"io"
	"strings"
	"time"
)

////////////////////////////////////////////////////////////////////////////////
// TYPES

// Writer writes cues as subtitles, in SubRip or WebVTT format, a cue at a
// time, which the Reader reads as they were written.
//
// Language is the language of the subtitles, such as en, or empty. In
// WebVTT, a cue in another language has its text in a language span, such
// as <lang fr>, so it's marked where the language changes. It can be
// changed before the first cue is written.
type Writer struct {
	w        io.Writer
	format   Format
	n        uint64 // The cues written
	header   bool   // The WebVTT header is written
	err      error  // The first error writing
	Language string
}

////////////////////////////////////////////////////////////////////////////////
// GLOBALS

// UnknownDuration is how long a cue is shown when its end isn't after its
// start, as a cue must be shown for a time
const UnknownDuration = time.Second

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

// NewWriter returns a writer of subtitles to w, in the format, or an error
// wrapping ErrFormat when it isn't SRT or VTT
func NewWriter(w io.Writer, format Format) (*Writer, error) {
	switch format {
	case SRT, VTT:
		return &Writer{w: w, format: format}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrFormat, format)
	}
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC METHODS

// Write writes the cue, unless it has no text. In SubRip, it's numbered in
// turn, from one, and its speaker starts its text; in WebVTT, it has its
// id, unless the id has a line break or -->, and its speaker is a voice,
// and the header is written before the first cue. A cue whose end isn't
// after its start, such as one whose end isn't known, is shown for
// UnknownDuration. Its text is written with its markup, without empty lines.
// Returns the first error writing, which is returned again by each call
// after it.
func (w *Writer) Write(cue *Cue) error {
	if w.err != nil {
		return w.err
	}
	lines := textLines(cue.Text)
	if len(lines) == 0 {
		return nil
	}
	w.n++
	start, end := times(cue)
	switch w.format {
	case VTT:
		w.writeHeader()
		if id := strings.TrimSpace(cue.Id); id != "" && !strings.Contains(id, "-->") && !strings.ContainsAny(id, "\r\n") {
			w.printf("%s\n", id)
		}
		if language := cue.Language; language != w.Language && isLanguage(language) {
			lines[0] = "<lang " + language + ">" + lines[0]
			lines[len(lines)-1] += "</lang>"
		}
		if cue.Speaker != "" {
			lines[0] = "<v " + cue.Speaker + ">" + lines[0]
		}
		w.printf("%s --> %s\n%s\n\n", timestamp(start, '.'), timestamp(end, '.'), strings.Join(lines, "\n"))
	default:
		if cue.Speaker != "" {
			lines[0] = cue.Speaker + ": " + lines[0]
		}
		w.printf("%d\n%s --> %s\n%s\n\n", w.n, timestamp(start, ','), timestamp(end, ','), strings.Join(lines, "\n"))
	}
	return w.err
}

// Note writes a comment, between the cues, in WebVTT, as a NOTE, which
// isn't shown, and which the Reader skips. Its empty lines are left out,
// as a blank line ends it, and --> is written as ->, until there's none,
// which a NOTE can't have. SubRip has no comments, so it isn't written. Returns the first
// error writing.
func (w *Writer) Note(text string) error {
	if w.err != nil || w.format != VTT {
		return w.err
	}
	for strings.Contains(text, "-->") {
		text = strings.ReplaceAll(text, "-->", "->")
	}
	lines := textLines(text)
	if len(lines) == 0 {
		return nil
	}
	w.writeHeader()
	if len(lines) == 1 {
		w.printf("NOTE %s\n\n", strings.TrimSpace(lines[0]))
	} else {
		w.printf("NOTE\n%s\n\n", strings.Join(lines, "\n"))
	}
	return w.err
}

// Close writes the WebVTT header, when nothing was written, so the
// subtitles are valid without any cues, and returns the first error
// writing. It doesn't close the writer the subtitles were written to.
func (w *Writer) Close() error {
	if w.format == VTT {
		w.writeHeader()
	}
	return w.err
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE METHODS

// writeHeader writes the WebVTT header, unless it's written
func (w *Writer) writeHeader() {
	if !w.header {
		w.header = true
		w.printf("WEBVTT\n\n")
	}
}

// printf writes to the writer, unless a write has failed, keeping the first
// error
func (w *Writer) printf(format string, args ...any) {
	if w.err == nil {
		_, w.err = fmt.Fprintf(w.w, format, args...)
	}
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE FUNCTIONS

// times returns when a cue is shown and hidden, in milliseconds, as it's
// written, and is hidden UnknownDuration after it's shown when its end
// isn't after its start
func times(cue *Cue) (time.Duration, time.Duration) {
	start, end := max(cue.Start, 0).Round(time.Millisecond), cue.End.Round(time.Millisecond)
	if end <= start {
		end = start + UnknownDuration
	}
	return start, end
}

// isLanguage returns true when the language can be written in a language
// span: it isn't empty, and has no whitespace or markup
func isLanguage(language string) bool {
	return language != "" && !strings.ContainsAny(language, " \t\r\n<>&/")
}

// textLines returns the lines of a cue's text, without the lines which are
// empty, as a blank line ends a cue
func textLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimRight(line, " \t\r"); strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
