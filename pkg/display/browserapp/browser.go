package browserapp

import (
	"cmp"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/ygelfand/libcountertop/pkg/hook"
	"github.com/ygelfand/libcountertop/pkg/media/cast/engine"
	"github.com/ygelfand/libcountertop/pkg/runtime/product"
	"github.com/ygelfand/libcountertop/pkg/say"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"github.com/ygelfand/libcountertop/pkg/settings/storage"
)

const (
	Group setting.Group = "Browser"

	pagesMost = 60
	nameMost  = 60
)

type BrowserOptions struct {
	Settings storage.Section[schema.Browser]
	Engine   *engine.Host
}

// Browser is the saved pages and settings, and the engine that opens pages.
type Browser struct {
	o     BrowserOptions
	knobs *setting.Controls[schema.Browser]
	slots *setting.Controls[schema.Browser]

	Changed hook.Hook[struct{}]
}

func NewBrowser(o BrowserOptions) *Browser {
	b := &Browser{o: o}
	b.knobs = &setting.Controls[schema.Browser]{
		Table: NewTable(),
		Read:  o.Settings.Read,
		Save:  b.save,
	}
	b.slots = &setting.Controls[schema.Browser]{
		Table: b.slotTable(),
		Read:  o.Settings.Read,
		Save:  b.save,
	}
	return b
}

func (b *Browser) save(s setting.Setting[schema.Browser], v string) error {
	if err := setting.Store(b.o.Settings, s, v); err != nil {
		return err
	}
	b.Changed.Emit(struct{}{})
	return nil
}

func Build(p product.Context, o BrowserOptions) *Browser {
	b := NewBrowser(o)
	p.Settings.Add(b.knobs)
	p.Settings.Add(b.slots)
	return b
}

func NewTable() *setting.Table[schema.Browser] {
	search := setting.Setting[schema.Browser]{
		Name: "search", Group: Group, Icon: "mdi:magnify", Kind: setting.Choice, NoEntity: true,
		Read: func(c *schema.Browser) string {
			return string(cmp.Or(c.Search, schema.SearchDuckDuckGo))
		},
		Write: func(c *schema.Browser, v string) error {
			if !slices.Contains(schema.BrowserSearches(), schema.BrowserSearch(v)) {
				return fmt.Errorf("no search engine %q", v)
			}
			c.Search = schema.BrowserSearch(v)
			return nil
		},
	}
	for _, s := range schema.BrowserSearches() {
		search.Options = append(search.Options, setting.Option{Value: string(s), Key: string(s)})
	}
	return setting.NewTable(
		"browser", []setting.Group{Group}, []setting.Setting[schema.Browser]{search},
		setting.Messages{Text: say.T, Missing: say.Missing},
	)
}

func (b *Browser) read() schema.Browser { return b.o.Settings.Read() }

func (b *Browser) resolve(typed string) string { return Resolve(typed, b.read().Search) }

func (b *Browser) saved(address string) bool { return b.read().Saved(address) >= 0 }

func (b *Browser) change(edit func(*schema.Browser)) {
	if err := b.o.Settings.Update(func(c *schema.Browser) {
		c.Pages = slices.Clone(c.Pages)
		edit(c)
	}); err != nil {
		slog.Error("the saved pages could not be stored", "err", err)
		return
	}
	b.Changed.Emit(struct{}{})
}

// star saves a page, or drops one already saved.
func (b *Browser) star(address, title, icon string) {
	b.change(func(c *schema.Browser) {
		if at := c.Saved(address); at >= 0 {
			c.Pages = slices.Delete(c.Pages, at, at+1)
			return
		}
		if len(c.Pages) < pagesMost {
			c.Pages = append(c.Pages, schema.WebPage{
				Name: label(title, address), Address: address, Icon: icon,
			})
		}
	})
}

func (b *Browser) drop(address string) {
	b.change(func(c *schema.Browser) {
		if at := c.Saved(address); at >= 0 {
			c.Pages = slices.Delete(c.Pages, at, at+1)
		}
	})
}

// dress updates a saved page's icon once the page shows another.
func (b *Browser) dress(address, icon string) {
	c := b.read()
	if at := c.Saved(address); at < 0 || icon == "" || c.Pages[at].Icon == icon {
		return
	}
	b.change(func(c *schema.Browser) {
		if at := c.Saved(address); at >= 0 {
			c.Pages[at].Icon = icon
		}
	})
}

func (b *Browser) rename(address, name string) {
	b.change(func(c *schema.Browser) {
		if at := c.Saved(address); at >= 0 {
			c.Pages[at].Name = label(name, address)
		}
	})
}

// readdress points a saved page elsewhere and reports the address it now has.
func (b *Browser) readdress(address, typed string) string {
	next := page(strings.TrimSpace(typed))
	if next == "" || b.saved(next) {
		return address
	}
	b.change(func(c *schema.Browser) {
		if at := c.Saved(address); at >= 0 {
			c.Pages[at].Address = next
		}
	})
	return next
}

func label(name, address string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = site(address)
	}
	if r := []rune(name); len(r) > nameMost {
		name = strings.TrimSpace(string(r[:nameMost]))
	}
	return name
}
