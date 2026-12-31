package weather

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAnHourKeepsOnlyTheDetailsItsServiceGives(t *testing.T) {
	raw := json.RawMessage(`{"weather.home":{"forecast":[
		{"datetime":"2026-06-01T15:00:00+00:00","condition":"rainy","temperature":20.5,
		 "precipitation":1.2,"precipitation_probability":80,"wind_speed":14,"wind_gust_speed":22,
		 "wind_bearing":"SW","humidity":71,"uv_index":3,"cloud_coverage":90},
		{"datetime":"2026-06-01T14:00:00+00:00","condition":"sunny","temperature":21,"wind_bearing":190},
		{"datetime":"2026-06-01T16:00:00+00:00","condition":"sunny"},
		{"datetime":"soon","temperature":4}
	]}}`)
	hours, err := parseHourly(raw, "weather.home", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(hours) != 2 {
		t.Fatalf("%d hours, want the two with a time and a temperature", len(hours))
	}
	first, second := hours[0], hours[1]
	if first.At.Hour() != 14 || first.Rain != nil || first.Humidity != nil ||
		*first.Bearing != 190 {
		t.Errorf("the first hour is %+v", first)
	}
	for name, v := range map[string]struct {
		got  *float64
		want float64
	}{
		"rain": {second.Rain, 1.2}, "chance": {second.Chance, 80}, "gust": {second.Gust, 22},
		"bearing": {second.Bearing, 225}, "cloud": {second.Cloud, 90},
	} {
		if v.got == nil || *v.got != v.want {
			t.Errorf("the second hour's %s is %v, want %v", name, v.got, v.want)
		}
	}
	if second.Feels != nil {
		t.Errorf("the second hour feels like %v, which the service never said", *second.Feels)
	}
}

func TestPastHoursAreLeftOut(t *testing.T) {
	at := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	var hours []Hour
	for i := range 6 {
		hours = append(hours, Hour{At: at.Add(time.Duration(i) * time.Hour)})
	}
	got := upcoming(hours, at.Add(2*time.Hour+40*time.Minute))
	if len(got) != 4 || got[0].At.Hour() != 14 {
		t.Errorf("%d hours left from %v, want 4 from 14:00", len(got), got[0].At)
	}
	if upcoming(hours, at.Add(9*time.Hour)) != nil {
		t.Error("a forecast that is all past still has hours")
	}
}
