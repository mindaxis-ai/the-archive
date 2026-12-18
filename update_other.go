//go:build !darwin && !windows

package main

import (
	"context"
	"fmt"
	"runtime"
)

func validateUpdateTarget() error {
	return fmt.Errorf("当前平台（%s）不支持自动更新，请手动下载", runtime.GOOS)
}

func applyAndRestart(_ context.Context, _ string, _ func()) error {
	return fmt.Errorf("当前平台（%s）不支持自动更新，请手动下载", runtime.GOOS)
}
