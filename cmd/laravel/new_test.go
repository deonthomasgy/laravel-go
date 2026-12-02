package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCommandCreatesRunnableApplication(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "example-app")
	if err := newCommand([]string{destination, "--no-tidy"}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"go.mod", "main.go", ".env"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Errorf("expected %s: %v", name, err)
		}
	}

	contents, err := os.ReadFile(filepath.Join(destination, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "replace github.com/deonthomasgy/laravel-go =>") {
		t.Fatalf("expected a local framework replacement:\n%s", contents)
	}
}
