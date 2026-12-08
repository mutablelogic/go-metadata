package subtitle

import (
	// Packages
	metadata "github.com/mutablelogic/go-metadata"
)

////////////////////////////////////////////////////////////////////////////////
// LIFECYCLE

func init() {
	// Subtitles are text, so their extensions refine content sniffed as text
	for ext, contentType := range map[string]string{".srt": ContentTypeSRT, ".vtt": ContentTypeVTT} {
		if err := metadata.AddTextExtensionType(ext, contentType); err != nil {
			panic(err)
		}
	}
}
