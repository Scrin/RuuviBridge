package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barcar/RuuviBridge/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestRunLoadsConfigAndStartsProcessor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	content := []byte("logging:\n  type: json\n  level: error\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	oldLogger := log.Logger
	oldLevel := zerolog.GlobalLevel()
	defer func() {
		log.Logger = oldLogger
		zerolog.SetGlobalLevel(oldLevel)
	}()

	called := false
	run([]string{"-config", path, "-strict-config"}, func(conf config.Config) {
		called = true
		if conf.Logging.Level != "error" {
			t.Errorf("logging level = %q, want error", conf.Logging.Level)
		}
	})
	if !called {
		t.Fatal("processor was not started")
	}
}

func TestRunVersionDoesNotStartProcessor(t *testing.T) {
	called := false
	run([]string{"-version"}, func(config.Config) { called = true })
	if called {
		t.Fatal("processor started while printing version")
	}
}

func TestMainVersionFlag(t *testing.T) {
	oldArgs := os.Args
	os.Args = []string{"ruuvibridge", "-version"}
	defer func() { os.Args = oldArgs }()
	main()
}

func TestRunFatalPaths(t *testing.T) {
	for _, scenario := range []string{"invalid-flag", "missing-config"} {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=TestRunFatalChild")
			cmd.Env = append(os.Environ(), "RUUVIBRIDGE_FATAL_SCENARIO="+scenario)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "Failed to") {
				t.Fatalf("scenario %s did not exit with a fatal error: %v\n%s", scenario, err, output)
			}
		})
	}
}

func TestRunFatalChild(t *testing.T) {
	switch os.Getenv("RUUVIBRIDGE_FATAL_SCENARIO") {
	case "invalid-flag":
		run([]string{"-unknown"}, func(config.Config) {})
	case "missing-config":
		run([]string{"-config", filepath.Join(t.TempDir(), "missing.yml")}, func(config.Config) {})
	}
}
