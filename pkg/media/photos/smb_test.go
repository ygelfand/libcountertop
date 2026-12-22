package photos

import (
	"context"
	"errors"
	"testing"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestSMBProvider(t *testing.T) {
	cfg := schema.DefaultPhotos()
	s := SMB()
	if s.Status(cfg) != Off {
		t.Fatal("SMB must be opt-in")
	}
	cfg.SMB.Enabled = true
	if s.Status(cfg) != Unset {
		t.Fatal("SMB needs a server and share")
	}
	cfg.SMB.Server, cfg.SMB.Share = "example.invalid", "photos"
	if s.Status(cfg) != Connecting {
		t.Fatal("valid settings should connect")
	}
	other := cfg
	other.SMB.Password = "different"
	if s.Same(cfg, other) {
		t.Fatal("credential change did not invalidate session")
	}
	for _, name := range []string{"a.jpg", "a.JPEG", "a.PNG"} {
		if !smbPhoto(name) {
			t.Error(name)
		}
	}
	if smbPhoto("clip.mp4") {
		t.Fatal("video must not enter the photo deck")
	}
	session := &smbSession{}
	if _, err := session.Fetch(context.Background(), "missing"); !errors.Is(err, ErrGone) {
		t.Fatalf("got %v", err)
	}
}
