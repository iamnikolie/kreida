package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestViewPrivateFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "input")
	if e := os.WriteFile(src, []byte(`[{"a":1}]`), 0600); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(dir, "output")
	var out bytes.Buffer
	a := &App{Out: &out, Err: &out, In: strings.NewReader("")}
	if err := saveView(a, src, []string{src}, nil); err == nil {
		t.Fatal("input overwritten")
	}
	if err := saveView(a, dest, []string{src}, []byte("body")); err != nil {
		t.Fatal(err)
	}
	info, e := os.Stat(dest)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, e)
	}
	if err := os.Symlink(src, dest+"-link"); err != nil {
		t.Fatal(err)
	}
	if err := saveView(a, dest+"-link", nil, nil); err == nil {
		t.Fatal("followed symlink")
	}
}
func TestWaitForViewDeadline(t *testing.T) {
	var buf bytes.Buffer
	err := waitForView(context.Background(), &App{Err: &buf, Out: &buf}, nil, nil, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = waitForView(ctx, &App{Err: &buf, Out: &buf}, nil, nil, time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
