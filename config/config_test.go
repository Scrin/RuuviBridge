package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadConfig(t *testing.T) {
	t.Run("reads configuration", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yml")
		content := `
gateway_polling:
  enabled: false
  interval: 5s
processing:
  filter_mode: allowlist
  filter_list: ["aabb"]
tag_names:
  AABB: bedroom
logging:
  level: debug
`
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		conf, err := ReadConfig(path, true)
		if err != nil {
			t.Fatal(err)
		}
		if conf.GatewayPolling == nil || conf.GatewayPolling.Enabled == nil || *conf.GatewayPolling.Enabled {
			t.Fatalf("unexpected gateway polling config: %#v", conf.GatewayPolling)
		}
		if conf.GatewayPolling.Interval != 5*time.Second {
			t.Errorf("interval = %v, want 5s", conf.GatewayPolling.Interval)
		}
		if conf.Processing == nil || conf.Processing.FilterMode != "allowlist" || len(conf.Processing.FilterList) != 1 {
			t.Errorf("unexpected processing config: %#v", conf.Processing)
		}
		if conf.TagNames["AABB"] != "bedroom" || conf.Logging.Level != "debug" {
			t.Errorf("unexpected names/logging: %#v, %#v", conf.TagNames, conf.Logging)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.yml")
		_, err := ReadConfig(path, false)
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("ReadConfig error = %v, want path-specific error", err)
		}
	})

	t.Run("directory cannot be opened", func(t *testing.T) {
		_, err := ReadConfig(t.TempDir(), false)
		if err == nil {
			t.Fatal("ReadConfig unexpectedly opened a directory")
		}
	})

	t.Run("stat error other than missing file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "loop")
		if err := os.Symlink(path, path); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(path, false); err == nil {
			t.Fatal("ReadConfig unexpectedly opened a symlink loop")
		}
	})

	t.Run("malformed yaml", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "invalid.yml")
		if err := os.WriteFile(path, []byte("logging: ["), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(path, false); err == nil {
			t.Fatal("ReadConfig unexpectedly accepted malformed YAML")
		}
	})

	t.Run("strict rejects unknown fields", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "unknown.yml")
		if err := os.WriteFile(path, []byte("unknown: true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(path, true); err == nil {
			t.Fatal("ReadConfig unexpectedly accepted an unknown field")
		}
	})

	t.Run("permissive ignores unknown fields", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "unknown.yml")
		if err := os.WriteFile(path, []byte("unknown: true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(path, false); err != nil {
			t.Fatalf("ReadConfig rejected unknown field in permissive mode: %v", err)
		}
	})
}
