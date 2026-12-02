package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func serveCommand(command string, arguments []string) error {
	root, err := applicationRoot()
	if err != nil {
		return err
	}

	applicationArguments := []string{"run", ".", "serve"}
	if command == "serve" {
		applicationArguments = append(applicationArguments, arguments...)
	}

	process := exec.Command("go", applicationArguments...)
	process.Dir = root
	process.Env = os.Environ()
	process.Stdin = os.Stdin
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr
	if err := process.Run(); err != nil {
		return fmt.Errorf("run application: %w", err)
	}
	return nil
}

func applicationCommand(arguments []string, command string) error {
	root, err := applicationRoot()
	if err != nil {
		return err
	}

	processArguments := append([]string{"run", ".", command}, arguments...)
	process := exec.Command("go", processArguments...)
	process.Dir = root
	process.Env = os.Environ()
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr
	return process.Run()
}

func applicationRoot() (string, error) {
	directory, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		goMod := filepath.Join(directory, "go.mod")
		if _, err := os.Stat(goMod); err == nil {
			return directory, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("could not find an application; run this command inside a Laravel Go application")
		}
		directory = parent
	}
}

func parseServeAddress(arguments []string) string {
	for index, argument := range arguments {
		if argument == "--host" && index+1 < len(arguments) {
			return arguments[index+1]
		}
		if strings.HasPrefix(argument, "--host=") {
			return strings.TrimPrefix(argument, "--host=")
		}
	}
	return ""
}
