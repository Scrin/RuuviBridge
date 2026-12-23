package data_sinks

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/parser"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type signalWriter struct {
	once sync.Once
	done chan struct{}
}

type repeatedSignalWriter struct {
	writes chan struct{}
}

func (w repeatedSignalWriter) Write(p []byte) (int, error) {
	w.writes <- struct{}{}
	return len(p), nil
}

func (w *signalWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.done) })
	return len(p), nil
}

func TestDebugSink(t *testing.T) {
	oldLogger := log.Logger
	writer := repeatedSignalWriter{writes: make(chan struct{}, 2)}
	log.Logger = zerolog.New(writer)
	defer func() { log.Logger = oldLogger }()

	measurements := Debug()
	measurements <- parser.Measurement{CommonData: parser.CommonData{Mac: "AA:BB"}}
	for range 2 {
		select {
		case <-writer.writes:
		case <-time.After(time.Second):
			t.Fatal("debug sink did not process measurement")
		}
	}
	close(measurements)
}

func TestDebugSinkSerializationErrors(t *testing.T) {
	oldLogger := log.Logger
	oldMarshal, oldUnmarshal := marshalJSON, unmarshalJSON
	defer func() {
		log.Logger = oldLogger
		marshalJSON, unmarshalJSON = oldMarshal, oldUnmarshal
	}()

	for _, test := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{
			name:      "marshal",
			marshal:   func(any) ([]byte, error) { return nil, errors.New("marshal failed") },
			unmarshal: oldUnmarshal,
		},
		{
			name:      "unmarshal",
			marshal:   func(any) ([]byte, error) { return []byte("{"), nil },
			unmarshal: func([]byte, any) error { return errors.New("unmarshal failed") },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			writer := repeatedSignalWriter{writes: make(chan struct{}, 2)}
			log.Logger = zerolog.New(writer)
			marshalJSON, unmarshalJSON = test.marshal, test.unmarshal
			measurements := Debug()
			measurements <- parser.Measurement{}
			for range 2 {
				select {
				case <-writer.writes:
				case <-time.After(time.Second):
					t.Fatal("debug sink did not log serialization failure")
				}
			}
			close(measurements)
		})
	}
}
