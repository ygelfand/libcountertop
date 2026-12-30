package homeassistant

import (
	"context"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/libp2p/zeroconf/v2"

	"github.com/ygelfand/libcountertop/pkg/network/mdnsresolve"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
)

const (
	siteService = "_home-assistant._tcp"
	siteDomain  = "local."
	siteListen  = 4 * time.Second
	siteEvery   = 5 * time.Minute
)

// Site is where Home Assistant's web server is: the configured address, or the one found on the network.
type Site struct {
	Setting func() string

	mu  sync.Mutex
	own announced
}

type announced struct {
	url     string
	origins []string
}

func (s *Site) Name() string { return "home assistant site" }

func (s *Site) Configured() string {
	if s.Setting == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(s.Setting()), "/")
}

func (s *Site) URL() string {
	if u := s.Configured(); u != "" {
		return u
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.own.url
}

// Readdress moves a link to one of Home Assistant's own addresses to the configured one, and is nil for any other link.
func (s *Site) Readdress(link *url.URL) *url.URL {
	to, err := url.Parse(s.Configured())
	if err != nil || to.Host == "" {
		return nil
	}
	from := origin(link)
	s.mu.Lock()
	ours := slices.Contains(s.own.origins, from)
	s.mu.Unlock()
	if !ours || from == origin(to) {
		return nil
	}
	moved := *link
	moved.Scheme, moved.Host = to.Scheme, to.Host
	moved.Path = to.Path + link.Path
	if link.RawPath != "" {
		moved.RawPath = to.EscapedPath() + link.RawPath
	}
	return &moved
}

func (s *Site) Run(ctx context.Context) error {
	for {
		if a := s.choose(browse(ctx)); a.url != "" {
			s.mu.Lock()
			changed := s.own.url != a.url
			s.own = a
			s.mu.Unlock()
			if changed {
				slog.Info("Home Assistant found", "url", a.url)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(siteEvery):
		}
	}
}

func (s *Site) choose(all []announced) announced {
	if len(all) == 0 {
		return announced{}
	}
	if to, err := url.Parse(s.Configured()); err == nil && to.Host != "" {
		for _, a := range all {
			if slices.Contains(a.origins, origin(to)) {
				return a
			}
		}
	}
	return all[0]
}

func browse(ctx context.Context) []announced {
	ctx, cancel := context.WithTimeout(ctx, siteListen)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry, 4)
	done := make(chan struct{})
	safe.Go("home assistant browse", func() {
		defer close(done)
		if err := zeroconf.Browse(ctx, siteService, siteDomain, entries); err != nil {
			slog.Debug("home assistant browse", "err", err)
		}
	})
	var found []announced
	for {
		select {
		case <-ctx.Done():
			<-done
			return found
		case e, ok := <-entries:
			if !ok {
				<-done
				return found
			}
			addrs := e.AddrIPv4
			if len(addrs) == 0 {
				if a4, ok := mdnsresolve.IPv4(ctx, e.HostName); ok {
					addrs = []net.IP{net.IP(a4.AsSlice())}
				}
			}
			if a := read(e.Text, addrs, e.Port); a.url != "" {
				found = append(found, a)
			}
		}
	}
}

func read(text []string, addrs []net.IP, port int) announced {
	txt := map[string]string{}
	for _, kv := range text {
		k, v, _ := strings.Cut(kv, "=")
		txt[strings.ToLower(k)] = strings.TrimRight(v, "/")
	}
	var a announced
	add := func(link string, usable bool) {
		u, err := url.Parse(link)
		if err != nil || u.Host == "" {
			return
		}
		if usable && a.url == "" {
			a.url = link
		}
		if o := origin(u); !slices.Contains(a.origins, o) {
			a.origins = append(a.origins, o)
		}
	}
	add(txt["internal_url"], true)
	add(txt["base_url"], true)
	for _, ip := range addrs {
		add("http://"+net.JoinHostPort(ip.String(), strconv.Itoa(port)), true)
	}
	add(txt["external_url"], false)
	return a
}

func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		}
	}
	return strings.ToLower(u.Scheme + "://" + net.JoinHostPort(u.Hostname(), port))
}
