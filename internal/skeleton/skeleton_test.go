package skeleton_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deonthomasgy/laravel-go/internal/skeleton"
)

func TestCreateWritesApplication(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "example-app")
	err := skeleton.Create(destination, skeleton.Options{
		Module:        "example-app",
		FrameworkPath: "../framework",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"go.mod", "main.go", ".env", ".env.example", ".gitignore", "README.md"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Errorf("expected %s: %v", name, err)
		}
	}

	contents, err := os.ReadFile(filepath.Join(destination, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "module example-app") {
		t.Fatalf("unexpected go.mod:\n%s", contents)
	}
}
