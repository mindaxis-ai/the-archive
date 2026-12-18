//go:build darwin

package main

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func appBundlePathFromExe(exe string) (string, error) {
	i := strings.Index(exe, ".app/")
	if i < 0 {
		return "", fmt.Errorf("当前未从 .app 应用包运行，不支持原位自动更新，请使用手动下载")
	}
	appPath := exe[:i+len(".app")]
	if strings.Contains(filepath.ToSlash(appPath), "/AppTranslocation/") {
		return "", errAppTranslocated
	}
	return appPath, nil
}

func validateUpdateTarget() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法获取应用路径：%w", err)
	}
	_, err = appBundlePathFromExe(exe)
	return err
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func swapScript(pid int, newApp, appPath string) string {
	return fmt.Sprintf(`#!/bin/bash
set -e
APP_PATH=%s
NEW_APP=%s
OLD_PID=%d

for _ in $(seq 1 300); do
  if ! kill -0 "$OLD_PID" 2>/dev/null; then
    break
  fi
  sleep 0.2
done
sleep 0.3

rm -rf "$APP_PATH.old"
mv "$APP_PATH" "$APP_PATH.old"

if ! mv "$NEW_APP" "$APP_PATH"; then
  mv "$APP_PATH.old" "$APP_PATH"
  exit 1
fi

rm -rf "$APP_PATH.old"
open "$APP_PATH"
`, shellSingleQuote(appPath), shellSingleQuote(newApp), pid)
}

func findExtractedApp(root string) (string, error) {
	var found []string
	for _, name := range []string{"The Archive.app", "TheArchive.app", "藏经阁.app"} {
		candidate := filepath.Join(root, name)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			found = append(found, candidate)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("更新包内应包含且仅包含一个受支持的 .app 应用，实际找到 %d 个", len(found))
	}
	return found[0], nil
}

func unzipToDir(ctx context.Context, zipPath, dst string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	cleanDst, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cleanDst, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		target, err := filepath.Abs(filepath.Join(cleanDst, f.Name))
		if err != nil {
			return err
		}
		if !strings.HasPrefix(target, cleanDst+string(os.PathSeparator)) && target != cleanDst {
			return fmt.Errorf("更新包包含非法路径：%s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		zr, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			zr.Close()
			return err
		}
		_, copyErr := io.Copy(out, zr)
		zr.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func applyAndRestart(ctx context.Context, zipPath string, cleanup func()) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法获取应用路径：%w", err)
	}
	appPath, err := appBundlePathFromExe(exe)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "the-archive-extract-*")
	if err != nil {
		return fmt.Errorf("创建解压目录失败：%w", err)
	}
	if err := unzipToDir(ctx, zipPath, tmpDir); err != nil {
		os.RemoveAll(tmpDir)
		return fmt.Errorf("解压更新包失败：%w", err)
	}
	newApp, err := findExtractedApp(tmpDir)
	if err != nil {
		os.RemoveAll(tmpDir)
		return err
	}

	scriptPath := filepath.Join(tmpDir, "swap.sh")
	script := swapScript(os.Getpid(), newApp, appPath)
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		os.RemoveAll(tmpDir)
		return fmt.Errorf("生成更新脚本失败：%w", err)
	}

	cmd := exec.Command("/bin/bash", scriptPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		os.RemoveAll(tmpDir)
		return fmt.Errorf("启动更新脚本失败：%w", err)
	}

	if cleanup != nil {
		cleanup()
	}
	os.Exit(0)
	return nil
}
