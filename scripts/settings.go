package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// loadSettings reads the demo's .env, the file Compose reads, into the
// environment. What is already set wins, as it does for Compose.
func loadSettings() {
	for _, path := range envFiles() {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		for lines := bufio.NewScanner(file); lines.Scan(); {
			name, value, ok := strings.Cut(strings.TrimSpace(lines.Text()), "=")
			if !ok || strings.HasPrefix(name, "#") || os.Getenv(name) != "" {
				continue
			}
			os.Setenv(name, strings.Trim(strings.TrimSpace(value), `"'`))
		}
		file.Close()
	}
}

func envFiles() []string {
	if files := os.Getenv("COMPOSE_ENV_FILES"); files != "" {
		return strings.Split(files, ",")
	}
	if root := repository(); root != "" {
		return []string{filepath.Join(root, ".env")}
	}
	return nil
}

// repository is the folder with docker-compose.yaml: here or one up. Empty in
// the traffic container, which has only the settings Compose gives it.
func repository() string {
	for _, dir := range []string{".", ".."} {
		if _, err := os.Stat(filepath.Join(dir, "docker-compose.yaml")); err == nil {
			if full, err := filepath.Abs(dir); err == nil {
				return full
			}
		}
	}
	return ""
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
