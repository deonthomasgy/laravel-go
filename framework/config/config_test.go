package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/deonthomasgy/laravel-go/framework/config"
)

func TestLoadReadsEnvironmentFile(t *testing.T) {
	directory := t.TempDir()
	contents := "APP_NAME=Example\nAPP_ENV=local\nAPP_DEBUG=true\nAPP_ADDR=0.0.0.0:9000\n"
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	configuration, err := config.Load(directory)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.Name != "Example" || configuration.Environment != "local" || !configuration.Debug || configuration.Address != "0.0.0.0:9000" {
		t.Fatalf("unexpected configuration: %#v", configuration)
	}
}

func TestProcessEnvironmentTakesPrecedence(t *testing.T) {
	t.Setenv("APP_NAME", "Process")
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte("APP_NAME=File\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	configuration, err := config.Load(directory)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.Name != "Process" {
		t.Fatalf("expected Process, got %q", configuration.Name)
	}
}
