package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func documentWindowApp(t *testing.T) (*App, *[]string) {
	t.Helper()
	var opened []string
	return &App{documentWindows: t.TempDir(), openFile: func(p string) error {
		opened = append(opened, p)
		return nil
	}}, &opened
}

func TestOpenDocumentWindowWritesAPrivateCopyAndOpensIt(t *testing.T) {
	a, opened := documentWindowApp(t)
	if err := a.OpenDocumentWindow("<!doctype html><title>문서</title>"); err != nil {
		t.Fatal(err)
	}
	if len(*opened) != 1 || filepath.Ext((*opened)[0]) != ".html" {
		t.Fatalf("opened = %v", *opened)
	}
	data, err := os.ReadFile((*opened)[0])
	if err != nil || !strings.Contains(string(data), "문서") {
		t.Fatalf("copy = %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat((*opened)[0]); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", info.Mode())
		}
	}
}

func TestOpenDocumentWindowRefusesEmptyAndOversizedPages(t *testing.T) {
	a, opened := documentWindowApp(t)
	for _, page := range []string{"  ", strings.Repeat("a", maxDocumentWindow+1)} {
		if err := a.OpenDocumentWindow(page); err == nil {
			t.Errorf("page of %d bytes was accepted", len(page))
		}
	}
	if len(*opened) != 0 {
		t.Fatalf("opened = %v", *opened)
	}
}

func TestOpenDocumentWindowReportsAFailedOpen(t *testing.T) {
	a, _ := documentWindowApp(t)
	a.openFile = func(string) error { return errors.New("no browser") }
	if err := a.OpenDocumentWindow("<p>문서</p>"); err == nil || !strings.Contains(err.Error(), "브라우저") {
		t.Fatalf("err = %v", err)
	}
}

func TestOnlyOldCopiesOfOpenedDocumentsAreRemoved(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := now.Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := write("doc-old.html", 2*documentWindowKeep)
	recent := write("doc-new.html", time.Minute)
	other := write("notes.html", 2*documentWindowKeep)
	removeOldDocumentWindows(dir, now)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old copy remains: %v", err)
	}
	for _, keep := range []string{recent, other} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("%s must stay: %v", keep, err)
		}
	}
}
