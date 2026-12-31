package browserapp

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ygelfand/libcountertop/pkg/display/apps"
	"github.com/ygelfand/libcountertop/pkg/say"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

// The web page gives this domain a section of its own, with a tab per slot.
const webAppsDomain = "webapps"

var (
	slotted   = regexp.MustCompile(`^` + webAppsDomain + `\.(setting|option)\.web(\d+)_(.+)$`)
	slotGroup = regexp.MustCompile(`^` + webAppsDomain + `\.group\.webapp(\d+)$`)
)

// general is the catalog key every slot shares, with the slot's own values for it.
func general(key string) (string, map[string]any) {
	if m := slotGroup.FindStringSubmatch(key); m != nil {
		return webAppsDomain + ".group.webapp", map[string]any{"N": m[1]}
	}
	if m := slotted.FindStringSubmatch(key); m != nil {
		return webAppsDomain + "." + m[1] + "." + m[3], map[string]any{
			"Icon": schema.DefaultWebAppIcon,
		}
	}
	return key, nil
}

var slotMessages = setting.Messages{
	Text: func(key string) string {
		general, values := general(key)
		if values == nil {
			return say.T(general)
		}
		return say.F(general, values)
	},
	Missing: func(key string) bool {
		general, _ := general(key)
		return say.Missing(general)
	},
}

func editApp(c *schema.Browser, slot int, change func(*schema.WebApp)) {
	list := slices.Clone(c.Apps)
	for len(list) <= slot {
		list = append(list, schema.WebApp{})
	}
	change(&list[slot])
	c.Apps = list
}

func (b *Browser) slotRows(slot int, group setting.Group) []setting.Setting[schema.Browser] {
	row := func(field, icon string, kind setting.Kind) setting.Setting[schema.Browser] {
		return setting.Setting[schema.Browser]{
			Name: schema.WebAppID(slot) + "_" + field, Kind: kind, Group: group, Icon: icon,
			NoEntity: true,
		}
	}
	address := row("address", "mdi:web", setting.Text)
	address.Read = func(c *schema.Browser) string { return c.App(slot).Address }
	address.Write = func(c *schema.Browser, v string) error {
		v = strings.TrimSpace(v)
		if v != "" {
			if v = page(v); v == "" {
				return errors.New(
					"a web app needs an address, like example.com or 192.168.1.20:3000",
				)
			}
		}
		editApp(c, slot, func(a *schema.WebApp) { a.Address = v })
		return nil
	}
	name := row("name", "mdi:rename", setting.Text)
	name.Read = func(c *schema.Browser) string { return c.App(slot).Name }
	name.Write = func(c *schema.Browser, v string) error {
		if v = strings.TrimSpace(v); v != "" {
			v = label(v, "")
		}
		editApp(c, slot, func(a *schema.WebApp) { a.Name = v })
		return nil
	}
	icon := row("icon", "mdi:emoticon-outline", setting.Choice)
	icon.Options = []setting.Option{{Value: "", Key: "default"}}
	icon.More = func() []setting.Option { return apps.IconChoices(b.read().App(slot).Icon) }
	icon.Read = func(c *schema.Browser) string { return c.App(slot).Icon }
	icon.Write = func(c *schema.Browser, v string) error {
		v, err := apps.IconNamed(v)
		if err != nil {
			return err
		}
		editApp(c, slot, func(a *schema.WebApp) { a.Icon = v })
		return nil
	}
	return []setting.Setting[schema.Browser]{address, name, icon}
}

func (b *Browser) slotTable() *setting.Table[schema.Browser] {
	var rows []setting.Setting[schema.Browser]
	var groups []setting.Group
	for slot := range schema.WebAppSlots {
		group := setting.Group("Web app " + strconv.Itoa(slot+1))
		groups = append(groups, group)
		rows = append(rows, b.slotRows(slot, group)...)
	}
	return setting.NewTable(webAppsDomain, groups, rows, slotMessages)
}

// place makes a saved page an app of its own, or takes that back; false when every slot is used.
func (b *Browser) place(address string) bool {
	c := b.read()
	slot := c.AppAt(address)
	if slot >= 0 {
		b.change(func(c *schema.Browser) {
			editApp(c, slot, func(a *schema.WebApp) { *a = schema.WebApp{} })
		})
		return true
	}
	free := c.AppAt("")
	if free < 0 {
		return false
	}
	name := ""
	if at := c.Saved(address); at >= 0 {
		name = c.Pages[at].Name
	}
	b.change(func(c *schema.Browser) {
		editApp(
			c,
			free,
			func(a *schema.WebApp) { *a = schema.WebApp{Name: name, Address: address} },
		)
	})
	return true
}

// placeApps keeps the Apps screen showing the saved web apps.
func (a *App) placeApps() {
	c := a.o.Browser.read()
	a.mu.Lock()
	had := a.placed
	for slot := range a.placed {
		a.placed[slot] = c.App(slot)
	}
	now := a.placed
	a.mu.Unlock()
	for slot, want := range now {
		if had[slot] == want {
			continue
		}
		id := schema.WebAppID(slot)
		if had[slot].Address != "" {
			a.o.Apps.Remove(id)
		}
		if want.Address != "" {
			a.o.Apps.Add(apps.App{
				ID:   id,
				Name: func() string { return cmp.Or(want.Name, site(want.Address)) },
				Icon: cmp.Or(want.Icon, schema.DefaultWebAppIcon),
				Open: func() { a.show(want.Address, true) },
			})
		}
	}
	if had != now {
		a.o.Redraw()
	}
}
