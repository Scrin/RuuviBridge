package data_sinks

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestHomeAssistantDiscovery(t *testing.T) {
	client := &sinkMQTTClient{}
	conf := config.MQTTPublisher{
		TopicPrefix: "ruuvi", HomeassistantDiscoveryPrefix: "homeassistant",
		LWTTopic: "status", LWTOnlinePayload: "online", LWTOfflinePayload: "offline",
		RetainMessages: true,
	}
	m := completeMeasurement()
	publishHomeAssistantDiscoveries(client, conf, m)

	client.mu.Lock()
	published := append([]publishedMessage(nil), client.messages...)
	client.mu.Unlock()
	if len(published) < 50 {
		t.Fatalf("only %d discovery messages were published", len(published))
	}
	var checked bool
	for _, message := range published {
		if !message.retain {
			t.Errorf("discovery message %s was not retained", message.topic)
		}
		if strings.Contains(message.topic, "ruuvitag_AABB_temperature/config") {
			var discovery homeassistantDiscovery
			if err := json.Unmarshal([]byte(message.payload), &discovery); err != nil {
				t.Fatal(err)
			}
			if discovery.Device.Name != "test" || discovery.StateTopic != "ruuvi/AA:BB" ||
				discovery.AvailabilityTopic != "status" || discovery.PayloadAvailable != "online" ||
				discovery.ValueTemplate != "{{ (value_json.temperature) | round(2) }}" {
				t.Errorf("unexpected temperature discovery: %#v", discovery)
			}
			checked = true
		}
	}
	if !checked {
		t.Error("temperature discovery config was not published")
	}

	client = &sinkMQTTClient{}
	publishHomeAssistantDiscovery(client, conf, parser.Measurement{CommonData: parser.CommonData{Mac: "AA:BB"}}, homeassistantDiscoveryConfig{
		Available: true, EntityName: "Temperature", UnitOfMeasurement: "°C", JsonAttribute: "temperature",
	})
	client.mu.Lock()
	var unnamed homeassistantDiscovery
	for _, message := range client.messages {
		if strings.HasSuffix(message.topic, "/config") {
			_ = json.Unmarshal([]byte(message.payload), &unnamed)
		}
	}
	client.mu.Unlock()
	if unnamed.Device.Name != "RuuviTag AA:BB" {
		t.Errorf("default device name = %q", unnamed.Device.Name)
	}

	client = &sinkMQTTClient{}
	publishHomeAssistantDiscoveries(client, conf, parser.Measurement{CommonData: parser.CommonData{Mac: "AA:BB"}})
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.messages) < 50 {
		t.Fatalf("unavailable entities did not publish removal messages: %d", len(client.messages))
	}
	for _, message := range client.messages {
		if !strings.HasSuffix(message.topic, "/config") && !strings.HasSuffix(message.topic, "/attributes") {
			t.Errorf("unexpected discovery topic %q", message.topic)
		}
		if message.payload != "" {
			t.Errorf("unavailable discovery payload was not empty: %q", message.payload)
		}
	}
}

var _ mqtt.Client = (*sinkMQTTClient)(nil)

func TestHomeAssistantDiscoverySerializationErrors(t *testing.T) {
	oldMarshal, oldLogger := marshalJSON, log.Logger
	defer func() {
		marshalJSON, log.Logger = oldMarshal, oldLogger
	}()
	conf := config.MQTTPublisher{HomeassistantDiscoveryPrefix: "homeassistant"}
	measurement := parser.Measurement{CommonData: parser.CommonData{Mac: "AA:BB"}}
	measurement.Temperature = floatPointer(20)

	for _, target := range []string{"discovery", "attributes"} {
		t.Run(target, func(t *testing.T) {
			writer := &signalWriter{done: make(chan struct{})}
			log.Logger = zerolog.New(writer)
			marshalJSON = func(value any) ([]byte, error) {
				if target == "discovery" {
					if _, ok := value.(homeassistantDiscovery); ok {
						return nil, errors.New("marshal failed")
					}
				} else if _, ok := value.(homeassistantDiscoveryAttributes); ok {
					return nil, errors.New("marshal failed")
				}
				return oldMarshal(value)
			}
			client := &sinkMQTTClient{}
			publishHomeAssistantDiscovery(client, conf, measurement, homeassistantDiscoveryConfig{
				Available: true, EntityName: "Temperature", JsonAttribute: "temperature",
			})
			select {
			case <-writer.done:
			case <-time.After(time.Second):
				t.Fatal("discovery serialization error was not logged")
			}
			client.mu.Lock()
			defer client.mu.Unlock()
			if len(client.messages) != 0 {
				t.Errorf("published invalid discovery payload: %v", client.messages)
			}
		})
	}
}

func floatPointer(value float64) *float64 { return &value }
