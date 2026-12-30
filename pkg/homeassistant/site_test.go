package homeassistant

import (
	"net"
	"net/url"
	"testing"
)

func parsed(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestTheAddressIsTheConfiguredOneThenTheFoundOne(t *testing.T) {
	set := ""
	s := &Site{Setting: func() string { return set }}
	if got := s.URL(); got != "" {
		t.Errorf("nothing found gave %q", got)
	}
	s.own = read([]string{"internal_url=http://ha.example:8123/"}, nil, 8123)
	if got := s.URL(); got != "http://ha.example:8123" {
		t.Errorf("found address is %q", got)
	}
	set = " https://other.example/ "
	if got := s.URL(); got != "https://other.example" {
		t.Errorf("configured address is %q", got)
	}
}

func TestOnlyHomeAssistantsOwnLinksMove(t *testing.T) {
	set := ""
	s := &Site{Setting: func() string { return set }}
	s.own = read(
		[]string{"internal_url=http://ha.example:8123", "external_url=https://ha.example.net"},
		[]net.IP{net.IPv4(192, 0, 2, 1), net.IPv4(198, 51, 100, 1)},
		8123,
	)
	if got := s.Readdress(parsed(t, "http://192.0.2.1:8123/api/x")); got != nil {
		t.Errorf("nothing configured moved a link to %s", got)
	}

	set = "http://198.51.100.1:8123"
	for from, want := range map[string]string{
		"http://192.0.2.1:8123/api/tts_proxy/a.mp3?token=1": "http://198.51.100.1:8123/api/tts_proxy/a.mp3?token=1",
		"http://HA.example:8123/media/a%2Fb.mp3":            "http://198.51.100.1:8123/media/a%2Fb.mp3",
		"https://ha.example.net:443/local/a.png":            "http://198.51.100.1:8123/local/a.png",
		"http://198.51.100.1:8123/local/a.png":              "",
		"http://192.0.2.1:8095/imageproxy":                  "",
		"https://music.example/a.mp3":                       "",
	} {
		got := ""
		if u := s.Readdress(parsed(t, from)); u != nil {
			got = u.String()
		}
		if got != want {
			t.Errorf("%s moved to %q, want %q", from, got, want)
		}
	}
}

func TestTheConfiguredAddressPicksAmongSeveralHomeAssistants(t *testing.T) {
	first := read(nil, []net.IP{net.IPv4(192, 0, 2, 1)}, 8123)
	second := read(nil, []net.IP{net.IPv4(192, 0, 2, 2)}, 8123)
	set := ""
	s := &Site{Setting: func() string { return set }}
	if got := s.choose([]announced{first, second}); got.url != first.url {
		t.Errorf("chose %q", got.url)
	}
	set = "http://192.0.2.2:8123"
	if got := s.choose([]announced{first, second}); got.url != second.url {
		t.Errorf("chose %q", got.url)
	}
}
