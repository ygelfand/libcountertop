package policy

import (
	"errors"
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/ygelfand/libcountertop/pkg/fetch"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestSaveFailureAppliesActiveConfiguration(t *testing.T) {
	defer fetch.Verify(true)
	active := true
	committed := false
	p := New(policySettings{active: &active, committed: &committed})
	p.Restore(true)
	p.SetVerify(false)
	if !p.Verifying() || !p.shown() {
		t.Fatal("failed write disabled verification")
	}
	committed = true
	p.SetVerify(false)
	if p.Verifying() || p.shown() {
		t.Fatal("post-rename error hid active configuration")
	}
}

func (p *Policy) shown() bool { return p.knobs.Entity("verify").(*esphome.Switch).Get() }

type policySettings struct{ active, committed *bool }

func (s policySettings) Read() schema.Network { return schema.Network{Verify: *s.active} }
func (s policySettings) Update(change func(*schema.Network)) error {
	c := s.Read()
	change(&c)
	if *s.committed {
		*s.active = c.Verify
	}
	return errors.New("save failure")
}

func TestTheHomeAddressIsTidiedOrRefused(t *testing.T) {
	row := NewTable().MustRow("home_url")
	for in, want := range map[string]string{
		"":                              "",
		" http://ha.example:8123/ ":     "http://ha.example:8123",
		"ha.example:8123":               "http://ha.example:8123",
		"https://ha.example/some/place": "https://ha.example/some/place",
	} {
		var c schema.Network
		if err := row.Write(&c, in); err != nil || c.HomeURL != want {
			t.Errorf("%q saved %q (%v), want %q", in, c.HomeURL, err, want)
		}
	}
	for _, in := range []string{"ftp://ha.example", "http://", "http://ha example"} {
		c := schema.Network{HomeURL: "http://kept.example"}
		if err := row.Write(
			&c,
			in,
		); !errors.Is(err, ErrAddress) ||
			c.HomeURL != "http://kept.example" {
			t.Errorf("%q: %v, saved %q", in, err, c.HomeURL)
		}
	}
}
