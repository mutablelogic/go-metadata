// Package subtitle reads and writes subtitles, in SubRip, .srt, or WebVTT,
// .vtt, format, as cues: text shown from a start to an end time, who
// speaks it, and its language. WebVTT marks a cue in another language than
// the subtitles' with a language span, and can have comments, as NOTEs.
//
// A Reader reads the cues of either format, a cue at a time, or Parse
// reads them all, and a Writer writes them. A Joiner joins short cues,
// such as the segments of a transcription, into cues which are easier to
// read, as it writes them, or Write joins and writes them all.
//
// It doesn't depend on go-metadata: the video/subtitle package registers
// the extensions of subtitles, and their handler.
package subtitle
