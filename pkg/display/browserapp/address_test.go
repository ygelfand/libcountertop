package browserapp

import (
	"testing"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestResolve(t *testing.T) {
	const search = "https://duckduckgo.com/?q="
	for typed, want := range map[string]string{
		"":                              "",
		"  ":                            "",
		"example.com":                   "https://example.com",
		" Example.com/a?b=c ":           "https://Example.com/a?b=c",
		"http://example.com":            "http://example.com",
		"192.168.1.1":                   "http://192.168.1.1",
		"192.168.1.20:3000/d/x":         "http://192.168.1.20:3000/d/x",
		"grafana.local":                 "http://grafana.local",
		"nas.home.arpa:5000":            "http://nas.home.arpa:5000",
		"nas:5000":                      "http://nas:5000",
		"localhost":                     "http://localhost",
		"pasta":                         search + "pasta",
		"how long to boil an egg":       search + "how+long+to+boil+an+egg",
		"3.5":                           search + "3.5",
		"me@example.com":                search + "me%40example.com",
		"what is example.com":           search + "what+is+example.com",
		"file:///etc/hosts":             search + "file%3A%2F%2F%2Fetc%2Fhosts",
		"chrome://settings":             search + "chrome%3A%2F%2Fsettings",
		"javascript:alert(1)":           search + "javascript%3Aalert%281%29",
		"data:text/html,<h1>hi</h1>":    search + "data%3Atext%2Fhtml%2C%3Ch1%3Ehi%3C%2Fh1%3E",
		"https://":                      search + "https%3A%2F%2F",
		"HTTPS://example.com/Path?q=1 ": "https://example.com/Path?q=1",
	} {
		if got := Resolve(typed, schema.SearchDuckDuckGo); got != want {
			t.Errorf("%q opens %q, want %q", typed, got, want)
		}
	}
	if got := Resolve("tea", schema.SearchBing); got != "https://www.bing.com/search?q=tea" {
		t.Errorf("Bing search opens %q", got)
	}
	if got := Resolve("tea", ""); got != search+"tea" {
		t.Errorf("a search with none chosen opens %q", got)
	}
}

func TestSite(t *testing.T) {
	for address, want := range map[string]string{
		"https://www.example.com/a/b": "example.com",
		"http://192.168.1.20:3000/d":  "192.168.1.20:3000",
	} {
		if got := site(address); got != want {
			t.Errorf("%s shows %q, want %q", address, got, want)
		}
	}
}
