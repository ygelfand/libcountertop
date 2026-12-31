package subtitles

import (
	"regexp"
	"strings"
	"time"
)

const (
	untimed   = 4 * time.Second
	assFields = 9
)

var markup = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)

// Matroska reads one block of a Matroska text track; ok is false when it says nothing.
func Matroska(codec string, at, long time.Duration, data []byte) (Cue, bool) {
	text := string(data)
	if codec == "S_TEXT/ASS" || codec == "S_TEXT/SSA" {
		fields := strings.SplitN(text, ",", assFields)
		if len(fields) < assFields {
			return Cue{}, false
		}
		text = strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ").Replace(fields[assFields-1])
	}
	text = markup.ReplaceAllString(overrides.ReplaceAllString(text, ""), "")
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", ""))
	if text == "" {
		return Cue{}, false
	}
	if long <= 0 {
		long = untimed
	}
	return Cue{Start: at, End: at + long, Text: text}, true
}
