// Package config loads application configuration from environment variables.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config contains the core application configuration.
type Config struct {
	Environment string
	Debug       bool
	Address     string
	Name        string
}

// Default returns the default application configuration.
func Default() Config {
	return Config{
		Environment: "production",
		Debug:       false,
		Address:     "127.0.0.1:8000",
		Name:        "Laravel Go",
	}
}

// Load reads .env from root without overriding variables already present in
// the process environment, then returns the effective configuration.
func Load(root string) (Config, error) {
	configuration := Default()
	values, err := readEnv(filepath.Join(root, ".env"))
	if err != nil {
		return configuration, err
	}

	environment := lookup(values, "APP_ENV")
	if environment != "" {
		configuration.Environment = environment
	}
	debug := lookup(values, "APP_DEBUG")
	if debug != "" {
		parsed, err := strconv.ParseBool(debug)
		if err != nil {
			return configuration, &ParseError{Key: "APP_DEBUG", Value: debug}
		}
		configuration.Debug = parsed
	}
	if address := lookup(values, "APP_ADDR"); address != "" {
		configuration.Address = address
	}
	if name := lookup(values, "APP_NAME"); name != "" {
		configuration.Name = name
	}

	return configuration, nil
}

// ParseError describes an invalid environment value.
type ParseError struct {
	Key   string
	Value string
}

func (e *ParseError) Error() string {
	return "invalid value for " + e.Key + ": " + e.Value
}

func readEnv(path string) (map[string]string, error) {
	values := make(map[string]string)
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return values, nil
		}
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func lookup(values map[string]string, key string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return values[key]
}
