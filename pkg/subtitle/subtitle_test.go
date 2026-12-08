package subtitle_test

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	// Packages
	metadata "github.com/mutablelogic/go-metadata"
	subtitle "github.com/mutablelogic/go-metadata/pkg/subtitle"
)

// cues returns the cues of the subtitles, and their format, or fails the
// test
func cues(t *testing.T, data string) ([]subtitle.Cue, subtitle.Format) {
	t.Helper()
	var result []subtitle.Cue
	r := subtitle.NewReader(strings.NewReader(data))
	for {
		cue, err := r.Next()
		if errors.Is(err, io.EOF) {
			return result, r.Format()
		}
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, *cue)
	}
}

// ms returns a number of milliseconds as a duration
func ms(n int64) time.Duration {
	return time.Duration(n) * time.Millisecond
}

func Test_Reader_001(t *testing.T) {
	// SubRip cues, with their numbers, times and lines, with their markup,
	// and a cue without text is skipped
	assert := check{t}
	result, format := cues(t, "\uFEFF1\r\n00:00:01,000 --> 00:00:02,500\r\n<i>Hello</i>\r\nthere\r\n\r\n2\n00:01:02,5 --> 01:00:00,000 X1:0\n\n3\n00:01:03,000 --> 00:01:04,000\nGeneral Kenobi!\n")
	assert.Equal(subtitle.SRT, format)
	assert.Equal([]subtitle.Cue{
		{Id: "1", Start: ms(1000), End: ms(2500), Text: "<i>Hello</i>\nthere"},
		{Id: "3", Start: ms(63000), End: ms(64000), Text: "General Kenobi!"},
	}, result)
	assert.Equal("Hello\nthere", result[0].PlainText())
}

func Test_Reader_002(t *testing.T) {
	// A cue can follow another without a blank line, or a number, a full
	// stop is a comma, and an end which can't be read, or is before the
	// start, is zero
	assert := check{t}
	result, _ := cues(t, "00:00:01.000 --> 00:00:02.000\nOne\n2\n00:00:03,000 --> \nTwo\n\n00:00:05,000 --> 00:00:04,000\nThree")
	assert.Equal([]subtitle.Cue{
		{Start: ms(1000), End: ms(2000), Text: "One"},
		{Id: "2", Start: ms(3000), Text: "Two"},
		{Start: ms(5000), Text: "Three"},
	}, result)
}

func Test_Reader_003(t *testing.T) {
	// UTF-16, in either byte order, and Windows-1252
	assert := check{t}
	text := "1\n00:00:01,000 --> 00:00:02,000\nCafé\n"
	for _, data := range []string{utf16(text, false), utf16(text, true), strings.ReplaceAll(text, "é", "\xe9")} {
		result, _ := cues(t, data)
		if assert.Len(result, 1) {
			assert.Equal("Café", result[0].Text)
		}
	}
}

func Test_Reader_004(t *testing.T) {
	// WebVTT cues, after the header, without the blocks which aren't cues,
	// with their identifiers, times without hours, settings, and voices
	assert := check{t}
	result, format := cues(t, `WEBVTT - A film
Kind: captions

NOTE This is a note
which has two lines

STYLE
::cue { color: red }

intro
00:01.000 --> 00:02.000 align:start position:10%
<v.loud Fred Smith>Hello &amp; welcome
to it</v>

01:00:00.000 --> 01:00:01.500
Bye
`)
	assert.Equal(subtitle.VTT, format)
	assert.Equal([]subtitle.Cue{
		{Id: "intro", Start: ms(1000), End: ms(2000), Speaker: "Fred Smith", Text: "Hello &amp; welcome\nto it"},
		{Start: time.Hour, End: time.Hour + ms(1500), Text: "Bye"},
	}, result)
	assert.Equal("Hello & welcome\nto it", result[0].PlainText())
}

func Test_Writer_001(t *testing.T) {
	// SubRip cues are numbered in turn, with their speaker in their text,
	// and without empty lines or cues
	assert := check{t}
	var b strings.Builder
	w, err := subtitle.NewWriter(&b, subtitle.SRT)
	if err != nil {
		t.Fatal(err)
	}
	assert.NoError(w.Write(&subtitle.Cue{Id: "intro", Start: ms(1500), End: time.Hour + ms(61001), Speaker: "Fred", Text: "Hello\n\nthere"}))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(5000), Text: " \n"}))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(5000), End: ms(6000), Text: "<i>Bye</i>"}))
	assert.NoError(w.Close())
	assert.Equal("1\n00:00:01,500 --> 01:01:01,001\nFred: Hello\nthere\n\n2\n00:00:05,000 --> 00:00:06,000\n<i>Bye</i>\n\n", b.String())
}

func Test_Writer_002(t *testing.T) {
	// WebVTT cues are after the header, with their ids, and their speaker
	// as a voice, and the header is written without cues
	assert := check{t}
	var b strings.Builder
	w, err := subtitle.NewWriter(&b, subtitle.VTT)
	if err != nil {
		t.Fatal(err)
	}
	assert.NoError(w.Write(&subtitle.Cue{Id: "intro", Start: ms(1500), End: ms(2000), Speaker: "Fred", Text: "Hello"}))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(3000), Text: "Bye"}))
	assert.NoError(w.Close())
	assert.Equal("WEBVTT\n\nintro\n00:00:01.500 --> 00:00:02.000\n<v Fred>Hello\n\n00:00:03.000 --> 00:00:03.000\nBye\n\n", b.String())

	b.Reset()
	w, _ = subtitle.NewWriter(&b, subtitle.VTT)
	assert.NoError(w.Close())
	assert.Equal("WEBVTT\n\n", b.String())

	_, err = subtitle.NewWriter(&b, "ass")
	assert.ErrorIs(err, metadata.ErrBadParameter)
	assert.Equal("text/vtt", subtitle.VTT.ContentType())
	assert.Equal("application/x-subrip", subtitle.SRT.ContentType())
}

