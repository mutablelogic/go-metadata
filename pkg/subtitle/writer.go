package subtitle

import (
	"fmt"
	"io"
	"strings"

	// Packages
	metadata "github.com/mutablelogic/go-metadata"
)

////////////////////////////////////////////////////////////////////////////////
// TYPES

// Writer writes cues as subtitles, in SubRip or WebVTT format, a cue at a
// time, which the Reader reads as they were written
type Writer struct {
	w      io.Writer
	format Format
	n      uint64 // The cues written
	err    error  // The first error writing
}

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

// NewWriter returns a writer of subtitles to w, in the format, or an error
// when it isn't SRT or VTT
func NewWriter(w io.Writer, format Format) (*Writer, error) {
	switch format {
	case SRT, VTT:
		return &Writer{w: w, format: format}, nil
	default:
		return nil, metadata.ErrBadParameter.Withf("invalid subtitle format %q", format)
	}
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC METHODS

// Write writes the cue, unless it has no text. In SubRip, it's numbered in
// turn, from one, and its speaker starts its text; in WebVTT, it has its
// id, and its speaker is a voice, and the header is written before the
// first cue. Its text is written with its markup, without empty lines.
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
	switch w.format {
	case VTT:
		if w.n == 1 {
			w.printf("WEBVTT\n\n")
		}
		if id := strings.TrimSpace(cue.Id); id != "" && !strings.Contains(id, "-->") {
			w.printf("%s\n", id)
		}
		if cue.Speaker != "" {
			lines[0] = "<v " + cue.Speaker + ">" + lines[0]
		}
		w.printf("%s --> %s\n%s\n\n", timestamp(cue.Start, '.'), timestamp(max(cue.Start, cue.End), '.'), strings.Join(lines, "\n"))
	default:
		if cue.Speaker != "" {
			lines[0] = cue.Speaker + ": " + lines[0]
		}
		w.printf("%d\n%s --> %s\n%s\n\n", w.n, timestamp(cue.Start, ','), timestamp(max(cue.Start, cue.End), ','), strings.Join(lines, "\n"))
	}
	return w.err
}

// Close writes the WebVTT header, when no cue was written, so the
// subtitles are valid without any, and returns the first error writing. It
// doesn't close the writer the subtitles were written to.
func (w *Writer) Close() error {
	if w.format == VTT && w.n == 0 {
		w.printf("WEBVTT\n\n")
	}
	return w.err
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE METHODS

// printf writes to the writer, unless a write has failed, keeping the first
// error
func (w *Writer) printf(format string, args ...any) {
	if w.err == nil {
		_, w.err = fmt.Fprintf(w.w, format, args...)
	}
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE FUNCTIONS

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
