package compositor

import "github.com/ygelfand/libcountertop/pkg/display/compositor/internal/wayland"

// Chromium uses the objects it makes for this service without checking it was offered.
type dataDevices client

func (d *dataDevices) CreateDataSource(s *wayland.DataSource) {
	s.Listener = &dataSource{cl: (*client)(d), s: s}
}

func (d *dataDevices) GetDataDevice(v *wayland.DataDevice, _ *wayland.Seat) {
	v.Listener = &dataDevice{cl: (*client)(d), v: v}
}

type dataSource struct {
	cl *client
	s  *wayland.DataSource
}

func (*dataSource) Offer(string)                                  {}
func (*dataSource) SetActions(wayland.DataDeviceManagerDndAction) {}

func (d *dataSource) Destroy() {
	if d.cl.copied == d.s {
		d.cl.copied = nil
	}
	d.cl.gone(d.s.ID())
}

type dataDevice struct {
	cl *client
	v  *wayland.DataDevice
}

// StartDrag ends every drag as it starts.
func (*dataDevice) StartDrag(s *wayland.DataSource, _, _ *wayland.Surface, _ uint32) {
	if s != nil {
		s.Cancelled()
	}
}

func (d *dataDevice) SetSelection(s *wayland.DataSource, _ uint32) {
	if was := d.cl.copied; was != nil && was != s {
		was.Cancelled()
	}
	d.cl.copied = s
}

func (d *dataDevice) Release() { d.cl.gone(d.v.ID()) }
