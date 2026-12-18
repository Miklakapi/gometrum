package main

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Miklakapi/gometrum/v2/internal/agent"
	"github.com/Miklakapi/gometrum/v2/internal/buttons"
	"github.com/Miklakapi/gometrum/v2/internal/cli"
	"github.com/Miklakapi/gometrum/v2/internal/config"
	"github.com/Miklakapi/gometrum/v2/internal/logger"
	"github.com/Miklakapi/gometrum/v2/internal/mqtt"
	"github.com/Miklakapi/gometrum/v2/internal/sensors"
	"github.com/Miklakapi/gometrum/v2/internal/service"
	"github.com/Miklakapi/gometrum/v2/internal/version"
	"github.com/Miklakapi/lokislog"

	MQTT "github.com/eclipse/paho.mqtt.golang"
)

func main() {
	logger.SetupBootstrap("warn")

	appCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	flags, err := cli.ParseFlags()
	if err != nil {
		printErrorAndExit(err, 2)
	}

	switch {
	case flags.GenerateConfig:
		if flags.ConfigPath == "" {
			fmt.Print(config.ExampleYAML)
			return
		}

		if err = config.SaveExample(flags.ConfigPath); err != nil {
			printErrorAndExit(err, 1)
		}
		return
	case flags.GenerateService:
		if strings.TrimSpace(flags.ServicePath) == "" {
			fmt.Print(service.ExampleService)
			return
		}
		if err := service.SaveExample(flags.ServicePath); err != nil {
			printErrorAndExit(err, 1)
		}
		return
	case flags.Validate:
		if _, err = config.LoadAndValidate(flags.ConfigPath); err != nil {
			printErrorAndExit(err, 1)
		}
		return
	case flags.Version:
		fmt.Println(version.VersionString())
		return
	}

	cfg, err := config.LoadAndValidate(flags.ConfigPath)
	if err != nil {
		slog.Error("failed to load configuration", "err", err)
		os.Exit(1)
	}

	os.Exit(start(appCtx, flags, cfg))
}

// start runs the agent until the context ends, and returns the exit code.
func start(appCtx context.Context, flags cli.CLI, cfg config.Config) int {
	closeLogging := setupLogging(cfg)
	defer closeLogging()

	err := sensors.Prepare(&cfg)
	if err != nil {
		slog.Error("failed to load sensors configuration", "err", err)
		return 1
	}

	sens, err := sensors.Build(cfg)
	if err != nil {
		slog.Error("failed to create sensors from configuration", "err", err)
		return 1
	}

	btns, err := buttons.Build(cfg)
	if err != nil {
		slog.Error("failed to create sensors from configuration", "err", err)
		return 1
	}

	s := agent.Settings{
		DiscoveryPrefix: cfg.MQTT.DiscoveryPrefix,
		StatePrefix:     cfg.MQTT.StatePrefix,
		DeviceId:        cfg.Agent.DeviceID,
		DeviceName:      cfg.Agent.DeviceName,
		Manufacturer:    cfg.Agent.Manufacturer,
		Model:           cfg.Agent.Model,
		Once:            flags.Once,
	}

	var pub mqtt.Publisher
	if flags.DryRun {
		pub = mqtt.NewDryRun()
	} else {
		o := MQTT.NewClientOptions()

		addr := net.JoinHostPort(cfg.MQTT.Host, strconv.Itoa(cfg.MQTT.Port))
		o.AddBroker("tcp://" + addr)

		o.SetClientID(cfg.MQTT.ClientID)
		o.SetUsername(cfg.MQTT.Username)
		o.SetPassword(cfg.MQTT.Password)

		o.SetCleanSession(true)
		o.SetAutoReconnect(true)
		o.SetConnectRetry(true)

		o.SetConnectTimeout(10 * time.Second)
		o.SetKeepAlive(30 * time.Second)
		o.SetPingTimeout(10 * time.Second)

		availabilityTopic := cfg.MQTT.StatePrefix + "/" + cfg.Agent.DeviceID + "/availability"

		o.SetWill(availabilityTopic, "offline", 1, true)

		pub = mqtt.New(o)
	}

	a, err := agent.New(s, sens, btns, pub)
	if err != nil {
		slog.Error("failed to initialize agent", "err", err)
		return 1
	}

	if flags.Purge {
		if err := a.Purge(); err != nil {
			slog.Error("purge failed", "err", err)
			return 1
		}
		slog.Info("purge completed")
		return 0
	}

	slog.Info("started", "version", version.VersionString())

	if err = a.Run(appCtx); err != nil {
		slog.Error("agent stopped with error", "err", err)
		return 1
	}

	return 0
}

// The returned function sends the logs that still wait for Loki.
func setupLogging(cfg config.Config) (closeLogging func()) {
	closeLogging = func() {}

	var loki *lokislog.Handler
	var lokiErr error
	if cfg.Log.Loki != nil {
		level, _ := logger.ParseLevel(cfg.Log.Level)

		// Tells the hosts apart, as they are named in Home Assistant.
		settings := *cfg.Log.Loki
		settings.Labels = map[string]string{"device_id": cfg.Agent.DeviceID}
		maps.Copy(settings.Labels, cfg.Log.Loki.Labels)

		loki, lokiErr = lokislog.New(settings, "gometrum", level)
	}

	if loki != nil {
		logger.Setup(cfg.Log.Level, loki)
		closeLogging = loki.Close
	} else {
		logger.Setup(cfg.Log.Level)
	}

	if lokiErr != nil {
		slog.Error("logs are not sent to Loki", "err", lokiErr)
	}

	return closeLogging
}

func printErrorAndExit(err error, code int) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(code)
}
