package subtitle_test

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	// Packages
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
	assert.Equal("WEBVTT\n\nintro\n00:00:01.500 --> 00:00:02.000\n<v Fred>Hello\n\n00:00:03.000 --> 00:00:04.000\nBye\n\n", b.String())

	b.Reset()
	w, _ = subtitle.NewWriter(&b, subtitle.VTT)
	assert.NoError(w.Close())
	assert.Equal("WEBVTT\n\n", b.String())

	_, err = subtitle.NewWriter(&b, "ass")
	assert.ErrorIs(err, subtitle.ErrFormat)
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
		{Id: "4", Start: ms(5000), End: ms(12000), Text: "Fred: No word word word word word word\nword word word"},
		{Id: "5", Start: ms(12000), End: ms(13000), Text: "Fred: more more more more more more more\nmore"},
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

///////////////////////////////////////////////////////////////////////////////
// TESTS FROM GO-LLM'S AND THE PARSER'S COPIES

// seconds returns the seconds as a duration
func seconds(value float64) time.Duration {
	return time.Duration(value * float64(time.Second))
}

// segment returns a segment, from when to when, in seconds, with its text,
// spoken by the speaker
func segment(start, end float64, speaker, text string) subtitle.Cue {
	return subtitle.Cue{Start: seconds(start), End: seconds(end), Speaker: speaker, Text: text}
}

