// Package subtitle registers a handler of subtitles, SubRip .srt files and
// WebVTT .vtt files, which returns their language, from their name, and
// their cues as Markdown
package subtitle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	// Packages
	metadata "github.com/mutablelogic/go-metadata"
	dc "github.com/mutablelogic/go-metadata/dublincore"
	imarkdown "github.com/mutablelogic/go-metadata/internal/markdown"
	subtitle "github.com/mutablelogic/go-metadata/pkg/subtitle"
)

////////////////////////////////////////////////////////////////////////////////
// GLOBALS

// reSRT and reVTT match the content types of SubRip and WebVTT subtitles
var (
	reSRT = regexp.MustCompile(`^` + regexp.QuoteMeta(subtitle.ContentTypeSRT) + `$`)
	reVTT = regexp.MustCompile(`^` + regexp.QuoteMeta(subtitle.ContentTypeVTT) + `$`)
)

// markdownEscapes escapes the characters of a cue's text which are
// Markdown's
var markdownEscapes = strings.NewReplacer(
	`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`, "#", `\#`,
)

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

func init() {
	// Subtitles are text, so their extensions refine content sniffed as text
	for ext, contentType := range map[string]string{".srt": subtitle.ContentTypeSRT, ".vtt": subtitle.ContentTypeVTT} {
		if err := metadata.AddTextExtensionType(ext, contentType); err != nil {
			panic(err)
		}
	}

	// The kind of subtitles, their language and what they're for, from
	// their name, a hint of their Markdown, when they have a cue, and their
	// cues as Markdown, only when the markdown namespace is requested
	namespaces := []string{metadata.MarkdownNamespace, metadata.MetadataNamespace, dc.Namespace, Namespace}
	metadata.AddHandler(reSRT, "srt", handler, namespaces...)
	metadata.AddHandler(reVTT, "vtt", handler, namespaces...)
}

////////////////////////////////////////////////////////////////////////////////
// PRIVATE METHODS

// handler returns the metadata of subtitles
func handler(ctx context.Context, r io.Reader, o *metadata.Opts) ([]metadata.Metadata, error) {
	// The kind of the subtitles, and their language, from their name
	kind := metadata.KindMetadata(dc.KindSubtitles)
	if named, ok := r.(interface{ Name() string }); ok {
		kind = append(kind, nameMetadata(named.Name())...)
	}
	if cues, err := hasCue(ctx, r); err != nil {
		return kind, err
	} else if cues {
		kind = append(kind, metadata.HintMetadata(metadata.HintMarkdown)...)
	}
	if !o.HasNamespace(metadata.MarkdownNamespace) {
		return kind, nil
	}
	w := imarkdown.NewWriter(o)
	meta, err := w.Metadata(writeCues(ctx, r, w))
	return append(meta, kind...), err
}

// hasCue returns true when the subtitles have a cue, which is read until the
// first cue is, and then the reader is where it was, when it can seek, so
// the cues can be read again
func hasCue(ctx context.Context, r io.Reader) (bool, error) {
	seeker, ok := r.(io.Seeker)
	if !ok {
		return false, nil
	}
	start, err := seeker.Seek(0, io.SeekCurrent)
	if err != nil {
		return false, err
	}
	var w firstWrite
	if err := writeCues(ctx, r, &w); err != nil && !errors.Is(err, errWritten) {
		return false, err
	} else if _, err := seeker.Seek(start, io.SeekStart); err != nil {
		return false, err
	}
	return bool(w), nil
}

// firstWrite is true once it's written to, which returns errWritten, so
// what writes to it stops
type firstWrite bool

// errWritten is returned by a firstWrite which is written to
var errWritten = errors.New("written")

func (w *firstWrite) WriteString(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	*w = true
	return 0, errWritten
}

// writeCues writes the cues of the subtitles as Markdown, a paragraph
// for each, which starts with its number, and its start and end times, such
// as **1 · 00:01:41 → 00:01:44**, without their styling. A cue's number is the file's, or
// the previous cue's and one, when the file doesn't number it. A cue whose
// text is the previous cue's isn't written again. Stops with the writer's
// error, once it has its part.
func writeCues(ctx context.Context, r io.Reader, w io.StringWriter) error {
	reader := subtitle.NewReader(r)
	var previous string
	var number uint64
	for first := true; ; {
		c, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if n, err := strconv.ParseUint(c.Id, 10, 64); err == nil {
			number = n
		} else {
			number++
		}
		text := markdownText(c)
		if text == "" || text == previous {
			continue
		}
		previous = text
		times := timestamp(c.Start)
		if c.End > 0 {
			times += " → " + timestamp(c.End)
		}
		paragraph := "**" + strconv.FormatUint(number, 10) + " · " + times + "** " + text + "\n"
		if !first {
			paragraph = "\n" + paragraph
		}
		first = false
		if err := ctx.Err(); err != nil {
			return err
		} else if _, err := w.WriteString(paragraph); err != nil {
			return err
		}
	}
}

// markdownText returns the cue's lines without their styling, escaped as
// Markdown, a line each, without lines which are empty, after its speaker,
// when it has one
func markdownText(c *subtitle.Cue) string {
	text := c.PlainText()
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = markdownEscapes.Replace(line)
	}
	if c.Speaker != "" {
		lines[0] = markdownEscapes.Replace(c.Speaker) + ": " + lines[0]
	}
	return strings.Join(lines, "\n")
}

// timestamp returns the time as hours, minutes and seconds, such as 01:02:03
func timestamp(d time.Duration) string {
	seconds := int64(d / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
