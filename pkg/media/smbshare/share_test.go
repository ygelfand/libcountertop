package smbshare

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type fakeEntry struct {
	name string
	mode fs.FileMode
}

func (e fakeEntry) Name() string       { return e.name }
func (e fakeEntry) Size() int64        { return 100 }
func (e fakeEntry) Mode() fs.FileMode  { return e.mode }
func (e fakeEntry) ModTime() time.Time { return time.Time{} }
func (e fakeEntry) IsDir() bool        { return e.mode.IsDir() }
func (e fakeEntry) Sys() any           { return nil }

type fakeDir map[string][]os.FileInfo

func (d fakeDir) ReadDir(dir string) ([]os.FileInfo, error) {
	if entries, ok := d[dir]; ok {
		return entries, nil
	}
	return nil, os.ErrNotExist
}

func TestWalk(t *testing.T) {
	d := fakeDir{
		"photos": {fakeEntry{"one.jpg", 0}, fakeEntry{".hidden", 0},
			fakeEntry{"sub", fs.ModeDir}, fakeEntry{"link", fs.ModeSymlink}},
		"photos\\sub": {fakeEntry{"two.PNG", 0}},
	}
	for _, recurse := range []bool{false, true} {
		var got []string
		err := Walk(context.Background(), d, schema.SMB{Directory: "photos", Recursive: recurse},
			func(name string, _ fs.FileInfo) { got = append(got, name) })
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 && !recurse || len(got) != 2 && recurse ||
			got[0] != "photos/one.jpg" || recurse && got[1] != "photos/sub/two.PNG" {
			t.Fatalf("recursive=%v: %v", recurse, got)
		}
	}
}
func TestWalkRejectsTraversalAndCancellation(t *testing.T) {
	d := fakeDir{}
	if Walk(context.Background(), d, schema.SMB{Directory: "../other"}, func(string, fs.FileInfo) {}) == nil {
		t.Fatal("accepted traversal")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Walk(ctx, d, schema.SMB{}, func(string, fs.FileInfo) {}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
func TestWalkEntryLimit(t *testing.T) {
	entries := make([]os.FileInfo, maxEntries+1)
	for i := range entries {
		entries[i] = fakeEntry{"photo.jpg", 0}
	}
	if Walk(context.Background(), fakeDir{"": entries}, schema.SMB{}, func(string, fs.FileInfo) {}) == nil {
		t.Fatal("accepted too many entries")
	}
}
