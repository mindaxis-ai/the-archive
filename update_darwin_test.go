//go:build darwin

package main

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinUpdateHelpers(t *testing.T) {
	got, err := appBundlePathFromExe("/Applications/The Archive.app/Contents/MacOS/TheArchive")
	if err != nil || got != "/Applications/The Archive.app" {
		t.Fatalf("unexpected app path: %q err=%v", got, err)
	}
	if _, err := appBundlePathFromExe("/tmp/the-archive/TheArchive"); err == nil {
		t.Fatalf("expected non-.app error")
	}
	if _, err := appBundlePathFromExe("/private/var/folders/x/AppTranslocation/123/d/The Archive.app/Contents/MacOS/TheArchive"); !errors.Is(err, errAppTranslocated) {
		t.Fatalf("expected errAppTranslocated, got %v", err)
	}

	script := swapScript(1234, "/tmp/new/The Archive.app", "/Applications/The Archive.app")
	if !strings.Contains(script, "APP_PATH='/Applications/The Archive.app'") || !strings.Contains(script, "OLD_PID=1234") {
		t.Fatalf("unexpected swap script:\n%s", script)
	}

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "bundle.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("The Archive.app/Contents/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("<plist/>"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	extractDir := filepath.Join(tmp, "out")
	if err := unzipToDir(context.Background(), zipPath, extractDir); err != nil {
		t.Fatalf("unzipToDir failed: %v", err)
	}
	found, err := findExtractedApp(extractDir)
	if err != nil || filepath.Base(found) != "The Archive.app" {
		t.Fatalf("findExtractedApp failed: %q err=%v", found, err)
	}
}
