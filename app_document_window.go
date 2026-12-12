package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// maxDocumentWindow bounds the page written for one opened document.
	maxDocumentWindow = 16 << 20
	// documentWindowKeep is how long an opened copy stays; a browser may
	// still be showing it, so only old ones are removed.
	documentWindowKeep = 24 * time.Hour
	documentWindowName = "doc-*.html"
)

// OpenDocumentWindow shows a page the screen rendered in the default
// browser. Wails v2 has one window per app, so a document that needs its
// own window goes there, as a private copy that runs no scripts.
func (a *App) OpenDocumentWindow(page string) error {
	if strings.TrimSpace(page) == "" {
		return errors.New("열 문서 내용이 없습니다")
	}
	if len(page) > maxDocumentWindow {
		return errors.New("문서가 너무 커서 새 창으로 열 수 없습니다")
	}
	dir, err := a.documentWindowDir()
	if err != nil {
		return fmt.Errorf("문서를 열 폴더를 찾지 못했습니다: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("문서를 열 폴더를 만들지 못했습니다: %w", err)
	}
	removeOldDocumentWindows(dir, time.Now())
	f, err := os.CreateTemp(dir, documentWindowName)
	if err != nil {
		return fmt.Errorf("문서 사본을 만들지 못했습니다: %w", err)
	}
	_, werr := f.WriteString(page)
	if err := errors.Join(werr, f.Close()); err != nil {
		os.Remove(f.Name())
		return fmt.Errorf("문서 사본을 저장하지 못했습니다: %w", err)
	}
	if err := a.openFile(f.Name()); err != nil {
		return fmt.Errorf("브라우저를 열지 못했습니다: %w", err)
	}
	return nil
}

func (a *App) documentWindowDir() (string, error) {
	if a.documentWindows != "" {
		return a.documentWindows, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "AgentOffice", "document-windows"), nil
}

// removeOldDocumentWindows clears this feature's own old copies. Failing
// to remove one is harmless; it is tried again next time.
func removeOldDocumentWindows(dir string, now time.Time) {
	old, _ := filepath.Glob(filepath.Join(dir, documentWindowName))
	for _, p := range old {
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > documentWindowKeep {
			os.Remove(p)
		}
	}
}
