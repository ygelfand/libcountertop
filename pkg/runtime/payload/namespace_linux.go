package payload

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func Enter() {
	if len(os.Args) < 2 || os.Args[1] != marker {
		return
	}
	if err := isolate(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(127)
	}
}

func isolate(args []string) error {
	n, argv, err := parseNamespace(args)
	if err != nil {
		return err
	}
	if err := syscall.Mount("none", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("payload: private mounts: %w", err)
	}
	root := "/"
	if n.Box != nil {
		if err := n.Box.build(); err != nil {
			return err
		}
		root = n.Box.Root
	}
	for _, m := range n.Mounts {
		target := filepath.Join(root, m.Target)
		if m.Type == "" {
			if err := bind(m.Source, target, n.Box == nil); err != nil {
				return err
			}
			continue
		}
		flags := uintptr(syscall.MS_NOSUID | syscall.MS_NODEV)
		if err := syscall.Mount(m.Source, target, m.Type, flags, m.Data); err != nil {
			return fmt.Errorf("payload: %s on %s: %w", m.Type, m.Target, err)
		}
	}
	if n.Box != nil {
		if err := n.Box.enter(); err != nil {
			return err
		}
		if err := n.Box.drop(); err != nil {
			return err
		}
	}
	return syscall.Exec(argv[0], argv, os.Environ())
}

func isolated(c Command) (string, []string, *syscall.SysProcAttr, error) {
	args, err := namespaceArgs(namespace{Mounts: c.Mounts, Box: c.Box}, c.Path, c.Args)
	if err != nil {
		return "", nil, nil, err
	}
	a := attrs()
	a.Unshareflags = syscall.CLONE_NEWNS
	return "/proc/self/exe", args, a, nil
}
