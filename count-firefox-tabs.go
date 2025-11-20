package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/pierrec/lz4/v4"
)

type SessionStore struct {
	Windows []Window `json:"windows"`
}

type Window struct {
	Tabs []interface{} `json:"tabs"`
}

func isFirefoxRunning() bool {
	cmd := exec.Command("pgrep", "-x", "firefox")
	err := cmd.Run()
	return err == nil
}

func findFirefoxProfile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	profileDir := filepath.Join(home, "Library/Application Support/Firefox/Profiles")

	entries, err := os.ReadDir(profileDir)
	if err != nil {
		return "", fmt.Errorf("Firefox profile directory not found: %w", err)
	}

	// Look for default-release profile first, then default, then any profile
	var profiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			name := entry.Name()
			if filepath.Ext(name) == ".default-release" {
				return filepath.Join(profileDir, name), nil
			}
			profiles = append(profiles, name)
		}
	}

	// Check for .default profiles
	for _, name := range profiles {
		if filepath.Ext(name) == ".default" {
			return filepath.Join(profileDir, name), nil
		}
	}

	// Return first profile found
	if len(profiles) > 0 {
		return filepath.Join(profileDir, profiles[0]), nil
	}

	return "", fmt.Errorf("no Firefox profile found")
}

func decompressMozLz4(filePath string) ([]byte, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	// Check for mozLz4 magic header
	if len(data) < 12 || string(data[:8]) != "mozLz40\x00" {
		return nil, fmt.Errorf("invalid mozLz4 header")
	}

	// Read the uncompressed size (4 bytes, little-endian)
	uncompressedSize := binary.LittleEndian.Uint32(data[8:12])

	// Decompress the data after the header and size
	compressed := data[12:]
	decompressed := make([]byte, uncompressedSize)

	// LZ4 block decompression
	n, err := lz4.UncompressBlock(compressed, decompressed)
	if err != nil {
		return nil, fmt.Errorf("decompression failed: %w", err)
	}

	return decompressed[:n], nil
}

func countTabs() (int, error) {
	profile, err := findFirefoxProfile()
	if err != nil {
		return 0, err
	}

	// Try recovery file first, then sessionstore
	sessionFiles := []string{
		filepath.Join(profile, "sessionstore-backups/recovery.jsonlz4"),
		filepath.Join(profile, "sessionstore.jsonlz4"),
	}

	var lastErr error
	for _, sessionFile := range sessionFiles {
		if _, err := os.Stat(sessionFile); os.IsNotExist(err) {
			continue
		}

		data, err := decompressMozLz4(sessionFile)
		if err != nil {
			lastErr = err
			continue
		}

		var session SessionStore
		if err := json.Unmarshal(data, &session); err != nil {
			lastErr = err
			continue
		}

		totalTabs := 0
		for _, window := range session.Windows {
			totalTabs += len(window.Tabs)
		}

		return totalTabs, nil
	}

	if lastErr != nil {
		return 0, fmt.Errorf("could not read sessionstore: %w", lastErr)
	}
	return 0, fmt.Errorf("no sessionstore file found")
}

func main() {
	if !isFirefoxRunning() {
		fmt.Println("Firefox is not running")
		os.Exit(1)
	}

	tabCount, err := countTabs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Firefox tabs open: %d\n", tabCount)
}
