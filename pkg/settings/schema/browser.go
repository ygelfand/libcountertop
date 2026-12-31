package schema

import (
	"slices"
	"strconv"
)

type BrowserSearch string

const (
	SearchDuckDuckGo BrowserSearch = "duckduckgo"
	SearchGoogle     BrowserSearch = "google"
	SearchBing       BrowserSearch = "bing"
)

func BrowserSearches() []BrowserSearch {
	return []BrowserSearch{SearchDuckDuckGo, SearchGoogle, SearchBing}
}

type Browser struct {
	Search BrowserSearch `json:"search,omitempty"`
	Pages  []WebPage     `json:"pages,omitempty"`
	Apps   []WebApp      `json:"apps,omitempty"`
}

// WebPage is a page saved in the browser.
type WebPage struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Icon    string `json:"icon,omitempty"`
}

// WebApp is a page with an app of its own, one per slot; one with no address is empty.
type WebApp struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Icon    string `json:"icon,omitempty"`
}

const (
	WebAppSlots       = 6
	DefaultWebAppIcon = "mdi:web"
)

// WebAppID is the app ID of a slot.
func WebAppID(slot int) string { return "web" + strconv.Itoa(slot+1) }

// App is a copy of one slot, empty past the end of the list.
func (b Browser) App(slot int) WebApp {
	if slot < len(b.Apps) {
		return b.Apps[slot]
	}
	return WebApp{}
}

// AppAt is the first slot with an address, -1 for none; an empty address finds a free slot.
func (b Browser) AppAt(address string) int {
	for slot := range WebAppSlots {
		if b.App(slot).Address == address {
			return slot
		}
	}
	return -1
}

func DefaultBrowser() Browser { return Browser{Search: SearchDuckDuckGo} }

func (b Browser) Clone() Browser {
	b.Pages = slices.Clone(b.Pages)
	b.Apps = slices.Clone(b.Apps)
	return b
}

// Saved is where an address sits in the saved pages, -1 when it is not saved.
func (b Browser) Saved(address string) int {
	return slices.IndexFunc(b.Pages, func(p WebPage) bool { return p.Address == address })
}
