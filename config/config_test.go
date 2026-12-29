package config

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
)

// isolateConfigDir redirects the per-user configuration directory to a
// temporary directory for the duration of the test, so the tests never
// touch the developer's real state file.
func isolateConfigDir(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	// Cover every platform-specific lookup in os.UserConfigDir.
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	t.Setenv("HOME", dir)            // macOS
	t.Setenv("AppData", dir)         // Windows
}

// silenceLoadErrors keeps the error logging in LoadConfig out of the
// test log; a missing or corrupt state file is expected here.
func silenceLoadErrors(t *testing.T) {
	t.Helper()

	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
}

func TestGetSettingsFile(t *testing.T) {
	isolateConfigDir(t)

	file, err := GetSettingsFile()
	if err != nil {
		t.Fatalf("GetSettingsFile() = %v", err)
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir() = %v", err)
	}
	if want := filepath.Join(configDir, "mz", configFileName); file != want {
		t.Fatalf("GetSettingsFile() = %q, want %q", file, want)
	}

	// The parent directory is created as a side effect.
	if _, err := os.Stat(filepath.Dir(file)); err != nil {
		t.Fatalf("config directory not created: %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	isolateConfigDir(t)

	want := &Configuration{Last: last{Name: "Neue Mensa"}}
	if err := want.Save(); err != nil {
		t.Fatalf("Save() = %v", err)
	}

	if got := LoadConfig(); got.Last.Name != want.Last.Name {
		t.Fatalf("LoadConfig().Last.Name = %q, want %q", got.Last.Name, want.Last.Name)
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	isolateConfigDir(t)
	silenceLoadErrors(t)

	if got := LoadConfig(); got.Last.Name != "" {
		t.Fatalf("LoadConfig().Last.Name = %q, want empty", got.Last.Name)
	}
}

func TestLoadConfigCorruptFile(t *testing.T) {
	isolateConfigDir(t)
	silenceLoadErrors(t)

	file, err := GetSettingsFile()
	if err != nil {
		t.Fatalf("GetSettingsFile() = %v", err)
	}
	if err := os.WriteFile(file, []byte("{not json"), 0644); err != nil {
		t.Fatalf("os.WriteFile() = %v", err)
	}

	// A corrupt state file must yield an empty configuration instead
	// of failing the start-up.
	if got := LoadConfig(); got.Last.Name != "" {
		t.Fatalf("LoadConfig().Last.Name = %q, want empty", got.Last.Name)
	}
}
