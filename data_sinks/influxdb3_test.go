package data_sinks

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/InfluxCommunity/influxdb3-go/v2/influxdb3"
	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	"github.com/influxdata/line-protocol/v2/lineprotocol"
)

func TestInfluxDB3FieldHelpers(t *testing.T) {
	point := influxdb3.NewPointWithMeasurement("measurements")
	floatValue := 1.5
	intValue := int64(2)
	boolValue := true
	influx3AddFloat(point, "float", &floatValue)
	influx3AddInt(point, "integer", &intValue)
	influx3AddBool(point, "boolean", &boolValue)
	influx3AddFloat(point, "missing_float", nil)
	influx3AddInt(point, "missing_integer", nil)
	influx3AddBool(point, "missing_boolean", nil)

	if got := point.GetDoubleField("float"); got == nil || *got != floatValue {
		t.Errorf("float field = %v", got)
	}
	if got := point.GetIntegerField("integer"); got == nil || *got != intValue {
		t.Errorf("integer field = %v", got)
	}
	if got := point.GetBooleanField("boolean"); got == nil || *got != boolValue {
		t.Errorf("boolean field = %v", got)
	}
	if len(point.GetFieldNames()) != 3 {
		t.Errorf("unexpected fields: %v", point.GetFieldNames())
	}
}

func TestParseInfluxDB3Precision(t *testing.T) {
	for _, tt := range []struct {
		name string
		want lineprotocol.Precision
	}{
		{"nanosecond", lineprotocol.Nanosecond},
		{"microsecond", lineprotocol.Microsecond},
		{"millisecond", lineprotocol.Millisecond},
		{"second", lineprotocol.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInfluxDB3Precision(tt.name)
			if err != nil || got != tt.want {
				t.Errorf("parseInfluxDB3Precision(%q) = %v, %v; want %v", tt.name, got, err, tt.want)
			}
		})
	}
	if _, err := parseInfluxDB3Precision("minute"); err == nil {
		t.Error("unsupported precision did not return an error")
	}
}

func TestInfluxDB3SinkWritesMeasurement(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading write request: %v", err)
		}
		requests <- r.URL.Path + "?" + r.URL.RawQuery + "\n" + string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	measurements := InfluxDB3(config.InfluxDB3Publisher{
		Url: server.URL, AuthToken: "test-token", Database: "database", Measurement: "measurements",
		TimestampPrecision: "second", AdditionalTags: map[string]string{"site": "test"},
	})
	measurements <- completeMeasurement()
	select {
	case request := <-requests:
		for _, expected := range []string{"/api/v2/write", "bucket=database", "temperature=1", "txPower=8i", "site=test"} {
			if !strings.Contains(request, expected) {
				t.Errorf("InfluxDB3 request %q missing %q", request, expected)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("InfluxDB3 did not write the measurement")
	}
	time.Sleep(25 * time.Millisecond)
	close(measurements)
}

func TestInfluxDB3SinkDefaultsAndInvalidPrecision(t *testing.T) {
	requests := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- fmt.Sprintf("%s?%s", r.URL.Path, r.URL.RawQuery)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	measurements := InfluxDB3(config.InfluxDB3Publisher{
		Url: server.URL, AuthToken: "test-token", Database: "database", TimestampPrecision: "invalid",
		MinimumInterval: time.Hour,
	})
	temperature := 20.0
	m := parser.Measurement{
		CommonData:             parser.CommonData{Mac: "AA:BB"},
		BasicEnvironmentalData: parser.BasicEnvironmentalData{Temperature: &temperature},
	}
	measurements <- m
	measurements <- m
	select {
	case request := <-requests:
		if !strings.Contains(request, "/api/v2/write") || !strings.Contains(request, "bucket=database") {
			t.Errorf("unexpected InfluxDB3 request: %q", request)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("InfluxDB3 did not write with default precision")
	}
	time.Sleep(25 * time.Millisecond)
	close(measurements)
}

func TestInfluxDB3DefaultEndpoint(t *testing.T) {
	measurements := InfluxDB3(config.InfluxDB3Publisher{AuthToken: "test-token", Database: "database"})
	close(measurements)
	time.Sleep(10 * time.Millisecond)
}

func TestInfluxDB3ClientErrorAndWriteError(t *testing.T) {
	oldFactory := newInfluxDB3Client
	defer func() {
		newInfluxDB3Client = oldFactory
	}()

	requests := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests <- struct{}{}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	newInfluxDB3Client = func(conf influxdb3.ClientConfig) (*influxdb3.Client, error) {
		client, err := influxdb3.New(conf)
		return client, errForTest(err)
	}
	measurements := InfluxDB3(config.InfluxDB3Publisher{
		Url: server.URL, AuthToken: "test-token", Database: "database",
	})
	temperature := 20.0
	measurements <- parser.Measurement{
		CommonData:             parser.CommonData{Mac: "AA:BB"},
		BasicEnvironmentalData: parser.BasicEnvironmentalData{Temperature: &temperature},
	}
	select {
	case <-requests:
	case <-time.After(5 * time.Second):
		t.Fatal("InfluxDB3 did not attempt the write")
	}
	time.Sleep(25 * time.Millisecond)
	close(measurements)
}

func errForTest(err error) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("simulated client warning")
}
