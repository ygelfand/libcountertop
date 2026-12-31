package payload

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
)

const marker = "__payload_namespace"

// An empty Type binds Source onto Target.
type Mount struct {
	Source string
	Target string
	Type   string `json:",omitempty"`
	Data   string `json:",omitempty"`
}

// Box is all a program sees of the device, and the end of root's powers for it.
type Box struct {
	// Root is an empty folder to build the box on.
	Root string
	// Show are paths it can read, each at its own place.
	Show []string
	// Keep are folders it can also write.
	Keep []string
	// Devices are device files it can use.
	Devices []string
	Groups  []int
}

type namespace struct {
	Mounts []Mount
	Box    *Box `json:",omitempty"`
}

func namespaceArgs(n namespace, path string, args []string) ([]string, error) {
	spec, err := json.Marshal(n)
	if err != nil {
		return nil, fmt.Errorf("payload: %w", err)
	}
	return append([]string{marker, string(spec), path}, args...), nil
}

func parseNamespace(args []string) (namespace, []string, error) {
	var n namespace
	if len(args) < 2 || args[1] == "" {
		return n, nil, errors.New("payload: malformed namespace arguments")
	}
	if err := json.Unmarshal([]byte(args[0]), &n); err != nil {
		return n, nil, fmt.Errorf("payload: malformed namespace: %w", err)
	}
	if b := n.Box; b != nil {
		for _, p := range append(append([]string{b.Root}, b.Show...), append(b.Keep, b.Devices...)...) {
			if !filepath.IsAbs(p) || filepath.Clean(p) != p || p == "/" {
				return n, nil, fmt.Errorf("payload: %q has no place in a box", p)
			}
		}
	}
	return n, args[1:], nil
}
