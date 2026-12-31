package payload

import (
	"reflect"
	"slices"
	"testing"
)

func TestNamespaceArgumentsRoundTrip(t *testing.T) {
	want := namespace{
		Mounts: []Mount{
			{Source: "/data/etc", Target: "/system/etc"},
			{
				Source: "tmpfs",
				Target: "/data/state/tmp",
				Type:   "tmpfs",
				Data:   "size=192m,mode=0700",
			},
		},
		Box: &Box{
			Root: "/data/box", Show: []string{"/system"}, Keep: []string{"/data/state"},
			Devices: []string{"/dev/null"}, Groups: []int{3003},
		},
	}
	command := []string{"/engine/chromium.sh", "--remote-debugging-port=9222", "--"}
	args, err := namespaceArgs(want, command[0], command[1:])
	if err != nil {
		t.Fatal(err)
	}
	if args[0] != marker {
		t.Fatalf("first argument %q, want the marker", args[0])
	}
	got, argv, err := parseNamespace(args[1:])
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v, want %+v", got, want)
	}
	if !slices.Equal(argv, command) {
		t.Errorf("command %v, want %v", argv, command)
	}
}

func TestNamespaceArgumentsRejectMalformedInput(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"{}"},
		{"{}", ""},
		{"not json", "/bin/true"},
		{`{"Box":{"Root":""}}`, "/bin/true"},
		{`{"Box":{"Root":"/"}}`, "/bin/true"},
		{`{"Box":{"Root":"/box","Show":["system"]}}`, "/bin/true"},
		{`{"Box":{"Root":"/box","Keep":["/data/../etc"]}}`, "/bin/true"},
		{`{"Box":{"Root":"/box","Devices":["/dev/"]}}`, "/bin/true"},
	} {
		if _, _, err := parseNamespace(args); err == nil {
			t.Errorf("parseNamespace(%q) accepted malformed input", args)
		}
	}
}
