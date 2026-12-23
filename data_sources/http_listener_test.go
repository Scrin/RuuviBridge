package data_sources

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type failingReadCloser struct{}

func (failingReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingReadCloser) Close() error             { return nil }

const validFormat3 = "0201041bff99040329001a1ece1efc18f94202ca0b53"

func TestHTTPHandler(t *testing.T) {
	measurements := make(chan parser.Measurement, 2)
	handler := newHTTPHandler(measurements, make(map[string]int64))

	t.Run("bad body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Body = failingReadCloser{}
		handler(httptest.NewRecorder(), req)
	})
	t.Run("malformed json and invalid measurement", func(t *testing.T) {
		for _, body := range []string{"{", `{"data":{"tags":{"AA:BB":{"timestamp":1,"data":"bad"}}}}`} {
			handler(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		}
		if len(measurements) != 0 {
			t.Fatalf("unexpected measurements: %d", len(measurements))
		}
	})
	t.Run("valid and duplicate measurement", func(t *testing.T) {
		body := `{"data":{"tags":{"aa:bb":{"rssi":-42,"timestamp":123,"data":"` + validFormat3 + `"}}}}`
		for range 2 {
			handler(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/history", strings.NewReader(body)))
		}
		select {
		case measurement := <-measurements:
			if measurement.Mac != "AA:BB" || measurement.Rssi == nil || *measurement.Rssi != -42 ||
				measurement.Timestamp == nil || *measurement.Timestamp != 123 {
				t.Errorf("unexpected parsed measurement: %#v", measurement)
			}
		default:
			t.Fatal("valid measurement was not emitted")
		}
		if len(measurements) != 0 {
			t.Errorf("duplicate measurement was emitted")
		}
	})
}

func TestStartHTTPListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	oldClose := closeHTTPServer
	closed := make(chan struct{})
	closeHTTPServer = func(server *http.Server) error {
		defer close(closed)
		return oldClose(server)
	}
	defer func() { closeHTTPServer = oldClose }()
	stop := StartHTTPListener(config.HTTPListener{Port: port}, make(chan parser.Measurement, 1))
	address := fmt.Sprintf("127.0.0.1:%d", port)
	waitForHTTPListener(t, address, true)
	stop <- true
	<-closed
}

func waitForHTTPListener(t *testing.T, address string, wantOpen bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		connection, err := net.DialTimeout("tcp", address, 10*time.Millisecond)
		open := err == nil
		if connection != nil {
			connection.Close()
		}
		if open == wantOpen {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("listener %s open = %v, want %v", address, !wantOpen, wantOpen)
}

func TestHTTPListenerPort(t *testing.T) {
	if got := httpListenerPort(0); got != 8080 {
		t.Errorf("httpListenerPort(0) = %d, want 8080", got)
	}
	if got := httpListenerPort(9000); got != 9000 {
		t.Errorf("httpListenerPort(9000) = %d, want 9000", got)
	}
}

type sourceLogWriter struct {
	messages chan string
}

func (w sourceLogWriter) Write(message []byte) (int, error) {
	w.messages <- string(message)
	return len(message), nil
}

func TestStartHTTPListenerCloseError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	oldClose, oldLogger := closeHTTPServer, log.Logger
	writer := sourceLogWriter{messages: make(chan string, 8)}
	log.Logger = zerolog.New(writer)
	closeHTTPServer = func(server *http.Server) error {
		if err := server.Close(); err != nil {
			return err
		}
		return fmt.Errorf("injected close error")
	}
	defer func() {
		closeHTTPServer = oldClose
		log.Logger = oldLogger
	}()

	stop := StartHTTPListener(config.HTTPListener{Port: port}, make(chan parser.Measurement, 1))
	stop <- true
	deadline := time.After(time.Second)
	for {
		select {
		case message := <-writer.messages:
			if strings.Contains(message, "Failed to close HTTP listener") {
				return
			}
		case <-deadline:
			t.Fatal("HTTP listener close error was not logged")
		}
	}
}

func TestStartHTTPListenerListenError(t *testing.T) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port

	oldLogger := log.Logger
	writer := sourceLogWriter{messages: make(chan string, 8)}
	log.Logger = zerolog.New(writer)
	defer func() { log.Logger = oldLogger }()

	stop := StartHTTPListener(config.HTTPListener{Port: port}, make(chan parser.Measurement, 1))
	defer func() {
		stop <- true
		listener.Close()
	}()
	deadline := time.After(time.Second)
	for {
		select {
		case message := <-writer.messages:
			if strings.Contains(message, "HTTP listener stopped unexpectedly") {
				return
			}
		case <-deadline:
			t.Fatal("HTTP listener startup failure was not logged")
		}
	}
}
