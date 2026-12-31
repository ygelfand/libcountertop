package subtitles

import (
	"testing"
	"time"
)

func TestMatroskaLinesLoseTheirMarkupAndKeepTheirWords(t *testing.T) {
	for _, c := range []struct{ codec, data, want string }{
		{"S_TEXT/UTF8", "<i>Hello</i>\r\nthere", "Hello\nthere"},
		{"S_TEXT/UTF8", "2 < 3, she said", "2 < 3, she said"},
		{"S_TEXT/WEBVTT", "<v Ann>Hi", "Hi"},
		{"S_TEXT/ASS", `4,0,Default,,0,0,0,,{\an8\i1}One, two\Nthree`, "One, two\nthree"},
		{"S_TEXT/SSA", `4,0,Default,,0,0,0,,Plain`, "Plain"},
		{"S_TEXT/ASS", `4,0,Default,,0,0,0,,{\p1}`, ""},
		{"S_TEXT/ASS", "broken", ""},
		{"S_TEXT/UTF8", " ", ""},
	} {
		got, ok := Matroska(c.codec, time.Second, 2*time.Second, []byte(c.data))
		if got.Text != c.want || ok != (c.want != "") {
			t.Errorf("%s %q read as %q (%v), want %q", c.codec, c.data, got.Text, ok, c.want)
		}
		if ok && (got.Start != time.Second || got.End != 3*time.Second) {
			t.Errorf("%q shows from %v to %v", c.data, got.Start, got.End)
		}
	}
	if got, _ := Matroska("S_TEXT/UTF8", time.Second, 0, []byte("x")); got.End <= got.Start {
		t.Error("a line with no length is never shown")
	}
}
