package logging

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/barcar/RuuviBridge/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestSetup(t *testing.T) {
	oldLogger := log.Logger
	oldLevel := zerolog.GlobalLevel()
	oldLevelField := zerolog.LevelFieldName
	oldTimestampField := zerolog.TimestampFieldName
	oldTimeFormat := zerolog.TimeFieldFormat
	stdout := os.Stdout
	defer func() {
		log.Logger = oldLogger
		zerolog.SetGlobalLevel(oldLevel)
		zerolog.LevelFieldName = oldLevelField
		zerolog.TimestampFieldName = oldTimestampField
		zerolog.TimeFieldFormat = oldTimeFormat
		os.Stdout = stdout
	}()

	levels := []struct {
		name string
		want zerolog.Level
	}{
		{"trace", zerolog.TraceLevel},
		{"debug", zerolog.DebugLevel},
		{"info", zerolog.InfoLevel},
		{"warn", zerolog.WarnLevel},
		{"error", zerolog.ErrorLevel},
		{"fatal", zerolog.FatalLevel},
		{"panic", zerolog.PanicLevel},
		{"", zerolog.InfoLevel},
	}
	for _, level := range levels {
		t.Run("level "+level.name, func(t *testing.T) {
			Setup(config.Logging{Type: "json", Level: level.name})
			if zerolog.GlobalLevel() != level.want {
				t.Errorf("global level = %v, want %v", zerolog.GlobalLevel(), level.want)
			}
		})
	}

	for _, kind := range []string{"structured", "simple", ""} {
		t.Run("type "+kind, func(t *testing.T) {
			timestamps := false
			Setup(config.Logging{Type: kind, Level: "info", Timestamps: &timestamps, WithCaller: true})
		})
	}
	Setup(config.Logging{Type: "json", Level: "info", WithCaller: true})
}

func TestSetupRejectsInvalidConfiguration(t *testing.T) {
	for _, invalid := range []string{"level", "type"} {
		t.Run(invalid, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=TestSetupFatalChild")
			cmd.Env = append(os.Environ(), "RUUVIBRIDGE_INVALID_LOGGING="+invalid)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "Invalid logging") {
				t.Fatalf("invalid %s did not terminate with a logging error: %v\n%s", invalid, err, output)
			}
		})
	}
}

func TestSetupFatalChild(t *testing.T) {
	switch os.Getenv("RUUVIBRIDGE_INVALID_LOGGING") {
	case "level":
		Setup(config.Logging{Type: "json", Level: "unknown"})
	case "type":
		Setup(config.Logging{Type: "unknown", Level: "info"})
	default:
		return
	}
}
