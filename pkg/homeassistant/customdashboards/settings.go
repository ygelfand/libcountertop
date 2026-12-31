package customdashboards

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ygelfand/libcountertop/pkg/display/apps"
	"github.com/ygelfand/libcountertop/pkg/say"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type Setting = setting.Setting[schema.Dashboards]

// The web page gives this domain a section of its own, with a tab per slot.
const domain = "customdashboards"

const nameMost = 40

func group(slot int) setting.Group { return setting.Group("Dashboard " + strconv.Itoa(slot+1)) }

func name(slot int, field string) string {
	return "custom" + strconv.Itoa(slot+1) + "_" + field
}

var (
	slotted   = regexp.MustCompile(`^` + domain + `\.(setting|option)\.custom(\d+)_(.+)$`)
	slotGroup = regexp.MustCompile(`^` + domain + `\.group\.dashboard(\d+)$`)
)

// general is the catalog key every slot shares, with the slot's own values for it.
func general(key string) (string, map[string]any) {
	if m := slotGroup.FindStringSubmatch(key); m != nil {
		return domain + ".group.dashboard", map[string]any{"N": m[1]}
	}
	if m := slotted.FindStringSubmatch(key); m != nil {
		n, _ := strconv.Atoi(m[2])
		return domain + "." + m[1] + "." + m[3], map[string]any{
			"ID":   schema.SlotID(n - 1),
			"Icon": schema.DefaultDashboardIcon,
		}
	}
	return key, nil
}

