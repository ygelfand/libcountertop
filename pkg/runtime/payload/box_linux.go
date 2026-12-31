package payload

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"
)

func bind(source, target string, writable bool) error {
	if err := unix.Mount(source, target, "", unix.MS_BIND, ""); err != nil {
		return fmt.Errorf("payload: bind %s: %w", source, err)
	}
	if writable {
		return nil
	}
	flags := uintptr(unix.MS_BIND | unix.MS_REMOUNT | unix.MS_RDONLY)
	if err := unix.Mount("", target, "", flags, ""); err != nil {
		return fmt.Errorf("payload: read-only %s: %w", source, err)
	}
	return nil
}

// place puts one of the device's paths at the same place in the box.
func (b *Box) place(path string, writable bool) error {
	at := filepath.Join(b.Root, path)
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		to, err := os.Readlink(path)
		if err != nil {
			return fmt.Errorf("payload: %w", err)
		}
		return os.Symlink(to, at)
	case info.IsDir():
		if err := os.MkdirAll(at, 0o755); err != nil {
			return fmt.Errorf("payload: %w", err)
		}
	default:
		if _, err := os.Lstat(at); err == nil {
			break
		}
		if err := os.WriteFile(at, nil, 0o600); err != nil {
			return fmt.Errorf("payload: %w", err)
		}
	}
	return bind(path, at, writable)
}

func (b *Box) build() error {
	if err := unix.Mount(
		"tmpfs",
		b.Root,
		"tmpfs",
		unix.MS_NOSUID,
		"size=1m,mode=0755",
	); err != nil {
		return fmt.Errorf("payload: box on %s: %w", b.Root, err)
	}
	for _, p := range b.Show {
		if err := b.place(p, false); err != nil {
			return err
		}
	}
	for _, p := range append(b.Keep, b.Devices...) {
		if err := b.place(p, true); err != nil {
			return err
		}
	}
	return nil
}

// enter makes the box the whole file system.
func (b *Box) enter() error {
	if err := unix.Mount(
		"",
		b.Root,
		"",
		unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY,
		"",
	); err != nil {
		return fmt.Errorf("payload: read-only box: %w", err)
	}
	if err := unix.Chdir(b.Root); err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	if err := unix.Mount(".", "/", "", unix.MS_MOVE, ""); err != nil {
		return fmt.Errorf("payload: moving the box: %w", err)
	}
	if err := unix.Chroot("."); err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	return os.Chdir("/")
}

// drop gives up every power root has over an ordinary user, for good.
func (b *Box) drop() error {
	runtime.LockOSThread()
	if err := unix.Setgroups(b.Groups); err != nil {
		return fmt.Errorf("payload: groups: %w", err)
	}
	for c := uintptr(0); ; c++ {
		if on, err := unix.PrctlRetInt(unix.PR_CAPBSET_READ, c, 0, 0, 0); err != nil || on < 0 {
			break
		}
		if err := unix.Prctl(unix.PR_CAPBSET_DROP, c, 0, 0, 0); err != nil {
			return fmt.Errorf("payload: capability %d: %w", c, err)
		}
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("payload: no new privileges: %w", err)
	}
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var none [2]unix.CapUserData
	if err := unix.Capset(&header, &none[0]); err != nil {
		return fmt.Errorf("payload: capabilities: %w", err)
	}
	return nil
}
