# Configuration

GoMetrum uses a **single explicit YAML configuration file**.

The configuration file fully defines:

- logging behavior,
- which sensors exist,
- how often they are collected,
- how data is published to Home Assistant.

No sensors are created unless explicitly defined.

## Configuration model

GoMetrum follows an **explicit configuration model**:

- sensors are enabled by presence,
- logging is fully defined in configuration,
- there are no global enable/disable switches,
- startup behavior is deterministic.

Commenting out a sensor block disables it.
Removing a sensor from the file removes the corresponding Home Assistant entity.

## Generate example configuration

Print an example configuration to stdout:

```bash
gometrum --generate-config
```

Write directly to a file:

```bash
gometrum --generate-config --config gometrum.yaml
```

The generated file contains all available configuration options
with inline comments.

## Configuration structure

At a high level, the configuration file consists of four sections:

- `log` - logging configuration
- `mqtt` - MQTT connection and discovery settings
- `agent` - device metadata used by Home Assistant
- `sensors` - sensor definitions and collection intervals
- `buttons` - button entities executing host commands

## Log section

The console always gets the logs, `log.loki` also sends them to Grafana Loki.

```yaml
log:
  level: info
  loki:
    url: https://loki.example/loki/api/v1/push
    basic_auth:
      username: gometrum
      password: secret
```

| Option | Description |
|---|---|
| `level` | `debug`, `info`, `warn` or `error`, default `info`. Applies to the console and to Loki. |
| `loki.url` | Push endpoint, `http` or `https`. Required. Redirects are not followed. |
| `loki.timeout` | Time to wait for Loki, default `3s`. |
| `loki.basic_auth` | `username` and `password`. |
| `loki.ca_file` | Certificate of a local CA. |
| `loki.insecure_skip_verify` | `true` accepts any TLS certificate. For testing only. |
| `loki.labels` | More labels. |

Each line has the labels `job=gometrum`, `host` and `device_id` (from `agent.device_id`).

Logs are sent in the background. A record that cannot be sent is not retried, the reason is in `journalctl`.

Version 2.0 replaced `log.sinks` with `log.loki`, and GoMetrum does not start with the old section.

## MQTT section

The `mqtt` section defines how GoMetrum connects to the MQTT broker
and publishes data.

Key fields:

- `host`, `port` - broker address
- `username`, `password` - optional authentication
- `client_id` - must be unique per running agent
- `discovery_prefix` - Home Assistant MQTT discovery prefix
- `state_prefix` - base topic for sensor state publishing
- `default_interval` - fallback interval for sensors without an explicit interval

## Agent section

The agent section defines device metadata as seen by Home Assistant.

Important fields:

- `device_id` - required, must be unique per host
- `device_name` - human-readable name
- `manufacturer`, `model` - Home Assistant metadata

## Sensors section

The `sensors` section defines which system metrics are collected.

Each sensor:

- exists only if present in the configuration,
- is identified by its key (e.g. cpu_usage, memory_usage),
- may define its own `interval`,
- may provide Home Assistant overrides under the `ha` key.

### Sensor activation model

Sensors are enabled strictly by presence.<br>
There are no global enable/disable switches.

- Commenting out a sensor disables it.
- Removing a sensor removes the corresponding Home Assistant entity.
- Startup behavior is deterministic.

`interval`

Each sensor may define an `interval` using Go duration format (e.g. `5s`, `30s`, `1m`, `5m`).

If a sensor does not define its own interval, it inherits `mqtt.default_interval`.

Intervals must be greater than zero.

Internally, sensors sharing the same interval are grouped
for efficient scheduling.

`name`

A sensor may optionally define a human-readable `name`.

If not provided, a default name is used.

`ha` **(Home Assistant overrides)**

The optional `ha` block allows overriding Home Assistant entity metadata.

Supported override fields include:

- `icon`
- `unit`
- `device_class`
- `state_class`

If not specified, sensible defaults are applied where applicable.

### Sensor-specific options

Some sensors expose additional configuration fields.

Example:

- `include_mounts` (for disk usage sensors)

Additional options are validated per sensor type.

### Validation rules

Configuration validation ensures:

- interval values are valid durations,
- sensor keys are recognized,
- required options (if any) are provided,
- sensor-specific constraints are respected.

Hardware availability is not validated at configuration time.

## Buttons section

The `buttons` section defines **Home Assistant button entities** that execute system commands on the host.

Each button:

- exists only if present in the configuration,
- is identified by its key (e.g. reboot, shutdown),
- executes a configured command when pressed in Home Assistant.

Buttons are enabled strictly by presence.\
There are no global enable/disable switches.

- Commenting out a button disables it.
- Removing a button removes the corresponding Home Assistant entity.
- Startup behavior is deterministic.

### Button fields

`name`

A button must define a human-readable `name`.\
This is the label shown in Home Assistant.

`command`

A button must define a `command` as an array of strings.

The first item is the executable name, remaining items are passed as arguments.

Example:

```yaml
command: ['sudo', 'reboot']
```

Commands are executed directly (without an implicit shell).\
If you need shell features (pipes, redirects, `&&`), invoke a shell explicitly:

```yaml
command: ['bash', '-lc', 'your command here']
```

`timeout`

Maximum allowed execution time for the command. Uses Go duration format (e.g. 500ms, 2s, 10s).\
If not specified, a sensible default is applied.

`ha` **(Home Assistant overrides)**

The optional `ha` block allows overriding Home Assistant button metadata.

Supported override fields include:

- `icon`

If not specified, sensible defaults are applied.

### Privileges

Commands run with the same privileges as the GoMetrum process.

If a command requires elevated permissions (e.g. sudo reboot), the host must be configured accordingly (for example, passwordless sudo for that command, or running the agent as root).

## Validate configuration

You can validate the configuration at any time:

```bash
gometrum --config gometrum.yaml --validate
```

Validation checks:

- YAML structure,
- required fields,
- sensor definitions,
- interval formats.

## File location

Common locations:

- local testing: ./gometrum.yaml

- production: /etc/gometrum.yaml
