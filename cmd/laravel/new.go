package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/deonthomasgy/laravel-go/internal/skeleton"
)

var invalidModuleCharacters = regexp.MustCompile(`[^a-zA-Z0-9._/-]+`)

func newCommand(arguments []string) error {
	name := ""
	noTidy := false
	var positional []string

	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		switch {
		case argument == "--name" || argument == "-n":
			index++
			if index >= len(arguments) {
				return fmt.Errorf("--name requires a value")
			}
			name = arguments[index]
		case strings.HasPrefix(argument, "--name="):
			name = strings.TrimPrefix(argument, "--name=")
		case argument == "--no-tidy":
			noTidy = true
		case strings.HasPrefix(argument, "-"):
			return fmt.Errorf("unknown option %q", argument)
		default:
			positional = append(positional, argument)
		}
	}

	destination := ""
	if len(positional) > 0 {
		destination = positional[0]
	}
	if destination == "" {
		if name == "" {
			return fmt.Errorf("provide an application name or destination")
		}
		destination = name
	}
	if len(positional) > 1 {
		return fmt.Errorf("too many arguments")
	}
	if name == "" {
		name = filepath.Base(filepath.Clean(destination))
	}

	module := moduleName(name)
	frameworkPath, err := frameworkLocation(destination)
	if err != nil {
		return err
	}

	if err := skeleton.Create(destination, skeleton.Options{Module: module, FrameworkPath: frameworkPath}); err != nil {
		return err
	}

	absoluteDestination, _ := filepath.Abs(destination)
	fmt.Printf("Application %q created in %s\n", name, absoluteDestination)

	if !noTidy {
		command := exec.Command("go", "mod", "tidy")
		command.Dir = absoluteDestination
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
		if err := command.Run(); err != nil {
			return fmt.Errorf("run go mod tidy: %w", err)
		}
	}

	fmt.Println("\nNext steps:")
	fmt.Printf("  cd %s\n", destination)
	fmt.Println("  laravel dev")
	return nil
}

func moduleName(name string) string {
	module := invalidModuleCharacters.ReplaceAllString(name, "-")
	module = strings.Trim(module, "-./")
	if module == "" {
		return "laravel-go-app"
	}
	return module
}

func frameworkLocation(destination string) (string, error) {
	if explicit := os.Getenv("LARAVEL_GO_PATH"); explicit != "" {
		return filepath.Abs(explicit)
	}

	directory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		goMod := filepath.Join(directory, "go.mod")
		if contents, err := os.ReadFile(goMod); err == nil {
			if strings.Contains(string(contents), "module github.com/deonthomasgy/laravel-go") {
				absoluteDestination, _ := filepath.Abs(destination)
				relative, err := filepath.Rel(absoluteDestination, directory)
				if err != nil {
					return "", err
				}
				return filepath.ToSlash(relative), nil
			}
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			return "", nil
		}
		directory = parent
	}
}
