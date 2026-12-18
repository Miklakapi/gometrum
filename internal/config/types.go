package config

import (
	"time"

	"github.com/Miklakapi/lokislog"
)

type Config struct {
	Log     LogConfig               `yaml:"log"`
	MQTT    MQTTConfig              `yaml:"mqtt"`
	Agent   AgentConfig             `yaml:"agent"`
	Sensors map[string]SensorConfig `yaml:"sensors"`
	Buttons map[string]ButtonConfig `yaml:"buttons"`
}

type LogConfig struct {
	Level string           `yaml:"level"` // debug, info, warn or error. Default info.
	Loki  *lokislog.Config `yaml:"loki"`  // Missing means logs stay on the console.

	// Removed in 2.0. Read only to tell apart an old file, which would be silently ignored.
	Sinks any `yaml:"sinks"`
}

type MQTTConfig struct {
	Host            string        `yaml:"host"`
	Port            int           `yaml:"port"`
	Username        string        `yaml:"username"`
	Password        string        `yaml:"password"`
	ClientID        string        `yaml:"client_id"`
	DiscoveryPrefix string        `yaml:"discovery_prefix"`
	StatePrefix     string        `yaml:"state_prefix"`
	DefaultInterval time.Duration `yaml:"default_interval"`
}

type AgentConfig struct {
	DeviceID     string `yaml:"device_id"`
	DeviceName   string `yaml:"device_name"`
	Manufacturer string `yaml:"manufacturer"`
	Model        string `yaml:"model"`
}

type SensorConfig struct {
	Name          string          `yaml:"name"`
	Interval      time.Duration   `yaml:"interval"`
	IncludeMounts []string        `yaml:"include_mounts,omitempty"`
	HA            *HASensorConfig `yaml:"ha,omitempty"`
}

type HASensorConfig struct {
	Icon        string `yaml:"icon,omitempty"`
	Unit        string `yaml:"unit,omitempty"`
	DeviceClass string `yaml:"device_class,omitempty"`
	StateClass  string `yaml:"state_class,omitempty"`
}

type ButtonConfig struct {
	Name    string          `yaml:"name"`
	Command []string        `yaml:"command"`
	Timeout time.Duration   `yaml:"timeout"`
	HA      *HAButtonConfig `yaml:"ha,omitempty"`
}

type HAButtonConfig struct {
	Icon string `yaml:"icon,omitempty"`
}
