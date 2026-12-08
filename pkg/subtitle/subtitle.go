package subtitle

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

////////////////////////////////////////////////////////////////////////////////
// TYPES

// Format is a format of subtitles
type Format string

// Cue is a subtitle: its text, shown from its start to its end, from the
// start of the media
type Cue struct {
	Id       string        // The cue's number in SubRip, or its identifier in WebVTT, or empty
	Start    time.Duration // When it's shown
	End      time.Duration // When it's hidden, or zero when it isn't known
	Speaker  string        // Who speaks it, from a WebVTT voice, or empty
	Language string        // Its language, such as fr, from a WebVTT language span around its text, or empty
	Text     string        // Its lines, with their markup, such as <i>
}

////////////////////////////////////////////////////////////////////////////////
// GLOBALS

const (
	SRT Format = "srt" // SubRip
	VTT Format = "vtt" // WebVTT
)

const (
	// ContentTypeSRT is the content type of SubRip subtitles
	ContentTypeSRT = "application/x-subrip"

	// ContentTypeVTT is the content type of WebVTT subtitles
	ContentTypeVTT = "text/vtt"
)

// ErrFormat is the error of a format which isn't SRT or VTT
var ErrFormat = errors.New("invalid subtitle format")

// reMarkup matches the markup of a cue's text: HTML-like tags, such as <i>
// and <font color="...">, and ASS override tags, such as {\an8}
var reMarkup = regexp.MustCompile(`<[^>]*>|\{\\[^}]*\}`)

// entities are the character references of WebVTT text
var entities = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&nbsp;", "\u00a0", "&lrm;", "\u200e", "&rlm;", "\u200f")

////////////////////////////////////////////////////////////////////////////////
// PUBLIC METHODS

// ContentType returns the content type of the format, or an empty string
// when it isn't SRT or VTT
func (f Format) ContentType() string {
	switch f {
	case SRT:
		return ContentTypeSRT
	case VTT:
		return ContentTypeVTT
	default:
		return ""
	}
}

// PlainText returns the cue's text without its markup, with character
// references replaced, and without empty lines
func (c Cue) PlainText() string {
	lines := strings.Split(c.Text, "\n")
	result := lines[:0]
	for _, line := range lines {
		if line = strings.TrimSpace(entities.Replace(reMarkup.ReplaceAllString(line, ""))); line != "" {
			result = append(result, line)
		}
	}
	return strings.Join(result, "\n")
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE FUNCTIONS

// timestamp returns a time as hours, minutes, seconds and milliseconds, with
// the separator of the milliseconds, a comma in SubRip, and a full stop in
// WebVTT, such as 00:01:05,300
func timestamp(d time.Duration, separator byte) string {
	d = max(d, 0).Round(time.Millisecond)
	return fmt.Sprintf("%02d:%02d:%02d%c%03d", int64(d/time.Hour), int64(d%time.Hour/time.Minute), int64(d%time.Minute/time.Second), separator, int64(d%time.Second/time.Millisecond))
}
