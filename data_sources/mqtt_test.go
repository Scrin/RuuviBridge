package data_sources

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/parser"
	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type completedMQTTToken struct {
	err error
}

func (t completedMQTTToken) Wait() bool                       { return true }
func (t completedMQTTToken) WaitTimeout(_ time.Duration) bool { return true }
func (t completedMQTTToken) Done() <-chan struct{}            { ch := make(chan struct{}); close(ch); return ch }
func (t completedMQTTToken) Error() error                     { return t.err }

type fakeMQTTMessage struct {
	topic   string
	payload []byte
}

func (m fakeMQTTMessage) Duplicate() bool   { return false }
func (m fakeMQTTMessage) Qos() byte         { return 0 }
func (m fakeMQTTMessage) Retained() bool    { return false }
func (m fakeMQTTMessage) Topic() string     { return m.topic }
func (m fakeMQTTMessage) MessageID() uint16 { return 0 }
func (m fakeMQTTMessage) Payload() []byte   { return m.payload }
func (m fakeMQTTMessage) Ack()              {}

type listenerMQTTClient struct {
	mqtt.Client
	mu             sync.Mutex
	published      []string
	callback       mqtt.MessageHandler
	disconnected   chan struct{}
	connectError   error
	subscribeError error
}

func (c *listenerMQTTClient) Connect() mqtt.Token {
	return completedMQTTToken{err: c.connectError}
}
func (c *listenerMQTTClient) Subscribe(_ string, _ byte, callback mqtt.MessageHandler) mqtt.Token {
	c.callback = callback
	callback(c, fakeMQTTMessage{topic: "ruuvi/aa:bb", payload: []byte("{")})
	callback(c, fakeMQTTMessage{topic: "ruuvi/aa:bb", payload: []byte(`{"rssi":-42,"ts":123,"data":"bad"}`)})
	callback(c, fakeMQTTMessage{topic: "ruuvi/aa:bb", payload: []byte(`{"rssi":-42,"ts":123,"data":"` + validFormat3 + `"}`)})
	return completedMQTTToken{err: c.subscribeError}
}
func (c *listenerMQTTClient) Publish(topic string, _ byte, _ bool, payload interface{}) mqtt.Token {
	c.mu.Lock()
	c.published = append(c.published, topic+":"+payloadString(payload))
	c.mu.Unlock()
	return completedMQTTToken{}
}
func (c *listenerMQTTClient) Disconnect(uint) {
	close(c.disconnected)
}

func payloadString(payload interface{}) string {
	switch value := payload.(type) {
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return ""
	}
}

func TestStartMQTTListener(t *testing.T) {
	oldFactory := newMQTTClient
	client := &listenerMQTTClient{disconnected: make(chan struct{})}
	newMQTTClient = func(*mqtt.ClientOptions) mqtt.Client { return client }
	defer func() { newMQTTClient = oldFactory }()

	measurements := make(chan parser.Measurement, 1)
	stop := StartMQTTListener(config.MQTTListener{
		TopicPrefix:       "ruuvi",
		LWTTopic:          "status",
		LWTOfflinePayload: "",
		LWTOnlinePayload:  "",
	}, measurements)
	measurement := <-measurements
	if measurement.Mac != "AA:BB" || measurement.Rssi == nil || *measurement.Rssi != -42 ||
		measurement.Timestamp == nil || *measurement.Timestamp != 123 {
		t.Errorf("unexpected MQTT measurement: %#v", measurement)
	}
	if len(client.published) != 1 || client.published[0] != `status:{"state":"online"}` {
		t.Errorf("online status publishes = %v", client.published)
	}
	stop <- true
	<-client.disconnected
}

func TestStartMQTTListenerCustomSettings(t *testing.T) {
	oldFactory := newMQTTClient
	client := &listenerMQTTClient{disconnected: make(chan struct{})}
	newMQTTClient = func(*mqtt.ClientOptions) mqtt.Client { return client }
	defer func() { newMQTTClient = oldFactory }()

	measurements := make(chan parser.Measurement, 1)
	stop := StartMQTTListener(config.MQTTListener{
		BrokerUrl:         "tcp://broker:1884",
		ClientID:          "custom-client",
		TopicPrefix:       "sensors",
		Username:          "user",
		Password:          "pass",
		LWTTopic:          "status",
		LWTOfflinePayload: "offline",
		LWTOnlinePayload:  "online",
	}, measurements)
	<-measurements
	client.mu.Lock()
	published := append([]string(nil), client.published...)
	client.mu.Unlock()
	if len(published) != 1 || published[0] != "status:online" {
		t.Errorf("custom status publishes = %v", published)
	}
	stop <- true
	<-client.disconnected
}

func TestStartMQTTListenerFatalPaths(t *testing.T) {
	for _, scenario := range []string{"connect", "subscribe"} {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=TestStartMQTTListenerFatalChild")
			cmd.Env = append(os.Environ(), "RUUVIBRIDGE_MQTT_FATAL="+scenario)
			output, err := cmd.CombinedOutput()
			want := map[string]string{
				"connect":   "Failed to connect to MQTT",
				"subscribe": "Failed to subscribe to MQTT topic",
			}[scenario]
			if err == nil || !strings.Contains(string(output), want) {
				t.Fatalf("scenario %s did not terminate with an MQTT error: %v\n%s", scenario, err, output)
			}
		})
	}
}

func TestStartMQTTListenerFatalChild(t *testing.T) {
	var client *listenerMQTTClient
	switch os.Getenv("RUUVIBRIDGE_MQTT_FATAL") {
	case "connect":
		client = &listenerMQTTClient{connectError: errors.New("connection failed")}
	case "subscribe":
		client = &listenerMQTTClient{subscribeError: errors.New("subscription failed")}
	default:
		return
	}
	newMQTTClient = func(*mqtt.ClientOptions) mqtt.Client { return client }
	StartMQTTListener(config.MQTTListener{}, make(chan parser.Measurement, 1))
}
