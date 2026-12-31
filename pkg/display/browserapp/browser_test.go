package browserapp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/dop251/goja"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type kept struct{ c schema.Browser }

func (k *kept) Read() schema.Browser { return k.c.Clone() }

func (k *kept) Update(edit func(*schema.Browser)) error {
	edit(&k.c)
	return nil
}

func names(k *kept) []string {
	var out []string
	for _, p := range k.c.Pages {
		out = append(out, p.Name+" "+p.Address)
	}
	return out
}

func TestTheStarSavesAPageAndDropsItAgain(t *testing.T) {
	k := &kept{c: schema.DefaultBrowser()}
	b := NewBrowser(BrowserOptions{Settings: k})
	b.star("https://a.example/", "  A \n page ", "")
	b.star("https://www.b.example/x", "", "")
	want := []string{"A page https://a.example/", "b.example https://www.b.example/x"}
	if got := names(k); !slices.Equal(got, want) {
		t.Fatalf("saved %q, want %q", got, want)
	}
	b.star("https://a.example/", "A page", "")
	if got := names(k); !slices.Equal(got, want[1:]) {
		t.Errorf("after the second tap %q, want %q", got, want[1:])
	}
}

func TestASavedPageKeepsAnAddressThatOpens(t *testing.T) {
	k := &kept{c: schema.DefaultBrowser()}
	b := NewBrowser(BrowserOptions{Settings: k})
	b.star("https://a.example/", "A", "")
	b.star("https://b.example/", "B", "")
	for typed, want := range map[string]string{
		"not an address":     "https://a.example/",
		"https://b.example/": "https://a.example/",
		"":                   "https://a.example/",
	} {
		if got := b.readdress("https://a.example/", typed); got != want {
			t.Errorf("%q moved the page to %q, want %q", typed, got, want)
		}
	}
	if got := b.readdress("https://a.example/", "nas.local:5000"); got != "http://nas.local:5000" {
		t.Errorf("moved the page to %q", got)
	}
	b.rename("http://nas.local:5000", strings.Repeat("x", 200))
	if got := len(k.c.Pages[0].Name); got != nameMost {
		t.Errorf("a name of %d characters was kept", got)
	}
}

const fakePage = `
var said = [], heard = {}, went = null;
function Node_() {} function HTMLAnchorElement() {} function HTMLSelectElement() {}
function HTMLMediaElement() {} HTMLMediaElement.prototype.play = function () { this.played = true; return "playing"; };
function Event(type) { this.type = type; } function DOMException(m, n) { this.name = n; }
function URL(u) { this.href = u; }
var navigator = { userActivation: { isActive: false, hasBeenActive: false } };
var CSS = { escape: (s) => s };
var document = {
	baseURI: "https://a.example/", scrollingElement: { scrollTop: 0, clientHeight: 800 },
	addEventListener(kind, f) { heard[kind] = f; }, querySelector: () => null,
};
var window = { innerHeight: 800, countertopBrowser(s) { said.push(JSON.parse(s)); },
	location: { set href(u) { went = u; } } };
window.top = window;
function scrollTo(y) { document.scrollingElement.scrollTop = y; heard.scroll({ target: document }); }
function list(options) {
	var s = new HTMLSelectElement(); s.selectedIndex = 0; s.sent = [];
	s.options = options.map((t) => ({ text: t, parentElement: {} }));
	s.dispatchEvent = (e) => s.sent.push(e.type);
	return s;
}
function press(el) { var e = { stopped: false, composedPath: () => [el], preventDefault() { this.stopped = true; } }; heard.mousedown(e); return e.stopped; }
`

func load(t *testing.T) func(js string) string {
	t.Helper()
	vm := goja.New()
	for _, js := range []string{fakePage, pageScript} {
		if _, err := vm.RunString(js); err != nil {
			t.Fatal(err)
		}
	}
	return func(js string) string {
		t.Helper()
		v, err := vm.RunString("JSON.stringify(" + js + ")")
		if err != nil {
			t.Fatalf("%s: %v", js, err)
		}
		return v.String()
	}
}

func TestThePageReportsWhichWayItScrolls(t *testing.T) {
	run := load(t)
	run(`[0, 20, 100, 300, 280, 200, 150, 4].forEach(scrollTo)`)
	var got []struct{ Down bool }
	if err := json.Unmarshal([]byte(run("said")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].Down || got[1].Down {
		t.Errorf("reported %+v, want down once and up once", got)
	}
}

func TestADropDownIsShownByTheDevice(t *testing.T) {
	run := load(t)
	if got := run(`(s = list(["Red", "Blue"]), press(s))`); got != "true" {
		t.Error("the engine's own list was left to open")
	}
	if got := run(`said[0].options.map((o) => o.text)`); got != `["Red","Blue"]` {
		t.Errorf("offered %s", got)
	}
	if got := run(
		`(window.countertopPick(1), [s.selectedIndex, s.sent])`,
	); got != `[1,["input","change"]]` {
		t.Errorf("after picking Blue: %s", got)
	}
}

func TestWindowsOpenHereOnlyAfterATap(t *testing.T) {
	run := load(t)
	run(`window.open("https://ad.example/")`)
	if got := run("went"); got != "null" {
		t.Errorf("a window nobody asked for went to %s", got)
	}
	run(`(navigator.userActivation.isActive = true, window.open("https://b.example/"))`)
	if got := run("went"); got != `"https://b.example/"` {
		t.Errorf("a tapped window went to %s", got)
	}
}
