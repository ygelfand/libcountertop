package browserapp

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ygelfand/libcountertop/pkg/display/menu"
	"github.com/ygelfand/libcountertop/pkg/display/settings"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/media/cast/engine"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func SettingsPage(b *Browser, sh *shell.Shell) *shell.Page {
	page := settings.ServicePage(say.T("browser.app"), b.knobs)
	rows := page.Build
	cleared := ""
	page.Build = func() ([]menu.Row, []func(int)) {
		list, taps := rows()
		list = append(list, menu.Row{
			Glyph: "mdi:star-outline", Label: say.T("browser.saved"),
			Value: strconv.Itoa(len(b.read().Pages)), Kind: menu.Chevron,
			Open: func() shell.View { return savedPages(b, sh) },
		})
		taps = append(taps, nil)
		list = append(list, menu.Row{
			Glyph: "mdi:broom", Label: say.T("browser.clear"), Hint: say.T("browser.clear.hint"),
			Value: cleared, Kind: menu.Chevron,
		})
		taps = append(taps, func(int) {
			b.o.Engine.Clear()
			cleared = say.T("browser.cleared")
		})
		return list, taps
	}
	return page
}

func savedPages(b *Browser, sh *shell.Shell) *shell.Page {
	return &shell.Page{Title: say.T("browser.saved"), Build: func() ([]menu.Row, []func(int)) {
		saved := b.read().Pages
		if len(saved) == 0 {
			return []menu.Row{{Label: say.T("browser.nothing")}}, []func(int){nil}
		}
		rows := make([]menu.Row, len(saved))
		for i, p := range saved {
			rows[i] = menu.Row{
				Label: p.Name, Value: site(p.Address), Kind: menu.Chevron,
				Open: func() shell.View { return savedPage(b, sh, p) },
			}
		}
		return rows, make([]func(int), len(rows))
	}}
}

func savedPage(b *Browser, sh *shell.Shell, p schema.WebPage) *shell.Page {
	address := p.Address
	return &shell.Page{Title: p.Name, Build: func() ([]menu.Row, []func(int)) {
		now := b.read()
		at := now.Saved(address)
		if at < 0 {
			return nil, nil
		}
		hint := say.T("browser.page.app.hint")
		if now.AppAt(address) < 0 && now.AppAt("") < 0 {
			hint = say.T("browser.page.app.full")
		}
		return []menu.Row{
			{
				Label: say.T("browser.page.name"), Value: now.Pages[at].Name, Kind: menu.Field,
				Save: func(v string) { b.rename(address, v) },
			},
			{
				Label: say.T("browser.page.address"), Value: address, Kind: menu.Field,
				Save: func(v string) { address = b.readdress(address, v) },
			},
			{
				Label: say.T("browser.page.app"), Kind: menu.Toggle, On: now.AppAt(address) >= 0,
				Hint: hint,
			},
			{Glyph: "mdi:delete-outline", Label: say.T("browser.page.remove"), Kind: menu.Chevron},
		}, []func(int){nil, nil, func(int) { b.place(address) }, func(int) {
			b.drop(address)
			sh.Pop()
		}}
	}}
}

// choose shows a site's drop-down list as a page of its own.
func (a *App) choose(page *engine.Hidable, options []option, at int) {
	if len(options) == 0 {
		return
	}
	address := a.web.page.Location()
	var list *shell.Page
	list = &shell.Page{Title: site(address), Build: func() ([]menu.Row, []func(int)) {
		rows := make([]menu.Row, 0, len(options))
		taps := make([]func(int), 0, len(options))
		for i, o := range options {
			if o.Off {
				continue
			}
			rows = append(rows, menu.Row{Label: strings.TrimSpace(o.Text), Chosen: i == at})
			taps = append(taps, func(int) {
				pick(page, i)
				a.o.Shell.Remove(list)
			})
		}
		return slices.Clip(rows), taps
	}}
	a.mu.Lock()
	a.list = list
	a.mu.Unlock()
	a.o.Shell.Push(list)
}
