package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ygelfand/libcountertop/pkg/homeassistant"
)

// Hour is one hour of a forecast; a detail the weather service leaves out is nil.
type Hour struct {
	At          time.Time
	Condition   string
	Temperature *float64
	Feels       *float64
	Rain        *float64
	Chance      *float64
	Wind        *float64
	Gust        *float64
	Bearing     *float64
	Humidity    *float64
	Dew         *float64
	UV          *float64
	Cloud       *float64
}

type hourly struct {
	entity string
	hours  []Hour
	at     time.Time
	asking bool
}

func (w *Weather) hourlyEntity() string {
	cfg := w.opts.Settings.Read()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, id := range []string{cfg.Forecast, cfg.Entity} {
		id = strings.TrimSpace(id)
		if slices.ContainsFunc(w.offered, func(e homeassistant.Entity) bool {
			return e.ID == id && slices.Contains(Kinds(e), KindHourly)
		}) {
			return id
		}
	}
	return ""
}

// Hourly is the forecast from the current hour on, empty when the weather service has none by the hour.
func (w *Weather) Hourly() []Hour {
	if !w.opts.Home.Read().Enabled || w.opts.Controller.Access() != homeassistant.Allowed {
		return nil
	}
	if _, _, fetched := w.Offered(); !fetched {
		w.Fetch()
		return nil
	}
	entity := w.hourlyEntity()
	if entity == "" {
		return nil
	}
	w.mu.Lock()
	if w.hourly.entity != entity {
		w.hourly = hourly{entity: entity}
	}
	hours := w.hourly.hours
	due := !w.hourly.asking && time.Since(w.hourly.at) > forecastStale
	if due {
		w.hourly.asking = true
	}
	w.mu.Unlock()
	if due {
		go w.fetchHourly(entity)
	}
	return w.toCurrent(entity).hours(upcoming(hours, time.Now()))
}

func upcoming(hours []Hour, now time.Time) []Hour {
	from := now.Truncate(time.Hour)
	i := slices.IndexFunc(hours, func(h Hour) bool { return !h.At.Before(from) })
	if i < 0 {
		return nil
	}
	return hours[i:]
}

func (w *Weather) fetchHourly(entity string) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchWait)
	defer cancel()
	raw, err := w.opts.Controller.Ask(ctx, forecastAction, map[string]string{
		"entity_id": entity,
		"type":      string(KindHourly),
	}, nil, forecastShape)
	var hours []Hour
	if err == nil {
		hours, err = parseHourly(raw, entity, time.Local)
	}
	w.mu.Lock()
	if w.hourly.entity == entity {
		w.hourly.asking, w.hourly.at = false, time.Now()
		if err == nil {
			w.hourly.hours = hours
		}
	}
	w.mu.Unlock()
	if err != nil {
		slog.Info("weather forecast", "entity", entity, "kind", KindHourly, "err", err)
		return
	}
	w.opts.Redraw()
}

func parseHourly(raw json.RawMessage, entity string, loc *time.Location) ([]Hour, error) {
	var all map[string]struct {
		Forecast []struct {
			Datetime    string   `json:"datetime"`
			Condition   string   `json:"condition"`
			Temperature *float64 `json:"temperature"`
			Feels       *float64 `json:"apparent_temperature"`
			Rain        *float64 `json:"precipitation"`
			Chance      *float64 `json:"precipitation_probability"`
			Wind        *float64 `json:"wind_speed"`
			Gust        *float64 `json:"wind_gust_speed"`
			Bearing     any      `json:"wind_bearing"`
			Humidity    *float64 `json:"humidity"`
			Dew         *float64 `json:"dew_point"`
			UV          *float64 `json:"uv_index"`
			Cloud       *float64 `json:"cloud_coverage"`
		} `json:"forecast"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("weather: the hourly forecast: %w", err)
	}
	var out []Hour
	for _, f := range all[entity].Forecast {
		at, err := time.Parse(time.RFC3339, f.Datetime)
		if err != nil || f.Temperature == nil {
			continue
		}
		out = append(out, Hour{
			At: at.In(loc), Condition: f.Condition, Temperature: f.Temperature, Feels: f.Feels,
			Rain: f.Rain, Chance: f.Chance, Wind: f.Wind, Gust: f.Gust,
			Bearing: bearing(f.Bearing), Humidity: f.Humidity, Dew: f.Dew, UV: f.UV, Cloud: f.Cloud,
		})
	}
	slices.SortStableFunc(out, func(a, b Hour) int { return a.At.Compare(b.At) })
	return out, nil
}

var compass = []string{
	"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE",
	"S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW",
}

// Home Assistant gives a wind bearing in degrees or as a compass point.
func bearing(v any) *float64 {
	switch b := v.(type) {
	case float64:
		return &b
	case string:
		if i := slices.Index(compass, strings.ToUpper(strings.TrimSpace(b))); i >= 0 {
			deg := float64(i) * 360 / float64(len(compass))
			return &deg
		}
	}
	return nil
}
