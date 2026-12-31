package engine

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ygelfand/libcountertop/pkg/runtime/payload"
)

const (
	groupGraphics = 1003
	groupInternet = 3003
)

var (
	shown = []string{
		"/system", "/vendor", "/oem", "/etc", "/bin", "/sys", "/proc", "/dev/__properties__",
	}
	devices = []string{
		"/dev/null", "/dev/zero", "/dev/full", "/dev/random", "/dev/urandom",
		"/dev/ashmem", "/dev/ion",
		"/dev/mali0", "/dev/kgsl-3d0", "/dev/dri/renderD128", "/dev/pvr_sync",
		"/dev/sw_sync", "/proc/ged",
	}
)

func present(paths []string) []string {
	var out []string
	for _, p := range paths {
		if _, err := os.Lstat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// box shows the engine its own files, the graphics drivers and nothing else of the device.
func box(o Options) (*payload.Box, error) {
	root := filepath.Join(o.State, "box")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	return &payload.Box{
		Root:    root,
		Show:    append(present(shown), o.Root),
		Keep:    []string{o.State},
		Devices: present(devices),
		Groups:  []int{groupGraphics, groupInternet},
	}, nil
}
