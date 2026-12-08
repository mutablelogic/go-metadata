package subtitle

import (
	"strings"
	"time"
)

////////////////////////////////////////////////////////////////////////////////
// TYPES

// Joiner joins short cues, such as the segments of a transcription, into
// cues which are easier to read, and writes them. A cue is joined with the
// next, in turn, until the next is spoken by another speaker, or starts
// after a pause, or would make the cue too long, or have too much text, to
// read. A joined cue's text is wrapped into lines.
type Joiner struct {
	w     *Writer
	cue   *Cue     // The cue being joined, or nil
	text  []string // Its text, a part for each cue joined
	Pause time.Duration
	Max   time.Duration
	Chars int
	Line  int
}

////////////////////////////////////////////////////////////////////////////////
// GLOBALS

const (
	DefaultPause = time.Second     // The pause before a cue which isn't joined
	DefaultMax   = 7 * time.Second // The longest a joined cue is
	DefaultChars = 84              // The most characters of a joined cue's text
	DefaultLine  = 42              // The most characters of a line of a cue, unless it's one word
)

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

// NewJoiner returns a joiner of cues, which writes them to w, with the
// defaults, which can be changed before the first cue is added
func NewJoiner(w *Writer) *Joiner {
	return &Joiner{w: w, Pause: DefaultPause, Max: DefaultMax, Chars: DefaultChars, Line: DefaultLine}
}

////////////////////////////////////////////////////////////////////////////////
// PUBLIC METHODS

// Add joins the cue to the cue being joined, or writes that, and starts
// another, when the cue isn't joined with it. A cue without text is
// skipped. Returns the error writing a cue.
func (j *Joiner) Add(cue *Cue) error {
	text := strings.Join(strings.Fields(cue.Text), " ")
	if text == "" {
		return nil
	}
	if j.cue != nil && !j.joins(cue, text) {
		if err := j.flush(); err != nil {
			return err
		}
	}
	if j.cue == nil {
		j.cue = &Cue{Start: cue.Start, End: cue.End, Speaker: cue.Speaker}
	}
	j.text = append(j.text, text)
	j.cue.End = max(j.cue.End, cue.End)
	return nil
}

// Close writes the cue being joined, and closes the writer, returning the
// first error writing
func (j *Joiner) Close() error {
	if err := j.flush(); err != nil {
		return err
	}
	return j.w.Close()
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE METHODS

// joins returns true when the cue, with its text, joins the cue being
// joined: when it's spoken by the same speaker, without a pause, and the
// joined cue isn't too long, and hasn't too much text
func (j *Joiner) joins(cue *Cue, text string) bool {
	length := len(text)
	for _, t := range j.text {
		length += len(t) + 1
	}
	return cue.Speaker == j.cue.Speaker &&
		cue.Start-j.cue.End < j.Pause &&
		cue.End-j.cue.Start <= j.Max &&
		length <= j.Chars
}

// flush writes the cue being joined, with its text wrapped into lines
func (j *Joiner) flush() error {
	if j.cue == nil {
		return nil
	}
	cue := j.cue
	cue.Text = strings.Join(wrap(strings.Join(j.text, " "), j.Line), "\n")
	j.cue, j.text = nil, nil
	return j.w.Write(cue)
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE FUNCTIONS

// wrap returns the text as lines of words, each of at most the width,
// unless it's one word which is longer
func wrap(text string, width int) []string {
	var lines []string
	var line string
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case len(line)+1+len(word) > width:
			lines, line = append(lines, line), word
		default:
			line += " " + word
		}
	}
	return append(lines, line)
}
