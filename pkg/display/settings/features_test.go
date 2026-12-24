package settings

import (
	"testing"

	"github.com/ygelfand/libcountertop/pkg/bluetooth/proxy"
	"github.com/ygelfand/libcountertop/pkg/display/menu"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func scanControls(at *schema.Bluetooth, saves *int) *setting.Controls[schema.Bluetooth] {
	return &setting.Controls[schema.Bluetooth]{
		Table: proxy.NewTable(),
		Read:  func() schema.Bluetooth { return *at },
		Save: func(s setting.Setting[schema.Bluetooth], v string) error {
			*saves++
			return s.Write(at, v)
		},
	}
}

func TestBluetoothScanRowSavesOncePerStep(t *testing.T) {
	at, saves := schema.DefaultBluetooth(), 0
	c := scanControls(&at, &saves)

	row, change := BluetoothScanRow(c)
	if row.Kind != menu.Slider || row.Level != 100 || row.Value != "9%" {
		t.Fatalf("default row is %+v", row)
	}

	for level := 100; level >= 0; level-- {
		change(level)
	}
	if at.Scan != schema.ScanShare1 {
		t.Errorf("dragged to the left end, scan = %q", at.Scan)
	}
	if saves != 3 {
		t.Errorf("%d saves for a drag across four steps, want 3", saves)
	}
	if row, _ := BluetoothScanRow(c); row.Level != 0 || row.Value != "1%" {
		t.Errorf("row at the left end is %+v", row)
	}
}

func TestBluetoothScanRowShowsOnlyWithTheProxyOn(t *testing.T) {
	at, saves := schema.DefaultBluetooth(), 0
	c := scanControls(&at, &saves)
	page := FeaturesPage(func() []Feature {
		return []Feature{
			{
				Key:   "features.proxy",
				On:    at.Proxy,
				Set:   func(on bool) { at.Proxy = on },
				Below: func() (menu.Row, func(int)) { return BluetoothScanRow(c) },
			},
			{Key: "features.speaker"},
		}
	}, nil)

	rows, taps := page.Build()
	if len(rows) != 2 {
		t.Fatalf("%d rows with the proxy off, want 2", len(rows))
	}
	taps[0](0)
	rows, taps = page.Build()
	if len(rows) != 3 || len(taps) != 3 || rows[1].Kind != menu.Slider {
		t.Fatalf("with the proxy on, rows are %+v", rows)
	}
}
