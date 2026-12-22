package photos

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/hirochachacha/go-smb2"
	"github.com/ygelfand/libcountertop/pkg/media/smbshare"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

const (
	smbTimeout = 15 * time.Second
	smbRefresh = 5 * time.Minute
	smbMaxFile = 16 << 20
)

type smbSource struct{}

func SMB() Provider { return smbSource{} }

func (smbSource) Key() string { return "smb" }

func (smbSource) Name() string { return "SMB" }

func (smbSource) Status(cfg schema.Photos) Status {
	switch {
	case !cfg.SMB.Enabled:
		return Off
	case cfg.SMB.Server == "" || cfg.SMB.Share == "":
		return Unset
	default:
		return Connecting
	}
}

func (smbSource) Same(a, b schema.Photos) bool {
	return a.SMB == b.SMB
}

func (smbSource) Open(ctx context.Context, cfg schema.Photos) (Session, string, error) {
	s := &smbSession{
		cfg:   cfg.SMB,
		files: make(map[string]string),
	}

	if err := s.refresh(ctx); err != nil {
		return nil, "", err
	}

	return s, "SMB2/3", nil
}

type smbSession struct {
	cfg     schema.SMB
	files   map[string]string
	deck    []Found
	scanned time.Time
}

func (s *smbSession) withShare(
	ctx context.Context,
	fn func(*smb2.Share) error,
) error {
	ctx, cancel := context.WithTimeout(ctx, smbTimeout)
	defer cancel()

	return smbshare.With(ctx, s.cfg, func(share *smb2.Share, _ net.Conn) error {
		return fn(share)
	})
}

func smbPhotoID(name string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
}

func smbPhoto(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png":
		return true
	default:
		return false
	}
}

func (s *smbSession) refresh(ctx context.Context) error {
	files := make(map[string]string)
	var deck []Found

	err := s.withShare(ctx, func(share *smb2.Share) error {
		return smbshare.Walk(ctx, share, s.cfg, func(full string, e os.FileInfo) {
			if !smbPhoto(full) || e.Size() <= 0 || e.Size() > smbMaxFile {
				return
			}
			id := smbPhotoID(fmt.Sprintf("%s/%s/%s:%d:%d", s.cfg.Server, s.cfg.Share, full, e.Size(), e.ModTime().UnixNano()))
			files[id] = full
			deck = append(deck, Found{ID: id})
		})
	})

	if err != nil {
		return err
	}

	sort.Slice(deck, func(i, j int) bool {
		return files[deck[i].ID] < files[deck[j].ID]
	})

	s.files = files
	s.deck = deck
	s.scanned = time.Now()

	return nil
}

func (s *smbSession) Draw(
	ctx context.Context,
	now time.Time,
	low bool,
) ([]Found, []Found, error) {
	if now.Sub(s.scanned) >= smbRefresh {
		if err := s.refresh(ctx); err != nil {
			return nil, nil, err
		}
	}

	if !low {
		return nil, nil, nil
	}

	deck := append([]Found(nil), s.deck...)

	if s.cfg.Shuffle {
		rand.Shuffle(len(deck), func(i, j int) {
			deck[i], deck[j] = deck[j], deck[i]
		})
	}

	return nil, deck, nil
}

func (s *smbSession) Fetch(
	ctx context.Context,
	id string,
) ([]byte, error) {
	name, ok := s.files[id]
	if !ok {
		return nil, ErrGone
	}

	var data []byte

	err := s.withShare(ctx, func(share *smb2.Share) error {
		f, err := share.Open(
			strings.ReplaceAll(name, "/", "\\"),
		)
		if os.IsNotExist(err) {
			return ErrGone
		}
		if err != nil {
			return err
		}
		defer f.Close()

		data, err = io.ReadAll(
			io.LimitReader(f, smbMaxFile+1),
		)
		if err != nil {
			return err
		}

		if len(data) == 0 || len(data) > smbMaxFile {
			return ErrGone
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrGone
	}

	if cfg.Width <= 0 || cfg.Height <= 0 ||
		int64(cfg.Width)*int64(cfg.Height) > 25_000_000 {
		return nil, ErrGone
	}

	return data, nil
}
