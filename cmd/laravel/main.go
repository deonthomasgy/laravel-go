// Command laravel creates and runs Laravel Go applications.
package main

import (
	"fmt"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) == 0 {
		printUsage()
		return nil
	}

	switch arguments[0] {
	case "new":
		return newCommand(arguments[1:])
	case "dev", "serve":
		return serveCommand(arguments[0], arguments[1:])
	case "route:list":
		return applicationCommand(arguments[1:], "route:list")
	case "version", "--version", "-v":
		fmt.Println("Laravel CLI", version)
		return nil
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q; run 'laravel help' for usage", arguments[0])
	}
}

func printUsage() {
	fmt.Print(`Laravel CLI

Usage:
  laravel new [name] [options]  Create a new application
  laravel dev [options]          Start the application development server
  laravel serve [options]        Start the application server
  laravel route:list             List registered routes
  laravel version                Show the CLI version

Options:
  --name <name>       Set the application name
  --no-tidy           Do not run go mod tidy after creating an application
`)
}