// subtitles returns the segments, joined, as subtitles in the format
func subtitles(t *testing.T, format subtitle.Format, segments ...subtitle.Cue) string {
	t.Helper()
	var b strings.Builder
	if err := subtitle.Write(&b, format, segments); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func Test_Write_001(t *testing.T) {
	assert := check{t}

	// Segments close together, by a speaker, are a cue, numbered, until a
	// silence
	assert.Equal("1\n00:00:00,000 --> 00:00:03,500\nHello, world. This is a test.\n\n"+
		"2\n00:00:05,000 --> 00:01:05,250\nThe end.\n\n",
		subtitles(t, subtitle.SRT, segment(0, 1.3, "", "Hello, world."), segment(1.6, 3.5, "", " This is a test."), segment(5, 65.25, "", "The end.")))

	// WebVTT is after a header, without numbers, with a full stop for the
	// milliseconds, and an hour, and the header is written without cues
	assert.Equal("WEBVTT\n\n00:00:00.000 --> 00:00:01.300\nHello.\n\n01:00:00.000 --> 01:00:01.000\nLater.\n\n",
		subtitles(t, subtitle.VTT, segment(0, 1.3, "", "Hello."), segment(3600, 3601, "", "Later.")))
	assert.Equal("WEBVTT\n\n", subtitles(t, subtitle.VTT))
	assert.Equal("", subtitles(t, subtitle.SRT))
}

func Test_Write_002(t *testing.T) {
	// A cue ends when the speaker changes, and is labelled with them, and
	// the label is wrapped with the text, in SubRip, where it's shown
	assert := check{t}
	assert.Equal("1\n00:00:00,000 --> 00:00:01,000\nA: Hello.\n\n2\n00:00:01,000 --> 00:00:02,000\nB: Hi.\n\n",
		subtitles(t, subtitle.SRT, segment(0, 1, "A", "Hello."), segment(1, 2, "B", "Hi.")))
	assert.Equal("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\n<v A>Hello.\n\n00:00:01.000 --> 00:00:02.000\n<v B>Hi.\n\n",
		subtitles(t, subtitle.VTT, segment(0, 1, "A", "Hello."), segment(1, 2, "B", "Hi.")))
	for _, line := range strings.Split(subtitles(t, subtitle.SRT, segment(0, 3, "speaker_1", "The quick brown fox jumps over the lazy dog.")), "\n") {
		if len(line) > subtitle.DefaultLine {
			t.Errorf("line longer than %d: %q", subtitle.DefaultLine, line)
		}
	}
}

func Test_Write_003(t *testing.T) {
	// A cue ends before it's longer than seven seconds, or has too much
	// text, but a segment isn't split, and empty segments are skipped
	assert := check{t}
	assert.Equal(3, strings.Count(subtitles(t, subtitle.SRT, segment(0, 4, "", "One."), segment(4, 7.5, "", "Two."), segment(8, 20, "", "Three, which is long.")), " --> "))
	text := strings.Repeat("word ", 9)
	assert.Equal(2, strings.Count(subtitles(t, subtitle.SRT, segment(0, 1, "", text), segment(1, 2, "", text)), " --> "))
	assert.Equal(1, strings.Count(subtitles(t, subtitle.SRT, segment(0, 1, "", "One."), segment(1, 2, "", " ")), " --> "))
}

func Test_Write_004(t *testing.T) {
	// A cue's text is lines of at most 42 characters, unless a word is
	// longer
	assert := check{t}
	assert.Equal("1\n00:00:00,000 --> 00:00:03,000\nThe quick brown fox jumps over the lazy\ndog, and then the quick brown fox sleeps.\n\n",
		subtitles(t, subtitle.SRT, segment(0, 3, "", "The quick brown fox jumps over the lazy dog, and then the quick brown fox sleeps.")))
	assert.Equal("1\n00:00:00,000 --> 00:00:01,000\n"+strings.Repeat("a", 50)+"\nb\n\n",
		subtitles(t, subtitle.SRT, segment(0, 1, "", strings.Repeat("a", 50)+" b")))
}

func Test_Write_005(t *testing.T) {
	// A format which isn't SRT or VTT is an error, and a write which fails
	// is returned, and nothing more is written, from Add once a cue can't
	// be written, and from Close
	assert := check{t}
	var b strings.Builder
	assert.ErrorIs(subtitle.Write(&b, "ass", nil), subtitle.ErrFormat)

	w := &countWriter{}
	assert.ErrorIs(subtitle.Write(w, subtitle.SRT, []subtitle.Cue{segment(0, 1, "", "Hello."), segment(5, 6, "", "Goodbye.")}), errFail)
	assert.Equal(1, w.writes)
	assert.ErrorIs(subtitle.Write(&countWriter{}, subtitle.VTT, nil), errFail)

	w = &countWriter{}
	writer, err := subtitle.NewWriter(w, subtitle.SRT)
	if err != nil {
		t.Fatal(err)
	}
	j := subtitle.NewJoiner(writer)
	assert.NoError(j.Add(&subtitle.Cue{Start: 0, End: seconds(1), Text: "Hello."}))
	assert.ErrorIs(j.Add(&subtitle.Cue{Start: seconds(5), End: seconds(6), Text: "Goodbye."}), errFail)
	assert.ErrorIs(j.Add(&subtitle.Cue{Start: seconds(10), End: seconds(11), Text: "Again."}), errFail)
	assert.ErrorIs(j.Close(), errFail)
	assert.Equal(1, w.writes)
}

func Test_Parse_001(t *testing.T) {
	// Subtitles which are written are read as they were, and a byte order
	// mark, CRLF, lines, a position after the times, a period for a comma,
	// no blank line at the end, and a cue without text, which is skipped
	assert := check{t}
	var b strings.Builder
	if err := subtitle.Write(&b, subtitle.SRT, []subtitle.Cue{segment(0, 1.5, "", "Hello."), segment(3, 4.25, "", "Goodbye.")}); err != nil {
		t.Fatal(err)
	}
	result, err := subtitle.Parse(strings.NewReader(b.String()))
	assert.NoError(err)
	assert.Equal([]subtitle.Cue{
		{Id: "1", Start: 0, End: ms(1500), Text: "Hello."},
		{Id: "2", Start: ms(3000), End: ms(4250), Text: "Goodbye."},
	}, result)

	result, err = subtitle.Parse(strings.NewReader("\uFEFF1\r\n01:02:03,004 --> 01:02:05,600 X1:0\r\nTwo\r\nlines\r\n\r\n2\r\n01:02:06.5 --> 01:02:07.25\r\n\r\n3\r\n01:02:08,000 --> 01:02:09,000\r\nLast"))
	assert.NoError(err)
	base := time.Hour + 2*time.Minute
	assert.Equal([]subtitle.Cue{
		{Id: "1", Start: base + ms(3004), End: base + ms(5600), Text: "Two\nlines"},
		{Id: "3", Start: base + ms(8000), End: base + ms(9000), Text: "Last"},
	}, result)

	result, err = subtitle.Parse(strings.NewReader(""))
	assert.NoError(err)
	assert.Len(result, 0)
}

// countWriter is a writer whose writes fail, counting them
type countWriter struct{ writes int }

func (w *countWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, errFail
}

func Test_Review_001(t *testing.T) {
	// A WebVTT NOTE, STYLE or REGION block is skipped to its blank line,
	// even with a timing in it
	assert := check{t}
	result, _ := cues(t, "WEBVTT\n\nNOTE\n00:00:01.000 --> 00:00:02.000\nA comment\n\nREGION\nid:fred\n\n00:00:03.000 --> 00:00:04.000\nHello\n")
	assert.Equal([]subtitle.Cue{{Start: ms(3000), End: ms(4000), Text: "Hello"}}, result)

	// But NOTE is a cue's text, and in SubRip, a cue's id
	result, _ = cues(t, "NOTE\n00:00:03,000 --> 00:00:04,000\nNOTE\n")
	assert.Equal([]subtitle.Cue{{Id: "NOTE", Start: ms(3000), End: ms(4000), Text: "NOTE"}}, result)
}

func Test_Review_002(t *testing.T) {
	// A WebVTT id with a line break isn't written, and a cue whose end
	// isn't after its start, once it's in milliseconds, is shown for
	// UnknownDuration
	assert := check{t}
	var b strings.Builder
	w, err := subtitle.NewWriter(&b, subtitle.VTT)
	if err != nil {
		t.Fatal(err)
	}
	assert.NoError(w.Write(&subtitle.Cue{Id: "intro\nsecondary", Start: ms(1000), End: ms(1000) + 400*time.Microsecond, Text: "Hello"}))
	assert.NoError(w.Write(&subtitle.Cue{Id: "a\rb", Start: ms(5000), End: ms(4000), Text: "Bye"}))
	assert.NoError(w.Close())
	assert.Equal("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello\n\n00:00:05.000 --> 00:00:06.000\nBye\n\n", b.String())
}

func Test_Review_003(t *testing.T) {
	// Text is counted in characters, not bytes, when cues are joined and
	// their text wrapped
	assert := check{t}
	twenty := strings.Repeat("字", 20)
	assert.Equal("1\n00:00:00,000 --> 00:00:02,000\n"+twenty+" "+twenty+"\n\n",
		subtitles(t, subtitle.SRT, segment(0, 1, "", twenty), segment(1, 2, "", twenty)))
}

func Test_Joiner_002(t *testing.T) {
	// Without a separator, cues' texts are put together as they are, with
	// their own spaces, or none, and then runs of whitespace are one space,
	// and the text is trimmed, and characters are counted as they're joined
	assert := check{t}
	join := func(segments ...subtitle.Cue) string {
		var b strings.Builder
		w, err := subtitle.NewWriter(&b, subtitle.VTT)
		if err != nil {
			t.Fatal(err)
		}
		j := subtitle.NewJoiner(w)
		j.Separator = ""
		for i := range segments {
			assert.NoError(j.Add(&segments[i]))
		}
		assert.NoError(j.Close())
		return b.String()
	}
	assert.Equal("WEBVTT\n\n00:00:00.000 --> 00:00:03.000\nHello world!\n\n", join(segment(0, 1, "", " Hello"), segment(1, 2, "", "  world"), segment(2, 3, "", "!")))
	assert.Equal("WEBVTT\n\n00:00:00.000 --> 00:00:02.000\n你好世界\n\n", join(segment(0, 1, "", "你好"), segment(1, 2, "", "世界")))

	// A cue of whitespace is kept between texts, but doesn't start or end a
	// cue, and isn't a cue
	assert.Equal("WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nHello world\n\n", join(segment(0, 1, "", "Hello"), segment(1, 1.5, "", " "), segment(1.5, 2, "", "world")))
	assert.Equal("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello\n\n", join(segment(0, 1, "", " "), segment(1, 2, "", "Hello"), segment(2, 9, "", " ")))
	forty := strings.Repeat("字", 40)
	assert.Equal(2, strings.Count(join(segment(0, 1, "", forty), segment(1, 2, "", forty), segment(2, 3, "", "字字字字字")), " --> "))
}

func Test_Writer_005(t *testing.T) {
	// In WebVTT, a cue in another language than the subtitles' has its text
	// in a language span, which is read as its language, and notes are
	// written between cues, and skipped when they're read
	assert := check{t}
	var b strings.Builder
	w, err := subtitle.NewWriter(&b, subtitle.VTT)
	if err != nil {
		t.Fatal(err)
	}
	w.Language = "en"
	assert.NoError(w.Note("language: en\n\nmodel: one --> two"))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(1000), End: ms(2000), Language: "en", Text: "Hello"}))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(2000), End: ms(3000), Speaker: "Fred", Language: "fr", Text: "Bonjour\nà tous"}))
	assert.NoError(w.Note("switched"))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(3000), End: ms(4000), Language: "bad tag", Text: "Bye"}))
	assert.NoError(w.Note(" \n"))
	assert.NoError(w.Close())
	assert.Equal("WEBVTT\n\nNOTE\nlanguage: en\nmodel: one -> two\n\n"+
		"00:00:01.000 --> 00:00:02.000\nHello\n\n"+
		"00:00:02.000 --> 00:00:03.000\n<v Fred><lang fr>Bonjour\nà tous</lang>\n\n"+
		"NOTE switched\n\n"+
		"00:00:03.000 --> 00:00:04.000\nBye\n\n", b.String())

	result, _ := cues(t, b.String())
	if assert.Len(result, 3) {
		assert.Equal("", result[0].Language)
		assert.Equal(subtitle.Cue{Start: ms(2000), End: ms(3000), Speaker: "Fred", Language: "fr", Text: "Bonjour\nà tous"}, result[1])
		assert.Equal("", result[2].Language)
	}

	// A span which isn't around all the text is left in it
	result, _ = cues(t, "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n<lang fr>Bonjour</lang> and <lang de>Hallo</lang>\n")
	if assert.Len(result, 1) {
		assert.Equal("", result[0].Language)
		assert.Equal("Bonjour and Hallo", result[0].PlainText())
	}

	// A span inside the cue's span is kept in its text, and --> isn't left
	// in a note by a run of hyphens
	b.Reset()
	w, _ = subtitle.NewWriter(&b, subtitle.VTT)
	assert.NoError(w.Note("one ---> two ----> three"))
	cue := subtitle.Cue{Start: ms(1000), End: ms(2000), Language: "fr", Text: "Bonjour <lang en>Hello</lang>"}
	assert.NoError(w.Write(&cue))
	assert.NoError(w.Close())
	assert.Equal("WEBVTT\n\nNOTE one -> two -> three\n\n00:00:01.000 --> 00:00:02.000\n<lang fr>Bonjour <lang en>Hello</lang></lang>\n\n", b.String())
	if result, _ = cues(t, b.String()); assert.Len(result, 1) {
		assert.Equal(cue, result[0])
	}

	// SubRip has no notes or language spans
	b.Reset()
	w, _ = subtitle.NewWriter(&b, subtitle.SRT)
	assert.NoError(w.Note("hidden"))
	assert.NoError(w.Write(&subtitle.Cue{Start: ms(1000), End: ms(2000), Language: "fr", Text: "Bonjour"}))
	assert.NoError(w.Close())
	assert.Equal("1\n00:00:01,000 --> 00:00:02,000\nBonjour\n\n", b.String())
}

func Test_Joiner_003(t *testing.T) {
	// A cue in another language isn't joined
	assert := check{t}
	var b strings.Builder
	w, _ := subtitle.NewWriter(&b, subtitle.VTT)
	w.Language = "en"
	j := subtitle.NewJoiner(w)
	assert.NoError(j.Add(&subtitle.Cue{Start: ms(0), End: ms(1000), Language: "en", Text: "Hello"}))
	assert.NoError(j.Add(&subtitle.Cue{Start: ms(1000), End: ms(2000), Language: "fr", Text: "Bonjour"}))
	assert.NoError(j.Add(&subtitle.Cue{Start: ms(2000), End: ms(3000), Language: "fr", Text: "à tous"}))
	assert.NoError(j.Close())
	assert.Equal("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello\n\n00:00:01.000 --> 00:00:03.000\n<lang fr>Bonjour à tous</lang>\n\n", b.String())
}
