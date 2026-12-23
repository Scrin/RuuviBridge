package data_sinks

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type sinkToken struct{ err error }

func (sinkToken) Wait() bool                     { return true }
func (sinkToken) WaitTimeout(time.Duration) bool { return true }
func (sinkToken) Done() <-chan struct{}          { ch := make(chan struct{}); close(ch); return ch }
func (t sinkToken) Error() error                 { return t.err }

type publishedMessage struct {
	topic   string
	payload string
	retain  bool
}

type sinkMQTTClient struct {
	mqtt.Client
	mu           sync.Mutex
	messages     []publishedMessage
	options      *mqtt.ClientOptions
	connectError error
}

func (c *sinkMQTTClient) Connect() mqtt.Token { return sinkToken{err: c.connectError} }
func (c *sinkMQTTClient) Publish(topic string, _ byte, retain bool, payload interface{}) mqtt.Token {
	data, _ := json.Marshal(payload)
	if value, ok := payload.(string); ok {
		data = []byte(value)
	}
	c.mu.Lock()
	c.messages = append(c.messages, publishedMessage{topic: topic, payload: string(data), retain: retain})
	c.mu.Unlock()
	return sinkToken{}
}

func TestMQTTPublisherAndRawFields(t *testing.T) {
	oldFactory := newMQTTClient
	client := &sinkMQTTClient{}
	newMQTTClient = func(options *mqtt.ClientOptions) mqtt.Client {
		client.options = options
		return client
	}
	defer func() { newMQTTClient = oldFactory }()

	measurements := MQTT(config.MQTTPublisher{
		TopicPrefix:                  "tags",
		PublishRaw:                   true,
		RetainMessages:               true,
		LWTTopic:                     "status",
		HomeassistantDiscoveryPrefix: "homeassistant",
	})
	m := completeMeasurement()
	measurements <- m
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		client.mu.Lock()
		complete := false
		for _, message := range client.messages {
			if message.topic == "tags/AA:BB/calibrationInProgress" {
				complete = true
			}
		}
		client.mu.Unlock()
		if complete {
			break
		}
		time.Sleep(time.Millisecond)
	}

	client.mu.Lock()
	published := append([]publishedMessage(nil), client.messages...)
	client.mu.Unlock()
	if client.options.ClientID != "RuuviBridgePublisher" || client.options.WillTopic != "status" ||
		string(client.options.WillPayload) != `{"state":"offline"}` {
		t.Errorf("unexpected MQTT defaults/will: %#v", client.options)
	}
	if len(published) < 36 {
		t.Fatalf("published %d messages, want status, JSON and every raw field", len(published))
	}
	foundJSON, foundFloat, foundInteger, foundBoolean := false, false, false, false
	for _, message := range published {
		switch message.topic {
		case "tags/AA:BB":
			foundJSON = true
			var decoded map[string]interface{}
			if err := json.Unmarshal([]byte(message.payload), &decoded); err != nil {
				t.Errorf("invalid JSON payload: %v", err)
			}
		case "tags/AA:BB/temperature":
			foundFloat = message.payload == "1"
		case "tags/AA:BB/txPower":
			foundInteger = message.payload == "8"
		case "tags/AA:BB/calibrationInProgress":
			foundBoolean = message.payload == "true"
		}
		if message.topic != "status" && !message.retain {
			t.Errorf("message %s was not retained", message.topic)
		}
	}
	if !foundJSON || !foundFloat || !foundInteger || !foundBoolean {
		t.Errorf("missing expected JSON/raw messages: json=%v float=%v int=%v bool=%v", foundJSON, foundFloat, foundInteger, foundBoolean)
	}
	close(measurements)
}

func TestMQTTPublisherCustomConnectionAndInterval(t *testing.T) {
	oldFactory := newMQTTClient
	oldLogger := log.Logger
	client := &sinkMQTTClient{}
	writer := repeatedSignalWriter{writes: make(chan struct{}, 2)}
	log.Logger = zerolog.New(writer)
	newMQTTClient = func(options *mqtt.ClientOptions) mqtt.Client {
		client.options = options
		return client
	}
	defer func() {
		newMQTTClient = oldFactory
		log.Logger = oldLogger
	}()

	measurements := MQTT(config.MQTTPublisher{
		BrokerUrl: "tcp://custom:1884", ClientID: "publisher", Username: "user", Password: "pass",
		TopicPrefix: "sensors", MinimumInterval: time.Hour,
	})
	if client.options.ClientID != "publisher" || client.options.Servers[0].String() != "tcp://custom:1884" ||
		client.options.WillEnabled {
		t.Errorf("unexpected custom MQTT options: %#v", client.options)
	}
	m := parser.Measurement{CommonData: parser.CommonData{Mac: "AA:BB"}}
	measurements <- m
	measurements <- m
	for range 2 {
		select {
		case <-writer.writes:
		case <-time.After(time.Second):
			t.Fatal("publisher did not process both rate-limited measurements")
		}
	}
	client.mu.Lock()
	if len(client.messages) != 1 {
		t.Errorf("published %d messages, want one rate-limited measurement", len(client.messages))
	}
	client.mu.Unlock()
	close(measurements)
}

func TestMQTTPublisherSerializationAndConnectionErrors(t *testing.T) {
	oldFactory := newMQTTClient
	oldMarshal, oldLogger := marshalJSON, log.Logger
	defer func() {
		newMQTTClient = oldFactory
		marshalJSON, log.Logger = oldMarshal, oldLogger
	}()

	writer := repeatedSignalWriter{writes: make(chan struct{}, 2)}
	log.Logger = zerolog.New(writer)
	client := &sinkMQTTClient{connectError: errors.New("connection failed")}
	newMQTTClient = func(*mqtt.ClientOptions) mqtt.Client { return client }
	marshalJSON = func(any) ([]byte, error) { return nil, errors.New("marshal failed") }
	measurements := MQTT(config.MQTTPublisher{})
	measurements <- parser.Measurement{}
	for range 3 {
		select {
		case <-writer.writes:
		case <-time.After(time.Second):
			t.Fatal("MQTT publisher did not log connection and serialization errors")
		}
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.messages) != 0 {
		t.Errorf("publisher sent invalid measurement: %v", client.messages)
	}
	close(measurements)
}
