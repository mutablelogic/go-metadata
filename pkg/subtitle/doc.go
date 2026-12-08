// Package subtitle reads and writes subtitles, in SubRip, .srt, or WebVTT,
// .vtt, format, as cues: text shown from a start to an end time, and who
// speaks it.
//
// A Reader reads the cues of either format, a cue at a time, and a Writer
// writes them. A Joiner joins short cues, such as the segments of a
// transcription, into cues which are easier to read, as it writes them.
package subtitle
