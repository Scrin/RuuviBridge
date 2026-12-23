package data_sources

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	"github.com/rs/zerolog"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type errorReadBody struct{}

func (errorReadBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (errorReadBody) Close() error             { return nil }

func TestPollErrors(t *testing.T) {
	measurements := make(chan parser.Measurement, 1)
	logger := zerolog.Nop()
	tests := []struct {
		name   string
		url    string
		client *http.Client
	}{
		{"invalid request", "http://example.com/\n", &http.Client{}},
		{"request failure", "http://example.com", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("request failed")
		})}},
		{"body read failure", "http://example.com", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: errorReadBody{}, Header: make(http.Header)}, nil
		})}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pollWithClient(tt.url, "", measurements, make(map[string]int64), logger, tt.client)
		})
	}
	if len(measurements) != 0 {
		t.Fatalf("unexpected measurements: %d", len(measurements))
	}
}

func TestPollGatewayHistory(t *testing.T) {
	const valid = `{"data":{"tags":{"aa:bb":{"rssi":-42,"timestamp":123,"data":"` + validFormat3 + `"}}}}`
	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid json", "{", 0},
		{"invalid history structure", `{"data":{"tags":"wrong"}}`, 0},
		{"authentication failure", `{"gateway_name":"gateway"}`, 0},
		{"valid measurement", valid, 1},
		{"invalid measurement", `{"data":{"tags":{"aa:bb":{"timestamp":123,"data":"bad"}}}}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/history" {
					t.Errorf("path = %q, want /history", r.URL.Path)
				}
				if tt.name == "valid measurement" && r.Header.Get("Authorization") != "Bearer token" {
					t.Errorf("authorization = %q", r.Header.Get("Authorization"))
				}
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			measurements := make(chan parser.Measurement, 2)
			seen := make(map[string]int64)
			poll(server.URL, "token", measurements, seen, zerolog.Nop())
			if len(measurements) != tt.want {
				t.Fatalf("emitted %d measurements, want %d", len(measurements), tt.want)
			}
			if tt.want == 1 {
				m := <-measurements
				if m.Mac != "AA:BB" || *m.Rssi != -42 || *m.Timestamp != 123 {
					t.Errorf("unexpected measurement: %#v", m)
				}
				poll(server.URL, "token", measurements, seen, zerolog.Nop())
				if len(measurements) != 0 {
					t.Error("duplicate tag timestamp was emitted")
				}
			}
		})
	}
}

func TestGatewayPollerAndStart(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, fmt.Sprintf(`{"data":{"tags":{"aa:bb":{"timestamp":%d,"data":"%s"}}}}`, requests.Load(), validFormat3))
	}))
	defer server.Close()

	measurements := make(chan parser.Measurement, 4)
	stop := StartGatewayPolling(config.GatewayPolling{GatewayUrl: server.URL}, measurements)
	select {
	case <-measurements:
	case <-time.After(time.Second):
		t.Fatal("initial gateway poll did not emit a measurement")
	}
	stop <- true

	stopPoller := make(chan bool)
	go gatewayPoller(server.URL, "", time.Millisecond, measurements, stopPoller, zerolog.Nop())
	deadline := time.After(time.Second)
	for requests.Load() < 3 {
		select {
		case <-deadline:
			t.Fatal("gateway poller did not poll again")
		case <-time.After(time.Millisecond):
		}
	}
	stopPoller <- true
}
