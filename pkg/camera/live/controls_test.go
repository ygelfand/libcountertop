package live

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/camera/camerafeed"
	"github.com/ygelfand/libcountertop/pkg/camera/session"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type memory struct{ cam schema.Camera }

func (m *memory) Read() schema.Camera { return m.cam }

func (m *memory) Update(change func(*schema.Camera)) error {
	change(&m.cam)
	return nil
}

func (m *memory) camera() *Camera {
	m.cam = schema.DefaultCamera()
	return New(Options{
		Vendor:  levelled,
		Streams: Streams{Main: []string{"1280x720"}, MainDefault: "1280x720"},
		Saved:   m.Read,
		Writer:  func() schema.CameraWriter { return schema.NewCameraWriter(m) },
	})
}

func TestABadValueIsRefusedBeforeItIsSaved(t *testing.T) {
	var m memory
	if err := m.camera().Controls().Change("ev", "9"); err == nil {
		t.Error("an exposure out of range was accepted")
	}
	if len(m.cam.Settings) != 0 {
		t.Errorf("saved %v anyway", m.cam.Settings)
	}
}

func TestAGoodValueIsSavedAndReadBack(t *testing.T) {
	var m memory
	knobs := m.camera().Controls()
	if err := knobs.Change("ev", "1"); err != nil {
		t.Fatal(err)
	}
	if got, err := knobs.Value("ev"); err != nil || got != "1" {
		t.Errorf("reads back %q, %v", got, err)
	}
	if m.cam.Settings["ev"] != "1" {
		t.Errorf("saved %v", m.cam.Settings)
	}
}

type stubTransport struct {
	closed chan struct{}
	once   sync.Once
}

func (s *stubTransport) Next(time.Duration) (camerafeed.Frame, error) {
	<-s.closed
	return camerafeed.Frame{}, net.ErrClosed
}
func (s *stubTransport) AskStill() error        { return nil }
func (s *stubTransport) AskKey() error          { return nil }
func (s *stubTransport) Want(bool, bool) error  { return nil }
func (s *stubTransport) SetParams(string) error { return nil }
func (s *stubTransport) Close() error           { s.once.Do(func() { close(s.closed) }); return nil }

// turning is camera() for a device that can keep its camera open.
func (m *memory) turning() *Camera {
	m.cam = schema.DefaultCamera()
	return New(Options{
		Vendor:  levelled,
		Streams: Streams{Main: []string{"1280x720"}, MainDefault: "1280x720"},
		Turn:    func() int { return 0 },
		Open: func(camerafeed.Config) (session.Transport, error) {
			return &stubTransport{closed: make(chan struct{})}, nil
		},
		Saved:  m.Read,
		Writer: func() schema.CameraWriter { return schema.NewCameraWriter(m) },
	})
}

func TestKeepOpenIsOnlyOfferedWhenTheCameraCanStayOpen(t *testing.T) {
	var m memory
	if _, err := m.camera().Controls().Value("keep_open"); err == nil {
		t.Error("a camera without Turn offers keep_open")
	}
	if got, err := m.turning().Controls().Value("keep_open"); err != nil || got != "on" {
		t.Errorf("keep_open reads %q, %v, want on", got, err)
	}
}

func TestTurningKeepOpenOffReachesTheHub(t *testing.T) {
	var m memory
	c := m.turning()
	if err := c.Controls().Change("keep_open", "off"); err != nil {
		t.Fatal(err)
	}
	if m.cam.Settings["keep_open"] != "off" {
		t.Errorf("saved %v", m.cam.Settings)
	}
	if c.Sessions().Keeping() {
		t.Error("the hub still keeps the camera open")
	}
}

func TestASavedKeepOffAppliesAtStart(t *testing.T) {
	var m memory
	c := m.turning()
	if m.cam.Settings == nil {
		m.cam.Settings = map[string]string{}
	}
	m.cam.Settings["keep_open"] = "off"
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if c.Sessions().Keeping() {
		t.Error("a saved keep_open off was not applied at start")
	}
}

func TestResetPutsKeepOpenBackOn(t *testing.T) {
	var m memory
	c := m.turning()
	if err := c.Controls().Change("keep_open", "off"); err != nil {
		t.Fatal(err)
	}
	if err := c.Reset(); err != nil {
		t.Fatal(err)
	}
	if !c.Sessions().Keeping() {
		t.Error("reset left keep_open off")
	}
}
