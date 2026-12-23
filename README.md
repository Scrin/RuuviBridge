# RuuviBridge

RuuviBridge is designed to act as a "data bridge" between various sources and consumers of data. Original design goal is to work as a drop-in replacement for [RuuviCollector](https://github.com/Scrin/RuuviCollector) for users who have a [Ruuvi Gateway](https://ruuvi.com/gateway/) or use [ruuvi-go-gateway](https://github.com/Scrin/ruuvi-go-gateway).

### Features

Supports following sources (sources of Ruuvi data):

- MQTT (in Ruuvi Gateway format)
- Ruuvi Gateway by polling the /history http-api endpoint
- HTTP POST (in Ruuvi Gateway format, the custom http server setting)

Supports following sinks (things that use the data):

- InfluxDB 1.8 and 2.x
- InfluxDB v3
- Prometheus
- MQTT (including Home Assistant MQTT discovery for automatic configuration)

Supports following Ruuvi [Data Formats](https://github.com/ruuvi/ruuvi-sensor-protocols):

- Data Format 3: "RAW v1" (eg. older RuuviTag firmware)
- Data Format 5: "RAW v2" (eg. current RuuviTag firmware)
- Data Format 6: Bluetooth 4 compatible version of format E1
- Data Format E1: "Extended v1" (eg. Ruuvi Air)

Supports following data from the device (depending on hardware revision and firmware):

- Temperature (Celsius)
- Relative humidity (0-100%)
- Air pressure (Pascal)
- Acceleration for X, Y and Z axes (g)
- Battery voltage (Volts)
- TX power (dBm)
- RSSI (Signal strength _at the receiver_, dBm)
- Movement counter (Running counter incremented each time a motion detection interrupt is received)
- Measurement sequence number (Running counter incremented each time a new measurement is taken on the device)
- PM 1.0/2.5/4.0/10.0 (µg/m³)
- Carbon dioxide (ppm)
- VOC index (unitless)
- NOx index (unitless)
- Illuminance (lux)
- Sound levels (undocumented and currently not available on commercially available hardware revisions)

Ability to calculate following values in addition to the raw data (the accuracy of these values are approximations):

- Total acceleration (g)
- Absolute humidity (g/m³)
- Dew point (Celsius)
- Equilibrium vapor pressure (Pascal)
- Air density (Accounts for humidity in the air, kg/m³)
- Acceleration angle from X, Y and Z axes (Degrees)
- Air quality index (0-100)

### Configuration

Check [config.sample.yml](./config.sample.yml) for a sample config. By default the bridge assumes to find a file called `config.yml` in the current working directory, but that can be overridden with `-config /path/to/config.yml` command line flag.

By default RuuviBridge parses the config in a flexible way, ignoring all unknown fields. This can be changed with `-strict-config` command line flag, which will make RuuviBridge throw errors if there are unknown entries in the config. Do note that this only validates whether the config has a valid structure with right keys (ie. no typos in the keys), it does not validate whether the config makes sense as such.

### Tests

Run the test suite with statement coverage using `go test ./... -coverprofile=coverage.out`. CI runs on pushes and pull requests and requires 100% statement coverage across all packages. Docker images are published only on pushes to `master` and on releases.

The Go module and import paths retain the upstream `github.com/Scrin/RuuviBridge` name in forks; builds use the checked-out source.

### Installation

The Docker workflows publish to `ghcr.io/<owner>/<repository>`, using lowercase repository names. To use the provided [compose file](./docker-compose.yml), set `RUUVIBRIDGE_IMAGE` to the image published by your repository:

```sh
RUUVIBRIDGE_IMAGE='ghcr.io/<owner>/<repository>:latest' docker compose up -d
```

Replace `<owner>` and `<repository>` with your lowercase GitHub owner and repository names. Without Docker you can download prebuilt binaries from the [releases](../../releases) page. For production use it's recommended to set up as a service.

### Home Assistant MQTT discovery

Home Assistant allows automatic configuration of MQTT entities using [MQTT Discovery](https://www.home-assistant.io/docs/mqtt/discovery/). To enable RuuviBridge to automatically configure all of your Ruuvi devices to Home Assistant for you, all you need to do (assuming default configuration) is to set `homeassistant_discovery_prefix` in the config under `mqtt_publisher`. In default Home Assistant configuration this should be simply `homeassistant`.

After setting this configuration, it should be a matter of seconds before your Ruuvi devices should appear as devices in Home Assistant for reporting all available measurements, with properly set names, units, icons and other attributes.
