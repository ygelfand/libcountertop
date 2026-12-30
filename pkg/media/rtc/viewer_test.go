package rtc

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

type ear struct {
	mu    sync.Mutex
	heard int
}

func (e *ear) Play(pcm []int16) {
	e.mu.Lock()
	e.heard += len(pcm)
	e.mu.Unlock()
}

func (e *ear) samples() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.heard
}

func TestAViewerReceivesACamera(t *testing.T) {
	screen, speaker := &wall{}, &ear{}
	v, err := NewViewer(screen.Show, speaker.Play, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	camera, err := New(Media{Audio: &tone{freq: 440}, Camera: &film{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer, err := v.Offer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := camera.Accept(ctx, offer)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Answered(answer); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && len(screen.frames()) < 10 {
		time.Sleep(100 * time.Millisecond)
	}
	got := screen.frames()
	if len(got) < 10 {
		t.Fatalf("viewer showed %d frames", len(got))
	}
	if !got[0].Key {
		t.Fatal("first frame shown was not a keyframe")
	}
	if frames, keys := v.Received(); frames < 10 || keys == 0 {
		t.Fatalf("viewer counted %d frames, %d keys", frames, keys)
	}
	for time.Now().Before(deadline) && speaker.samples() < PlayRate/10*PlayChannels {
		time.Sleep(100 * time.Millisecond)
	}
	if n := speaker.samples(); n < PlayRate/10*PlayChannels {
		t.Fatalf("viewer played %d samples of the camera's audio, want at least 100 ms", n)
	}
}

func TestG711DecodesKnownCodes(t *testing.T) {
	cases := []struct {
		name   string
		decode func(byte) int16
		in     byte
		want   int16
	}{
		{"ulaw silence", ulaw, 0xff, 0},
		{"ulaw loudest negative", ulaw, 0x00, -32124},
		{"ulaw loudest positive", ulaw, 0x80, 32124},
		{"alaw smallest positive", alaw, 0xd5, 8},
		{"alaw smallest negative", alaw, 0x55, -8},
		{"alaw loudest positive", alaw, 0xaa, 32256},
	}
	for _, c := range cases {
		if got := c.decode(c.in); got != c.want {
			t.Errorf("%s: %#x decoded to %d, want %d", c.name, c.in, got, c.want)
		}
	}
}

func TestWidenFillsSixStereoSamplesPerInput(t *testing.T) {
	out := widen([]int16{600, 0}, 0)
	if len(out) != 2*widening*PlayChannels {
		t.Fatalf("widened to %d samples, want %d", len(out), 2*widening*PlayChannels)
	}
	if out[0] != 100 || out[1] != 100 || out[2*widening-1] != 600 || out[len(out)-1] != 0 {
		t.Fatalf("widened ramp %v", out)
	}
}

func TestTheOfferListsAudioVideoAndDataInThatOrder(t *testing.T) {
	for _, testCase := range []struct {
		name string
		play func([]int16)
	}{
		{name: "audio", play: func([]int16) {}},
		{name: "muted"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			viewer, err := NewViewer(func(Frame) {}, testCase.play, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer viewer.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			offer, err := viewer.Offer(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var media []string
			var audioSection []string
			inAudio := false
			for _, line := range strings.Split(offer, "\n") {
				line = strings.TrimSuffix(line, "\r")
				if strings.HasPrefix(line, "m=") {
					kind := strings.Fields(strings.TrimPrefix(line, "m="))[0]
					media = append(media, kind)
					inAudio = kind == "audio"
				}
				if inAudio {
					audioSection = append(audioSection, line)
				}
			}
			if got := strings.Join(media, ","); got != "audio,video,application" {
				t.Fatalf("media order %s, want audio,video,application", got)
			}
			audio := strings.Join(audioSection, "\n")
			if !strings.Contains(audio, "a=recvonly") ||
				!strings.Contains(strings.ToLower(audio), "opus/48000") {
				t.Fatalf("audio section is not a receive-only opus offer: %s", audio)
			}
			if !strings.HasSuffix(offer, "\n") {
				t.Fatal("SDP must end with a newline")
			}
		})
	}
}

func onlyIPv6(sdp string) (string, int) {
	var out []string
	left := 0
	for line := range strings.Lines(sdp) {
		if strings.HasPrefix(line, "a=candidate:") {
			if !strings.Contains(strings.Fields(line)[4], ":") {
				continue
			}
			left++
		}
		out = append(out, line)
	}
	return strings.Join(out, ""), left
}

func hasIPv6(t *testing.T) bool {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(addrs, func(a net.Addr) bool {
		n, ok := a.(*net.IPNet)
		return ok && n.IP.To4() == nil && n.IP.IsGlobalUnicast()
	})
}

func TestAViewerConnectsWhenOnlyIPv6Works(t *testing.T) {
	if !hasIPv6(t) {
		t.Skip("this machine has no IPv6 address")
	}
	connected := make(chan struct{})
	var once sync.Once
	viewer, err := NewViewer(func(Frame) {}, nil, func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateConnected {
			once.Do(func() { close(connected) })
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.Close()
	far, err := NewViewer(func(Frame) {}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer far.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer, err := viewer.Offer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	offer, left := onlyIPv6(offer)
	if left == 0 {
		t.Fatal("the viewer offered no IPv6 address")
	}
	if err := far.pc.SetRemoteDescription(
		webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer},
	); err != nil {
		t.Fatal(err)
	}
	reply, err := far.pc.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(far.pc)
	if err := far.pc.SetLocalDescription(reply); err != nil {
		t.Fatal(err)
	}
	<-gathered
	answer, _ := onlyIPv6(far.pc.LocalDescription().SDP)
	if err := viewer.Answered(answer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-connected:
	case <-ctx.Done():
		t.Fatal("the viewer never connected over IPv6")
	}
}
