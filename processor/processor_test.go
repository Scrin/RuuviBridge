package processor

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
)

func TestRunStartsEnabledSourcesAndSinks(t *testing.T) {
	input := []parser.Measurement{processorMeasurement("AA:BB", 3)}
	outputs := make([]chan parser.Measurement, 5)
	for i := range outputs {
		outputs[i] = make(chan parser.Measurement, 4)
	}
	var sourceCalls, sinkCalls int
	startSource := func(measurements chan<- parser.Measurement) chan<- bool {
		sourceCalls++
		if sourceCalls == 1 {
			measurements <- input[0]
		}
		if sourceCalls == 3 {
			close(measurements)
		}
		return make(chan bool, 1)
	}
	makeSink := func() chan<- parser.Measurement {
		output := outputs[sinkCalls]
		sinkCalls++
		return output
	}
	integrations := integrations{
		startGatewayPolling: func(_ config.GatewayPolling, measurements chan<- parser.Measurement) chan<- bool {
			return startSource(measurements)
		},
		startMQTTListener: func(_ config.MQTTListener, measurements chan<- parser.Measurement) chan<- bool {
			return startSource(measurements)
		},
		startHTTPListener: func(_ config.HTTPListener, measurements chan<- parser.Measurement) chan<- bool {
			return startSource(measurements)
		},
		debug:     makeSink,
		influxDB:  func(config.InfluxDBPublisher) chan<- parser.Measurement { return makeSink() },
		influxDB3: func(config.InfluxDB3Publisher) chan<- parser.Measurement { return makeSink() },
		prometheus: func(config.Prometheus) chan<- parser.Measurement {
			return makeSink()
		},
		mqtt: func(config.MQTTPublisher) chan<- parser.Measurement { return makeSink() },
	}

	extended := false
	conf := config.Config{
		GatewayPolling:     &config.GatewayPolling{},
		MQTTListener:       &config.MQTTListener{},
		HTTPListener:       &config.HTTPListener{},
		Processing:         &config.Processing{ExtendedValues: &extended, FilterMode: "none", IncludeUnofficial: true, DisableFormats: []string{"6"}},
		InfluxDBPublisher:  &config.InfluxDBPublisher{},
		InfluxDB3Publisher: &config.InfluxDB3Publisher{},
		Prometheus:         &config.Prometheus{},
		MQTTPublisher:      &config.MQTTPublisher{},
		Debug:              true,
	}
	run(conf, integrations)

	if sourceCalls != 3 || sinkCalls != 5 {
		t.Fatalf("started %d sources and %d sinks", sourceCalls, sinkCalls)
	}
	for i, output := range outputs {
		select {
		case got := <-output:
			if got.Mac != input[0].Mac || got.SoundInstant == nil {
				t.Errorf("sink %d got unexpected measurement %#v", i, got)
			}
			if got.AccelerationTotal != nil {
				t.Errorf("sink %d unexpectedly calculated extended values", i)
			}
		default:
			t.Errorf("sink %d did not receive measurement", i)
		}
	}
}

func TestRunFilterModes(t *testing.T) {
	tests := []struct {
		name         string
		processing   *config.Processing
		tagNames     map[string]string
		measurements []parser.Measurement
		wantCount    int
		wantName     string
	}{
		{
			name:         "allowlist drops nonmembers",
			processing:   &config.Processing{FilterMode: "allowlist", FilterList: []string{"aa:bb"}},
			measurements: []parser.Measurement{processorMeasurement("AA:BB", 3), processorMeasurement("CC:DD", 3)},
			wantCount:    1,
		},
		{
			name:         "denylist drops members",
			processing:   &config.Processing{FilterMode: "denylist", FilterList: []string{"aa:bb"}},
			measurements: []parser.Measurement{processorMeasurement("AA:BB", 3), processorMeasurement("CC:DD", 3)},
			wantCount:    1,
		},
		{
			name:         "named mode keeps and labels known tags",
			processing:   &config.Processing{FilterMode: "named"},
			tagNames:     map[string]string{"AABB": "living room"},
			measurements: []parser.Measurement{processorMeasurement("AA:BB", 3), processorMeasurement("CC:DD", 3)},
			wantCount:    1,
			wantName:     "living room",
		},
		{
			name:         "none mode passes unknown tags",
			processing:   &config.Processing{FilterMode: "none"},
			measurements: []parser.Measurement{processorMeasurement("CC:DD", 3)},
			wantCount:    1,
		},
		{
			name:         "disabled format drops measurement",
			processing:   &config.Processing{FilterMode: "none", DisableFormats: []string{"6"}},
			measurements: []parser.Measurement{processorMeasurement("AA:BB", 6)},
			wantCount:    0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := make(chan parser.Measurement, len(tt.measurements)+1)
			source := func(measurements chan<- parser.Measurement) chan<- bool {
				for _, m := range tt.measurements {
					measurements <- m
				}
				close(measurements)
				return make(chan bool, 1)
			}
			run(config.Config{
				HTTPListener: &config.HTTPListener{}, Processing: tt.processing, TagNames: tt.tagNames, Debug: true,
			}, integrations{
				startHTTPListener: func(_ config.HTTPListener, measurements chan<- parser.Measurement) chan<- bool {
					return source(measurements)
				},
				debug: func() chan<- parser.Measurement { return output },
			})
			if len(output) != tt.wantCount {
				t.Fatalf("received %d measurements, want %d", len(output), tt.wantCount)
			}
			if tt.wantName != "" {
				got := <-output
				if got.Name == nil || *got.Name != tt.wantName {
					t.Errorf("name = %v, want %q", got.Name, tt.wantName)
				}
			}
		})
	}
}

