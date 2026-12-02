package builder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectVersionTargets(t *testing.T) {
	tmpDir := t.TempDir()

	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module demoapp\n\ngo 1.21\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfgDir := filepath.Join(tmpDir, "internal", "config")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}

	// 结构体字段中的 Version 不应被误识别
	mainSrc := `package main

type Info struct {
	Version string
}

func main() {}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(mainSrc), 0644); err != nil {
		t.Fatal(err)
	}

	cfgSrc := `package config

var (
	Version = "v-dev" // 编译时由 ldflags 注入
	Other   = 123
)
`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.go"), []byte(cfgSrc), 0644); err != nil {
		t.Fatal(err)
	}

	targets, err := DetectVersionTargets(tmpDir)
	if err != nil {
		t.Fatalf("DetectVersionTargets failed: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d: %+v", len(targets), targets)
	}
	if targets[0].Symbol() != "demoapp/internal/config.Version" {
		t.Fatalf("unexpected symbol: %s", targets[0].Symbol())
	}
}
