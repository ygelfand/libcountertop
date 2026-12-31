package browserapp

import (
	"slices"
	"strings"
	"testing"

	"github.com/ygelfand/libcountertop/pkg/display/apps"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type arranged struct{ c schema.Apps }

func (a *arranged) Read() schema.Apps { return a.c.Clone() }

func (a *arranged) Update(edit func(*schema.Apps)) error {
	edit(&a.c)
	return nil
}

func shown(a *apps.Apps) []string {
	var out []string
	for _, app := range a.List() {
		out = append(out, app.ID+" "+app.Label()+" "+app.Icon)
	}
	return out
}

func TestWebAppsShowInApps(t *testing.T) {
	b := NewBrowser(BrowserOptions{Settings: &kept{c: schema.DefaultBrowser()}})
	list := apps.New(apps.Options{Settings: &arranged{c: schema.DefaultApps()}})
	a := New(Options{Shell: shell.New(), Browser: b, Apps: list, Redraw: func() {}})
	for _, set := range []struct{ name, value string }{
		{"web2_address", "192.168.1.20:3000"},
		{"web1_address", "www.example.com"},
		{"web1_name", " My  site "},
		{"web1_icon", "Newspaper"},
	} {
		if err := b.slots.Change(set.name, set.value); err != nil {
			t.Fatalf("%s: %v", set.name, err)
		}
	}
	got := shown(list)
	slices.Sort(got)
	want := []string{"web1 My site mdi:newspaper", "web2 192.168.1.20:3000 mdi:web"}
	if !slices.Equal(got, want) {
		t.Fatalf("the apps are %q, want %q", got, want)
	}
	if err := b.slots.Change("web1_address", ""); err != nil {
		t.Fatal(err)
	}
	if got := shown(list); !slices.Equal(got, want[1:]) {
		t.Errorf("without its address the apps are %q, want %q", got, want[1:])
	}
	if err := b.slots.Change("web3_address", "not an address"); err == nil {
		t.Error("an app took words for an address")
	}
	if a.placed[2].Address != "" {
		t.Error("a refused address was placed")
	}
}

func TestASavedPageBecomesAnAppAndStops(t *testing.T) {
	k := &kept{c: schema.DefaultBrowser()}
	b := NewBrowser(BrowserOptions{Settings: k})
	b.star("https://a.example/", "A", "")
	if !b.place("https://a.example/") ||
		k.c.App(0) != (schema.WebApp{Name: "A", Address: "https://a.example/"}) {
		t.Fatalf("slot 1 holds %+v", k.c.App(0))
	}
	if b.place("https://a.example/"); k.c.AppAt("https://a.example/") >= 0 {
		t.Error("the second tap left the app")
	}
	for slot := range schema.WebAppSlots {
		b.place("https://" + schema.WebAppID(slot) + ".example/")
	}
	if b.place("https://more.example/") {
		t.Error("a seventh app found a slot")
	}
}

func TestEverySlotHasWords(t *testing.T) {
	b := NewBrowser(BrowserOptions{Settings: &kept{c: schema.DefaultBrowser()}})
	for _, s := range b.slots.Table.Rows() {
		if strings.Contains(s.Title(), webAppsDomain+".") ||
			strings.Contains(s.Help(), webAppsDomain+".") {
			t.Errorf("%s shows an identifier: title %q, help %q", s.Name, s.Title(), s.Help())
		}
	}
}
