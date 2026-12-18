//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
)

func validateUpdateTarget() error { return nil }

func applyAndRestart(ctx context.Context, setupExe string, cleanup func()) error {
	if _, err := os.Stat(setupExe); err != nil {
		return fmt.Errorf("安装程序不存在：%w", err)
	}
	cmd := exec.CommandContext(ctx, setupExe, "/S")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动安装程序失败：%w", err)
	}
	if cleanup != nil {
		cleanup()
	}
	os.Exit(0)
	return nil
}