var messages = setting.Messages{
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

var id = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

var builtin = []string{
	schema.AppPlayer, schema.AppCalls, schema.AppMirror, schema.AppShopping,
	schema.AppCalendar, schema.AppRadio, schema.AppMusic, schema.AppRadar,
	schema.AppAlarms, schema.AppCameras, schema.AppLights, schema.AppSwitches,
	schema.AppDoorbell, schema.AppPhotos, schema.AppPlex, schema.AppJellyfin,
	schema.AppTwitch, schema.AppRecipes, schema.AppThermostat, schema.AppTimers,
	schema.AppHomeAlarm, schema.AppTV, schema.AppYouTube, schema.AppIPTV,
	schema.AppCast, schema.AppForecast,
	schema.AppStremio,
	schema.AppBrowser,
}

// edit changes one slot of a fresh copy of the list, so the saved list is never written in place.
func edit(c *schema.Dashboards, slot int, change func(*schema.CustomDashboard)) {
	list := slices.Clone(c.List)
	for len(list) <= slot {
		list = append(list, schema.CustomDashboard{})
	}
	change(&list[slot])
	c.List = list
}

func text(
	slot int,
	field, icon string,
	most int,
	at func(*schema.CustomDashboard) *string,
) Setting {
	return Setting{
		Name:     name(slot, field),
		Kind:     setting.Text,
		Group:    group(slot),
		Icon:     icon,
		NoEntity: true,
		Read:     func(c *schema.Dashboards) string { d := c.Slot(slot); return *at(&d) },
		Write: func(c *schema.Dashboards, v string) error {
			r := []rune(strings.TrimSpace(v))
			if most > 0 && len(r) > most {
				r = r[:most]
			}
			edit(c, slot, func(d *schema.CustomDashboard) { *at(d) = string(r) })
			return nil
		},
	}
}

func (d *Dashboards) rows(slot int) []Setting {
	return []Setting{
		text(slot, "name", "mdi:rename", nameMost,
			func(d *schema.CustomDashboard) *string { return &d.Name }),
		{
			Name:     name(slot, "dashboard"),
			Kind:     setting.Choice,
			Group:    group(slot),
			Icon:     "mdi:view-dashboard",
			NoEntity: true,
			Options:  []setting.Option{{Value: "", Key: "none"}},
			More:     d.dashboardChoices,
			Read:     func(c *schema.Dashboards) string { return c.Slot(slot).Dashboard },
			Write: func(c *schema.Dashboards, v string) error {
				v = strings.Trim(strings.TrimSpace(v), "/")
				edit(c, slot, func(d *schema.CustomDashboard) {
					if d.Dashboard != v {
						d.View = ""
					}
					d.Dashboard = v
				})
				return nil
			},
		},
		{
			Name:     name(slot, "view"),
			Kind:     setting.Choice,
			Group:    group(slot),
			Icon:     "mdi:view-carousel",
			NoEntity: true,
			Options:  []setting.Option{{Value: "", Key: "first"}},
			More:     d.viewChoices(slot),
			Read:     func(c *schema.Dashboards) string { return c.Slot(slot).View },
			Write: func(c *schema.Dashboards, v string) error {
				v = strings.Trim(strings.TrimSpace(v), "/")
				edit(c, slot, func(d *schema.CustomDashboard) { d.View = v })
				return nil
			},
		},
		{
			Name:     name(slot, "app"),
			Kind:     setting.Text,
			Group:    group(slot),
			Icon:     "mdi:identifier",
			NoEntity: true,
			Read:     func(c *schema.Dashboards) string { return c.Slot(slot).ID },
			Write: func(c *schema.Dashboards, v string) error {
				v = strings.TrimSpace(v)
				if err := usable(c, slot, v); err != nil {
					return err
				}
				edit(c, slot, func(d *schema.CustomDashboard) { d.ID = v })
				return nil
			},
		},
		{
			Name:     name(slot, "icon"),
			Kind:     setting.Choice,
			Group:    group(slot),
			Icon:     "mdi:emoticon-outline",
			NoEntity: true,
			Options:  []setting.Option{{Value: "", Key: "default"}},
			More:     func() []setting.Option { return apps.IconChoices(d.current(slot).Icon) },
			Read:     func(c *schema.Dashboards) string { return c.Slot(slot).Icon },
			Write: func(c *schema.Dashboards, v string) error {
				v, err := apps.IconNamed(v)
				if err != nil {
					return err
				}
				edit(c, slot, func(d *schema.CustomDashboard) { d.Icon = v })
				return nil
			},
		},
		{
			Name:     name(slot, "kept"),
			Kind:     setting.Toggle,
			Group:    group(slot),
			Icon:     "mdi:pin-outline",
			NoEntity: true,
			Read:     func(c *schema.Dashboards) string { return setting.OnOff(c.Slot(slot).Kept) },
			Write: func(c *schema.Dashboards, v string) error {
				on, ok := setting.Boolean(v)
				if !ok {
					return fmt.Errorf("keep loaded takes on or off, not %q", v)
				}
				edit(c, slot, func(d *schema.CustomDashboard) { d.Kept = on })
				return nil
			},
		},
	}
}

func usable(c *schema.Dashboards, slot int, v string) error {
	if v == "" {
		return nil
	}
	if !id.MatchString(v) {
		return fmt.Errorf("app ID %q needs lowercase letters, digits, - or _", v)
	}
	if slices.Contains(builtin, v) {
		return fmt.Errorf("app ID %q is a built-in app", v)
	}
	for other := range schema.WebAppSlots {
		if schema.WebAppID(other) == v {
			return fmt.Errorf("app ID %q is a web app's", v)
		}
	}
	for other := range schema.DashboardSlots {
		if other != slot && c.AppID(other) == v {
			return fmt.Errorf("app ID %q is custom dashboard %d's", v, other+1)
		}
	}
	return nil
}

var tesseraRow = Setting{
	Name:     "tessera",
	Kind:     setting.Toggle,
	Icon:     "mdi:tablet-dashboard",
	NoEntity: true,
	Read:     func(c *schema.Dashboards) string { return setting.OnOff(c.Tessera) },
	Write: func(c *schema.Dashboards, v string) error {
		on, ok := setting.Boolean(v)
		if !ok {
			return fmt.Errorf("tessera takes on or off, not %q", v)
		}
		c.Tessera = on
		return nil
	},
}

func (d *Dashboards) table() *setting.Table[schema.Dashboards] {
	all := []Setting{tesseraRow}
	groups := make([]setting.Group, 0, schema.DashboardSlots)
	for slot := range schema.DashboardSlots {
		all = append(all, d.rows(slot)...)
		groups = append(groups, group(slot))
	}
	return setting.NewTable(domain, groups, all, messages)
}
