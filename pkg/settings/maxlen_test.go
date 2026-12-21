package setting

import (
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"
)

// Home Assistant clips a text value to the length the device advertises, so
// each text entity must advertise its own setting's limit, not a shared one.
func TestTextEntityAdvertisesItsOwnLimit(t *testing.T) {
	type box struct{ Long, Plain string }
	saved := &box{}
	table := NewTable("box", []Group{"All"}, []Setting[box]{
		Words(Setting[box]{Name: "long", Group: "All"}, 1024,
			func(b *box) *string { return &b.Long }),
		{
			Name: "plain", Group: "All", Kind: Text,
			Read:  func(b *box) string { return b.Plain },
			Write: func(b *box, v string) error { b.Plain = v; return nil },
		},
	}, Messages{})
	c := &Controls[box]{
		Table: table,
		Read:  func() box { return *saved },
		Save:  func(Setting[box], string) error { return nil },
	}

	var limits []uint32
	for _, e := range c.Entities() {
		if text, ok := e.(*esphome.Text); ok {
			limits = append(limits, text.MaxLength)
		}
	}
	if len(limits) != 2 {
		t.Fatalf("%d text entities, want 2", len(limits))
	}
	if limits[0] != 1024 {
		t.Errorf("setting with a 1024 cap advertises %d, want 1024", limits[0])
	}
	if limits[1] != 255 {
		t.Errorf("setting with no cap advertises %d, want the 255 default", limits[1])
	}
}
