package data_sinks

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
)

func TestPrometheusPort(t *testing.T) {
	if got := prometheusPort(0); got != 8081 {
		t.Errorf("prometheusPort(0) = %d, want 8081", got)
	}
	if got := prometheusPort(9000); got != 9000 {
		t.Errorf("prometheusPort(9000) = %d, want 9000", got)
	}
}

func TestPrometheusExportsMeasurements(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("coverage_%d", time.Now().UnixNano())
	measurements := Prometheus(config.Prometheus{Port: port, MeasurementMetricPrefix: prefix})
	m := completeMeasurement()
	measurements <- m
	recordMetrics(parser.Measurement{CommonData: parser.CommonData{Mac: "00:00"}})

	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/metrics", port))
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr != nil {
				t.Fatal(readErr)
			}
			output := string(body)
			if strings.Contains(output, prefix+"_temperature") {
				if !strings.Contains(output, `name="test"`) || !strings.Contains(output, `mac="AA:BB"`) ||
					!strings.Contains(output, `data_format="E1"`) ||
					!strings.Contains(output, prefix+"_calibration_in_progress") {
					t.Fatal("metrics missing expected labels or diagnostics")
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("Prometheus metrics endpoint did not expose the measurement")
}

func completeMeasurement() parser.Measurement {
	f := func(v float64) *float64 { return &v }
	i := func(v int64) *int64 { return &v }
	b := func(v bool) *bool { return &v }
	name := "test"
	return parser.Measurement{
		CommonData: parser.CommonData{Name: &name, Mac: "AA:BB", DataFormat: 0xe1},
		BasicEnvironmentalData: parser.BasicEnvironmentalData{
			Temperature: f(1), Humidity: f(2), Pressure: f(3), AccelerationX: f(4), AccelerationY: f(5),
			AccelerationZ: f(6), BatteryVoltage: f(7), TxPower: i(8), Rssi: i(9), MovementCounter: i(10),
		},
		AirQualityData: parser.AirQualityData{
			Pm1p0: f(11), Pm2p5: f(12), Pm4p0: f(13), Pm10p0: f(14), CO2: f(15), VOC: f(16), NOX: f(17), Illuminance: f(18),
		},
		DiagnosticsData: parser.DiagnosticsData{MeasurementSequenceNumber: i(19), CalibrationInProgress: b(true)},
		UnofficialData:  parser.UnofficialData{SoundInstant: f(20), SoundAverage: f(21), SoundPeak: f(22), ButtonPressedOnBoot: b(false), RtcOnBoot: b(true)},
		CalculatedData: parser.CalculatedData{
			AccelerationTotal: f(23), AbsoluteHumidity: f(24), DewPoint: f(25), EquilibriumVaporPressure: f(26),
			AirDensity: f(27), AccelerationAngleFromX: f(28), AccelerationAngleFromY: f(29), AccelerationAngleFromZ: f(30), AirQualityIndex: f(31),
		},
	}
}
