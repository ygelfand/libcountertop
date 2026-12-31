package apps

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/ygelfand/libcountertop/pkg/display/icons"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
)

// offerable are the icons offered for an app, kept to those the display's font draws.
var offerable = []string{
	"web", "newspaper",
	"view-dashboard", "view-dashboard-variant", "home", "floor-plan", "sofa", "bed",
	"silverware-fork-knife", "stove", "fridge", "washing-machine", "shower", "garage",
	"door", "lock", "shield-home", "cctv", "camera", "doorbell", "lightbulb",
	"lightbulb-group", "lamp", "thermostat", "thermometer", "radiator", "air-conditioner",
	"fan", "water", "flash", "lightning-bolt", "solar-power", "battery-charging",
	"ev-station", "car", "flower", "sprinkler", "tree", "weather-partly-cloudy",
	"calendar", "chart-line", "gauge", "speaker", "television", "music", "robot-vacuum",
	"server", "router-wireless", "cat", "dog", "account-group", "bell",
}

var iconsOffered = sync.OnceValue(func() []setting.Option {
	out := make([]setting.Option, 0, len(offerable))
	for _, name := range offerable {
		if icons.Named(name) == 0 {
			continue
		}
		label := strings.ReplaceAll(name, "-", " ")
		out = append(out, setting.Option{
			Value: "mdi:" + name,
			Label: strings.ToUpper(label[:1]) + label[1:],
		})
	}
	return out
})

// IconChoices are the icons to pick from, with the one in use even when it was set some other way.
func IconChoices(have string) []setting.Option {
	out := iconsOffered()
	if have == "" ||
		slices.ContainsFunc(out, func(o setting.Option) bool { return o.Value == have }) {
		return out
	}
	return append(slices.Clip(out), setting.Option{Value: have, Label: have})
}

// IconNamed is the icon a name or label stands for, empty for none.
func IconNamed(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	for _, o := range iconsOffered() {
		if strings.EqualFold(o.Value, v) || strings.EqualFold(o.Label, v) {
			return o.Value, nil
		}
	}
	name := strings.TrimPrefix(strings.ToLower(v), "mdi:")
	if icons.Named(name) == 0 {
		return "", fmt.Errorf("the display has no icon %q", v)
	}
	return "mdi:" + name, nil
}
