package data_sinks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	"github.com/influxdata/influxdb-client-go/v2/api/write"
)

func TestInfluxDBFieldHelpers(t *testing.T) {
	point := write.NewPointWithMeasurement("measurements")
	floatValue := 1.5
	intValue := int64(2)
	boolValue := true
	addFloat(point, "float", &floatValue)
	addInt(point, "integer", &intValue)
	addBool(point, "boolean", &boolValue)
	addFloat(point, "missing_float", nil)
	addInt(point, "missing_integer", nil)
	addBool(point, "missing_boolean", nil)
	if fields := point.FieldList(); len(fields) != 3 {
		t.Fatalf("got %d fields, want 3", len(fields))
	}
}

func TestInfluxDBSinkWritesMeasurement(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading write request: %v", err)
		}
		requests <- string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	measurements := InfluxDB(config.InfluxDBPublisher{
		Url: server.URL, Org: "org", Bucket: "bucket", Measurement: "measurements",
		AdditionalTags: map[string]string{"site": "test"},
	})
	measurements <- completeMeasurement()
	select {
	case body := <-requests:
		for _, field := range []string{"temperature=1", "txPower=8i", "calibrationInProgress=true"} {
			if !strings.Contains(body, field) {
				t.Errorf("InfluxDB line %q missing %q", body, field)
			}
		}
		if !strings.Contains(body, "mac=AA") || !strings.Contains(body, "site=test") || !strings.Contains(body, "name=test") {
			t.Errorf("InfluxDB tags missing from line: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("InfluxDB did not write the measurement")
	}
	time.Sleep(25 * time.Millisecond)
	close(measurements)
}

func TestInfluxDBSinkDefaultsAndRateLimit(t *testing.T) {
	requests := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	measurements := InfluxDB(config.InfluxDBPublisher{
		Url: server.URL, Org: "org", MinimumInterval: time.Hour,
	})
	temperature := 20.0
	m := parser.Measurement{
		CommonData:             parser.CommonData{Mac: "AA:BB"},
		BasicEnvironmentalData: parser.BasicEnvironmentalData{Temperature: &temperature},
	}
	measurements <- m
	measurements <- m
	select {
	case <-requests:
	case <-time.After(5 * time.Second):
		t.Fatal("InfluxDB did not write the measurement")
	}
	select {
	case <-requests:
		t.Fatal("InfluxDB rate limit allowed a duplicate measurement")
	case <-time.After(30 * time.Millisecond):
	}
	time.Sleep(25 * time.Millisecond)
	close(measurements)
}

func TestInfluxDBSinkDefaultEndpoint(t *testing.T) {
	measurements := InfluxDB(config.InfluxDBPublisher{Org: "org"})
	close(measurements)
	time.Sleep(10 * time.Millisecond)
}

func TestInfluxDBSinkWriteError(t *testing.T) {
	requests := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests <- struct{}{}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	measurements := InfluxDB(config.InfluxDBPublisher{Url: server.URL, Org: "org", Bucket: "bucket"})
	measurements <- completeMeasurement()
	select {
	case <-requests:
	case <-time.After(5 * time.Second):
		t.Fatal("InfluxDB did not attempt the write")
	}
	time.Sleep(25 * time.Millisecond)
	close(measurements)
}
