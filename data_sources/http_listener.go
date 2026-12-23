package data_sources

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	"github.com/rs/zerolog/log"
)

var closeHTTPServer = (*http.Server).Close

func StartHTTPListener(conf config.HTTPListener, measurements chan<- parser.Measurement) chan<- bool {
	port := httpListenerPort(conf.Port)
	log.Info().Int("port", port).Msg("Starting http listener")

	seenTags := make(map[string]int64)
	serverMuxA := http.NewServeMux()
	serverMuxA.HandleFunc("/", newHTTPHandler(measurements, seenTags))
	server := &http.Server{Addr: fmt.Sprintf(":%d", port), Handler: serverMuxA}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("HTTP listener stopped unexpectedly")
		}
	}()

	stop := make(chan bool)
	go func() {
		<-stop
		if err := closeHTTPServer(server); err != nil {
			log.Error().Err(err).Msg("Failed to close HTTP listener")
		}
	}()
	return stop
}

func httpListenerPort(port int) int {
	if port == 0 {
		return 8080
	}
	return port
}

func newHTTPHandler(measurements chan<- parser.Measurement, seenTags map[string]int64) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			log.Error().Str("path", req.URL.Path).Err(err).Msg("Failed to read request body")
			return
		}
		req.Body.Close()
		logger := log.With().
			Str("path", req.URL.Path).
			Str("body", string(body)).
			Logger()
		logger.Trace().Msg("Received a http call")

		var gatewayHistory gatewayHistory
		err = json.Unmarshal(body, &gatewayHistory)
		if err != nil {
			logger.Error().Err(err).Msg("Failed to deserialize http listener data")
			return
		}

		for mac, data := range gatewayHistory.Data.Tags {
			mac = strings.ToUpper(mac)
			timestamp := data.Timestamp
			if seenTags[mac] == timestamp {
				continue
			}
			seenTags[mac] = timestamp
			measurement, ok := parser.Parse(data.Data)
			if ok {
				measurement.Mac = mac
				measurement.Rssi = &data.Rssi
				measurement.Timestamp = &timestamp
				measurements <- measurement
			}
		}
	}
}
