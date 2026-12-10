package mqtt

import (
	"fmt"
	"log/slog"
	"time"

	MQTT "github.com/eclipse/paho.mqtt.golang"
)

type MQTTClient struct {
	client MQTT.Client

	availabilityTopic string
	onlinePayload     []byte
}

func New(o *MQTT.ClientOptions) *MQTTClient {
	m := &MQTTClient{}

	o.OnConnect = func(c MQTT.Client) {
		slog.Info("mqtt connected")

		if m.availabilityTopic != "" && len(m.onlinePayload) > 0 {
			token := c.Publish(m.availabilityTopic, 1, true, m.onlinePayload)
			if !token.WaitTimeout(5 * time.Second) {
				slog.Warn("mqtt availability publish timeout", "topic", m.availabilityTopic)
				return
			}
			if err := token.Error(); err != nil {
				slog.Warn("mqtt availability publish failed", "topic", m.availabilityTopic, "err", err)
			}
		}
	}

	o.OnConnectionLost = func(c MQTT.Client, err error) {
		slog.Warn("mqtt connection lost", "err", err)
	}

	o.OnReconnecting = func(c MQTT.Client, co *MQTT.ClientOptions) {
		slog.Info("mqtt reconnecting to", "servers", co.Servers)
	}

	m.client = MQTT.NewClient(o)
	return m
}

func (m *MQTTClient) SetAvailability(topic string, onlinePayload []byte) {
	m.availabilityTopic = topic
	m.onlinePayload = onlinePayload
}

func (m *MQTTClient) Connect(timeout time.Duration) error {
	token := m.client.Connect()
	if !token.WaitTimeout(timeout) {
		return fmt.Errorf("mqtt connect timeout after %s", timeout)
	}
	return token.Error()
}

func (m *MQTTClient) Publish(topic string, qos byte, retain bool, payload []byte) error {
	token := m.client.Publish(topic, qos, retain, payload)
	if !token.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("mqtt publish timeout (topic=%s)", topic)
	}
	return token.Error()
}

func (m *MQTTClient) Subscribe(topic string, qos byte, handler func(topic string, payload []byte)) error {
	token := m.client.Subscribe(topic, qos, func(c MQTT.Client, msg MQTT.Message) {
		if handler != nil {
			handler(msg.Topic(), msg.Payload())
		}
	})

	if !token.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("mqtt subscribe timeout (topic=%s)", topic)
	}

	return token.Error()
}

func (m *MQTTClient) Close() {
	m.client.Disconnect(250)
	slog.Info("mqtt disconnected")
}
