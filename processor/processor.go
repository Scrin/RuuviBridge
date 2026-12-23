package processor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/barcar/RuuviBridge/common/version"
	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/data_sinks"
	"github.com/barcar/RuuviBridge/data_sources"
	"github.com/barcar/RuuviBridge/parser"
	"github.com/barcar/RuuviBridge/value_calculator"
	"github.com/rs/zerolog/log"
)

func Run(config config.Config) {
	run(config, integrations{
		startGatewayPolling: data_sources.StartGatewayPolling,
		startMQTTListener:   data_sources.StartMQTTListener,
		startHTTPListener:   data_sources.StartHTTPListener,
		debug:               data_sinks.Debug,
		influxDB:            data_sinks.InfluxDB,
		influxDB3:           data_sinks.InfluxDB3,
		prometheus:          data_sinks.Prometheus,
		mqtt:                data_sinks.MQTT,
	})
}

type integrations struct {
	startGatewayPolling func(config.GatewayPolling, chan<- parser.Measurement) chan<- bool
	startMQTTListener   func(config.MQTTListener, chan<- parser.Measurement) chan<- bool
	startHTTPListener   func(config.HTTPListener, chan<- parser.Measurement) chan<- bool
	debug               func() chan<- parser.Measurement
	influxDB            func(config.InfluxDBPublisher) chan<- parser.Measurement
	influxDB3           func(config.InfluxDB3Publisher) chan<- parser.Measurement
	prometheus          func(config.Prometheus) chan<- parser.Measurement
	mqtt                func(config.MQTTPublisher) chan<- parser.Measurement
}

func run(config config.Config, integrations integrations) {
	log.Info().Str("version", version.Version).Msg("RuuviBridge starting up")
	measurements := make(chan parser.Measurement, 1024)
	var sinks []chan<- parser.Measurement

	extendedValues := true     // default
	includeUnofficial := false // default
	filterMap := make(map[string]any)
	disableFormats := []string(nil)
	allowlist := false
	denylist := false
	namedOnly := false
	if config.Processing != nil {
		processing := config.Processing
		if processing.ExtendedValues != nil {
			extendedValues = *processing.ExtendedValues
		}
		includeUnofficial = processing.IncludeUnofficial
		disableFormats = processing.DisableFormats
		switch processing.FilterMode {
		case "allowlist":
			allowlist = true
			if len(config.Processing.FilterList) == 0 {
				log.Fatal().Msg("filter_mode configured as allowlist but no allowed tags configured!")
			}
		case "denylist":
			denylist = true
			if len(config.Processing.FilterList) == 0 {
				log.Fatal().Msg("filter_mode configured as denylist but no denied tags configured!")
			}
		case "named":
			namedOnly = true
			if len(config.TagNames) == 0 {
				log.Fatal().Msg("filter_mode configured as named but no tag names configured!")
			}
		case "none":
		default:
			log.Fatal().Str("filter_mode", processing.FilterMode).Msg("Unrecognized filter_mode")
		}
		for _, mac := range config.Processing.FilterList {
			formattedMac := strings.ToUpper(strings.ReplaceAll(mac, ":", ""))
			filterMap[formattedMac] = struct{}{}
		}
	}

	log.Info().Msg("Starting data sources")
	datasourcesStarted := false
	if config.GatewayPolling != nil && (config.GatewayPolling.Enabled == nil || *config.GatewayPolling.Enabled) {
		stop := integrations.startGatewayPolling(*config.GatewayPolling, measurements)
		defer func() { stop <- true }()
		datasourcesStarted = true
	}
	if config.MQTTListener != nil && (config.MQTTListener.Enabled == nil || *config.MQTTListener.Enabled) {
		stop := integrations.startMQTTListener(*config.MQTTListener, measurements)
		defer func() { stop <- true }()
		datasourcesStarted = true
	}
	if config.HTTPListener != nil && (config.HTTPListener.Enabled == nil || *config.HTTPListener.Enabled) {
		stop := integrations.startHTTPListener(*config.HTTPListener, measurements)
		defer func() { stop <- true }()
		datasourcesStarted = true
	}
	if !datasourcesStarted {
		log.Fatal().Msg("No datasources configured! Please check the config.")
	}

	log.Info().Msg("Starting data sinks")
	datasinksStarted := false
	if config.Debug {
		sinks = append(sinks, integrations.debug())
		datasinksStarted = true
	}
	if config.InfluxDBPublisher != nil && (config.InfluxDBPublisher.Enabled == nil || *config.InfluxDBPublisher.Enabled) {
		sinks = append(sinks, integrations.influxDB(*config.InfluxDBPublisher))
		datasinksStarted = true
	}
	if config.InfluxDB3Publisher != nil && (config.InfluxDB3Publisher.Enabled == nil || *config.InfluxDB3Publisher.Enabled) {
		sinks = append(sinks, integrations.influxDB3(*config.InfluxDB3Publisher))
		datasinksStarted = true
	}
	if config.Prometheus != nil && (config.Prometheus.Enabled == nil || *config.Prometheus.Enabled) {
		sinks = append(sinks, integrations.prometheus(*config.Prometheus))
		datasinksStarted = true
	}
	if config.MQTTPublisher != nil && (config.MQTTPublisher.Enabled == nil || *config.MQTTPublisher.Enabled) {
		sinks = append(sinks, integrations.mqtt(*config.MQTTPublisher))
		datasinksStarted = true
	}
	if !datasinksStarted {
		log.Fatal().Msg("No data consumers/sinks configured! Please check the config.")
	}

	log.Info().Msg("Starting processing")
	for measurement := range measurements {
		_, isOnList := filterMap[strings.ReplaceAll(measurement.Mac, ":", "")]
		if denylist && isOnList {
			log.Trace().Str("mac", measurement.Mac).Str("filter_mode", "denylist").Msg("Measurement dropped")
			continue
		}
		if allowlist && !isOnList {
			log.Trace().Str("mac", measurement.Mac).Str("filter_mode", "allowlist").Msg("Measurement dropped")
			continue
		}

		if slices.Contains(disableFormats, fmt.Sprintf("%X", measurement.DataFormat)) {
			log.Trace().Str("mac", measurement.Mac).Str("data_format", fmt.Sprintf("%X", measurement.DataFormat)).Msg("Measurement dropped")
			continue
		}

		name := config.TagNames[strings.ReplaceAll(measurement.Mac, ":", "")]
		if name != "" {
			measurement.Name = &name
		} else if namedOnly {
			log.Trace().Str("mac", measurement.Mac).Str("filter_mode", "named").Msg("Measurement dropped")
			continue
		}

		if extendedValues {
			value_calculator.CalcExtendedValues(&measurement)
		}

		if !includeUnofficial {
			measurement.UnofficialData = parser.UnofficialData{}
		}

		for _, sink := range sinks {
			sink <- measurement
		}
		log.Trace().Str("mac", measurement.Mac).Msg("Measurement processed")
	}
}