func Test_Writer_003(t *testing.T) {
	// The reader reads the cues as they were written, in either format
	assert := check{t}
	written := []subtitle.Cue{
		{Start: ms(1500), End: ms(2000), Speaker: "Fred", Text: "Hello\nthere"},
		{Start: ms(3000), End: ms(4000), Text: "<i>Bye</i>"},
	}
	for _, format := range []subtitle.Format{subtitle.SRT, subtitle.VTT} {
		var b strings.Builder
		w, err := subtitle.NewWriter(&b, format)
		if err != nil {
			t.Fatal(err)
		}
		for _, cue := range written {
			assert.NoError(w.Write(&cue))
		}
		assert.NoError(w.Close())
		result, read := cues(t, b.String())
		assert.Equal(format, read)
		if assert.Len(result, 2, format) {
			assert.Equal(written[1].Text, result[1].Text)
			if format == subtitle.VTT {
				assert.Equal(written[0], result[0])
			} else {
				assert.Equal("Fred: Hello\nthere", result[0].Text)
			}
		}
	}
}

func Test_Writer_004(t *testing.T) {
	// The first error writing is returned, and again
	assert := check{t}
	w, err := subtitle.NewWriter(failWriter{}, subtitle.SRT)
	if err != nil {
		t.Fatal(err)
	}
	assert.ErrorIs(w.Write(&subtitle.Cue{Text: "Hello"}), errFail)
	assert.ErrorIs(w.Write(&subtitle.Cue{Text: "Hello"}), errFail)
	assert.ErrorIs(w.Close(), errFail)
}

func Test_Joiner_001(t *testing.T) {
	// Cues are joined until another speaker, a pause, a cue which is too
	// long, or too much text, and their text is wrapped into lines
	assert := check{t}
	var b strings.Builder
	w, err := subtitle.NewWriter(&b, subtitle.SRT)
	if err != nil {
		t.Fatal(err)
	}
	j := subtitle.NewJoiner(w)
	for _, cue := range []subtitle.Cue{
		{Start: 0, End: ms(1000), Text: " Hello"},
		{Start: ms(1000), End: ms(2000), Text: "there "},
		{Start: ms(2000), End: ms(2000), Text: ""},
		{Start: ms(2000), End: ms(3000), Speaker: "Fred", Text: "Hi"},  // Another speaker
		{Start: ms(4000), End: ms(5000), Speaker: "Fred", Text: "Yes"}, // A pause
		{Start: ms(5000), End: ms(11500), Speaker: "Fred", Text: "No"}, // Too long
		{Start: ms(11500), End: ms(12000), Speaker: "Fred", Text: strings.Repeat("word ", 9)},
		{Start: ms(12000), End: ms(13000), Speaker: "Fred", Text: strings.Repeat("more ", 8)}, // Too much text
	} {
		assert.NoError(j.Add(&cue))
	}
	assert.NoError(j.Close())
	result, _ := cues(t, b.String())
	assert.Equal([]subtitle.Cue{
		{Id: "1", Start: 0, End: ms(2000), Text: "Hello there"},
		{Id: "2", Start: ms(2000), End: ms(3000), Text: "Fred: Hi"},
		{Id: "3", Start: ms(4000), End: ms(5000), Text: "Fred: Yes"},
		{Id: "4", Start: ms(5000), End: ms(12000), Text: "Fred: No word word word word word word word word\nword"},
		{Id: "5", Start: ms(12000), End: ms(13000), Text: "Fred: more more more more more more more more"},
	}, result)
}

///////////////////////////////////////////////////////////////////////////////
// HELPERS

// check reports a test's failures
type check struct{ t *testing.T }

func (c check) Equal(want, got any, msg ...any) bool {
	c.t.Helper()
	if !reflect.DeepEqual(want, got) {
		c.t.Errorf("%v\nwant: %#v\n got: %#v", msg, want, got)
		return false
	}
	return true
}

func (c check) NoError(err error) {
	c.t.Helper()
	if err != nil {
		c.t.Error(err)
	}
}

func (c check) ErrorIs(err, target error) {
	c.t.Helper()
	if !errors.Is(err, target) {
		c.t.Errorf("got %v, want %v", err, target)
	}
}

func (c check) Len(v any, n int, msg ...any) bool {
	c.t.Helper()
	if got := reflect.ValueOf(v).Len(); got != n {
		c.t.Errorf("%v: got %d, want %d", msg, got, n)
		return false
	}
	return true
}

// utf16 returns the text as UTF-16, with its byte order mark
func utf16(text string, bigEndian bool) string {
	var b []byte
	put := func(v uint16) {
		if bigEndian {
			b = append(b, byte(v>>8), byte(v))
		} else {
			b = append(b, byte(v), byte(v>>8))
		}
	}
	put(0xFEFF)
	for _, r := range text {
		put(uint16(r))
	}
	return string(b)
}

var errFail = errors.New("fail")

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errFail }
