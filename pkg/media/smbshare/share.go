// Package smbshare opens a read-only SMB file source for media providers.
package smbshare

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/hirochachacha/go-smb2"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

const (
	ioTimeout  = 10 * time.Second
	maxDepth   = 16
	maxEntries = 20000
)

// With opens a session for the duration of fn. Cancellation interrupts network I/O.
// Callers doing long-running reads should set their own per-operation deadlines.
func With(ctx context.Context, cfg schema.SMB, fn func(*smb2.Share, net.Conn) error) error {
	if !cfg.Enabled || cfg.Server == "" || cfg.Share == "" {
		return fmt.Errorf("smb: share not configured")
	}
	port := cfg.Port
	if port == "" {
		port = "445"
	}
	dialer := net.Dialer{Timeout: ioTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(cfg.Server, port))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	d := smb2.Dialer{Initiator: &smb2.NTLMInitiator{
		User: cfg.Username, Password: cfg.Password, Domain: cfg.Domain,
	}}
	session, err := d.DialContext(ctx, conn)
	if err != nil {
		return err
	}
	defer session.WithContext(ctx).Logoff()
	share, err := session.WithContext(ctx).Mount(cfg.Share)
	if err != nil {
		return err
	}
	defer share.WithContext(ctx).Umount()
	_ = conn.SetDeadline(time.Time{})
	defer func() { _ = conn.SetDeadline(time.Now().Add(ioTimeout)) }()
	return fn(share.WithContext(ctx), conn)
}

type Directory interface {
	ReadDir(string) ([]os.FileInfo, error)
}

// Walk lists regular, non-hidden files beneath the configured share directory.
func Walk(ctx context.Context, share Directory, cfg schema.SMB, visit func(string, fs.FileInfo)) error {
	root := strings.Trim(strings.ReplaceAll(cfg.Directory, "\\", "/"), "/")
	if root != "" && !fs.ValidPath(root) {
		return fmt.Errorf("smb: invalid directory")
	}
	seen := 0
	var walk func(string, int) error
	walk = func(dir string, depth int) error {
		if depth > maxDepth {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := share.ReadDir(Path(dir))
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			seen++
			if seen > maxEntries {
				return fmt.Errorf("smb: directory entry limit exceeded")
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\") {
				continue
			}
			full := path.Join(dir, name)
			if e.IsDir() {
				if cfg.Recursive {
					if err := walk(full, depth+1); err != nil {
						return err
					}
				}
			} else if e.Mode().IsRegular() {
				visit(full, e)
			}
		}
		return nil
	}
	return walk(root, 0)
}

func Path(name string) string { return strings.ReplaceAll(name, "/", "\\") }