func TestRunDefaultsAndDisabledComponents(t *testing.T) {
	output := make(chan parser.Measurement, 1)
	m := processorMeasurement("AA:BB", 3)
	source := func(measurements chan<- parser.Measurement) chan<- bool {
		measurements <- m
		close(measurements)
		return make(chan bool, 1)
	}
	run(config.Config{
		GatewayPolling:     &config.GatewayPolling{Enabled: boolPtr(true)},
		MQTTListener:       &config.MQTTListener{Enabled: boolPtr(false)},
		HTTPListener:       &config.HTTPListener{Enabled: boolPtr(false)},
		InfluxDBPublisher:  &config.InfluxDBPublisher{Enabled: boolPtr(false)},
		InfluxDB3Publisher: &config.InfluxDB3Publisher{Enabled: boolPtr(false)},
		Prometheus:         &config.Prometheus{Enabled: boolPtr(false)},
		MQTTPublisher:      &config.MQTTPublisher{Enabled: boolPtr(false)},
		Debug:              true,
	}, integrations{
		startMQTTListener: func(_ config.MQTTListener, _ chan<- parser.Measurement) chan<- bool {
			t.Fatal("disabled source was started")
			return nil
		},
		startHTTPListener: func(_ config.HTTPListener, _ chan<- parser.Measurement) chan<- bool {
			t.Fatal("disabled source was started")
			return nil
		},
		debug: func() chan<- parser.Measurement { return output },
		startGatewayPolling: func(_ config.GatewayPolling, measurements chan<- parser.Measurement) chan<- bool {
			return source(measurements)
		},
		influxDB: func(config.InfluxDBPublisher) chan<- parser.Measurement {
			t.Fatal("disabled sink was started")
			return nil
		},
		influxDB3: func(config.InfluxDB3Publisher) chan<- parser.Measurement {
			t.Fatal("disabled sink was started")
			return nil
		},
		prometheus: func(config.Prometheus) chan<- parser.Measurement {
			t.Fatal("disabled sink was started")
			return nil
		},
		mqtt: func(config.MQTTPublisher) chan<- parser.Measurement {
			t.Fatal("disabled sink was started")
			return nil
		},
	})
	got := <-output
	if got.AccelerationTotal == nil || got.SoundInstant != nil {
		t.Errorf("default processing values incorrect: %#v", got)
	}
}

func TestRunFatalConfigurations(t *testing.T) {
	scenarios := map[string]string{
		"unknown-mode":    "Unrecognized filter_mode",
		"empty-allowlist": "no allowed tags",
		"empty-denylist":  "no denied tags",
		"empty-named":     "no tag names",
		"no-sources":      "No datasources configured",
		"no-sinks":        "No data consumers/sinks configured",
		"run-wrapper":     "No datasources configured",
	}
	for scenario, expected := range scenarios {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=TestRunFatalChild")
			cmd.Env = append(os.Environ(), "RUUVIBRIDGE_PROCESSOR_FATAL="+scenario)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), expected) {
				t.Fatalf("scenario %s did not exit with %q: %v\n%s", scenario, expected, err, output)
			}
		})
	}
}

func TestRunFatalChild(t *testing.T) {
	scenario := os.Getenv("RUUVIBRIDGE_PROCESSOR_FATAL")
	switch scenario {
	case "run-wrapper":
		Run(config.Config{})
		return
	case "":
		return
	}
	conf := config.Config{}
	switch scenario {
	case "unknown-mode":
		conf.Processing = &config.Processing{FilterMode: "invalid"}
	case "empty-allowlist":
		conf.Processing = &config.Processing{FilterMode: "allowlist"}
	case "empty-denylist":
		conf.Processing = &config.Processing{FilterMode: "denylist"}
	case "empty-named":
		conf.Processing = &config.Processing{FilterMode: "named"}
	case "no-sinks":
		conf.HTTPListener = &config.HTTPListener{}
	}
	integrations := integrations{}
	if scenario == "no-sinks" {
		integrations.startHTTPListener = func(_ config.HTTPListener, _ chan<- parser.Measurement) chan<- bool {
			return make(chan bool, 1)
		}
	}
	run(conf, integrations)
}

func processorMeasurement(mac string, format int64) parser.Measurement {
	temperature, humidity := 20.0, 50.0
	acceleration := 1.0
	sound := 40.0
	return parser.Measurement{
		CommonData: parser.CommonData{Mac: mac, DataFormat: format},
		BasicEnvironmentalData: parser.BasicEnvironmentalData{
			Temperature: &temperature, Humidity: &humidity,
			AccelerationX: &acceleration, AccelerationY: &acceleration, AccelerationZ: &acceleration,
		},
		UnofficialData: parser.UnofficialData{SoundInstant: &sound},
	}
}

func boolPtr(value bool) *bool { return &value }
