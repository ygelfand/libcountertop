package castgroups

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/libp2p/zeroconf/v2"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/network/mdnsresolve"
	"github.com/ygelfand/libcountertop/pkg/runtime/safe"
)

const (
	actingLeader = 1
	leaderLookup = 3 * time.Second
)

var ErrNoLeader = errors.New("castgroups: no device is leading the group")

type zoneDevice struct {
	instance string
	host     string
	addrs    []netip.Addr
	port     int
	groups   map[string]int
}

func zoneGroups(text []string) map[string]int {
	groups := map[string]int{}
	for _, t := range text {
		uuid, rest, ok := strings.Cut(t, "=")
		if !ok || uuid == "id" {
			continue
		}
		flags, _, ok := strings.Cut(rest, "|")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(flags)
		if err != nil {
			continue
		}
		groups[uuid] = n
	}
	return groups
}

func leaderOf(devices []zoneDevice, group, self string) (netip.AddrPort, bool) {
	for _, d := range devices {
		if d.instance == self || d.groups[group]&actingLeader == 0 {
			continue
		}
		for _, a := range d.addrs {
			if a.Is4() {
				return netip.AddrPortFrom(a, uint16(d.port)), true
			}
		}
		if len(d.addrs) > 0 {
			return netip.AddrPortFrom(d.addrs[0], uint16(d.port)), true
		}
	}
	return netip.AddrPort{}, false
}

func FindLeader(parent context.Context, group, self string) (netip.AddrPort, error) {
	ctx, cancel := context.WithTimeout(parent, leaderLookup)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry, 16)
	done := make(chan struct{})
	safe.Go("cast zone browse", func() {
		defer close(done)
		if err := zeroconf.Browse(ctx, cast.ZoneServiceType, "local.", entries); err != nil {
			slog.Debug("cast zone browse", "err", err)
		}
	})
	var seen []zoneDevice
	for {
		select {
		case <-done:
			return netip.AddrPort{}, fmt.Errorf(
				"%w %s (%d devices seen)",
				ErrNoLeader,
				group,
				len(seen),
			)
		case e, ok := <-entries:
			if !ok {
				<-done
				return netip.AddrPort{}, fmt.Errorf(
					"%w %s (%d devices seen)",
					ErrNoLeader,
					group,
					len(seen),
				)
			}
			d := zoneDevice{
				instance: e.Instance,
				host:     e.HostName,
				port:     e.Port,
				groups:   zoneGroups(e.Text),
			}
			for _, ip := range append(e.AddrIPv4, e.AddrIPv6...) {
				if a, ok := netip.AddrFromSlice(ip); ok {
					d.addrs = append(d.addrs, a.Unmap())
				}
			}
			seen = append(seen, d)
			if at, ok := leaderOf([]zoneDevice{d}, group, self); ok {
				cancel()
				<-done
				if !at.Addr().Is4() {
					if a4, ok := mdnsresolve.IPv4(parent, d.host); ok {
						at = netip.AddrPortFrom(a4, at.Port())
					}
				}
				return at, nil
			}
		}
	}
}
