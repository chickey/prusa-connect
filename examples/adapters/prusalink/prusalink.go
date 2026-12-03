// Package prusalink is the driver for Prusa MK3S and MK2.5S printers running
// PrusaLink on a Raspberry Pi Zero W. It is outbound: the host dials the
// address in the endpoint list, asks the printer what it is, and polls its
// state on a configurable interval.
//
// The PrusaLink firmware exposes a REST API over HTTP. All endpoints are on
// the printer's local address:
//
//   - Identity: GET /api/v1/info, GET /api/version
//   - Status:   GET /api/v1/status (polled on every interval)
//   - Job:      GET /api/v1/job (polled alongside status)
//   - Pause:    PUT /api/v1/job/{id}/pause
//   - Resume:   PUT /api/v1/job/{id}/resume
//   - Stop:     DELETE /api/v1/job/{id}
//
// # Authentication
//
// Two methods are supported:
//
//   - X-Api-Key (recommended): set auth_type "api_key" and api_key in config.
//   - HTTP Digest (older firmware): set auth_type "digest" and password.
//     The username for Digest is always "maker".
//
// Never commit credentials. Write them into the config file on the
// deployment machine and do not check that file in.
//
// # What is not implemented
//
// Print start (file upload and print trigger) is not implemented. PrusaLink
// requires a multipart upload to /api/v1/files/usb/ followed by a separate
// print trigger, and the connection over a Raspberry Pi Zero W's Wi-Fi is
// slow. File management is better done through Prusa Connect's storage
// layer. This driver is for observing and controlling a print that was
// started at the machine or through another path.
//
// Temperature and G-code commands are sent via POST /api/v1/printer/gcode.
// Set-nozzle-temperature (M104), set-bed-temperature (M140), home (G28),
// disable-steppers (M84), set-speed (M220) and set-flow (M221) are all
// supported through that endpoint.
package prusalink

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// Type is the value of a connector's `type` in configuration that selects
// this driver.
const Type connectorapi.TypeName = "prusalink"

const (
	// DefaultTimeout bounds one HTTP request to the printer.
	DefaultTimeout = 10 * time.Second

	// listingTimeout bounds a directory-listing request. SD cards with many files
	// can take 15 s or more for the printer to enumerate, so we give it more room
	// than a plain API call.
	listingTimeout = 30 * time.Second

	// DefaultPollInterval is how often the driver fetches the printer's state
	// when no interval is set in config.
	DefaultPollInterval = 2 * time.Second

	// maxResponseBytes caps one HTTP response body read.
	maxResponseBytes = 1 << 20

	// patchBacklog bounds patches waiting for the host to consume.
	patchBacklog = 32
)

// The endpoint options this dialect reads.
const (
	optionModel  = "model"
	optionVendor = "vendor"

	// optionAPIKey is a per-endpoint X-Api-Key credential that overrides the
	// connector-level api_key in Config. Each printer has its own key, so set
	// auth_type and api_key in the connector's config block only when every
	// printer it manages shares one key (unusual). The common case is to leave
	// api_key blank in the connector config and set api_key in each endpoint's
	// options map so that credentials stay per-printer.
	optionAPIKey = "api_key"

	// optionPassword is the per-endpoint Maker password for HTTP Digest auth.
	optionPassword = "password"

	// defaultVendor is the vendor written when the config names none.
	defaultVendor = "Prusa Research"
)

//nolint:gochecknoinits // registration happens before main; the host reaches it through a blank import.
func init() { connectorapi.Register(Type, doc(), New, dialect()) }

// dialect describes the machines of this driver to the UI that adds a
// connector. MK3S and MK2.5S are not in the core's profile set (which covers
// only Buddy-firmware printers), so they are declared here.
func dialect() connectorapi.Dialect {
	return connectorapi.Dialect{
		Brands: []string{"Prusa Research"},
		Needs:  connectorapi.NeedsAddress,
		Models: []connectorapi.DeviceModel{
			{Model: "MK3S", DisplayName: "Prusa MK3S / MK3S+", Vendor: defaultVendor},
			{Model: "MK2.5S", DisplayName: "Prusa MK2.5S", Vendor: defaultVendor},
			{Model: "PrusaLink", DisplayName: "PrusaLink Printer", Vendor: defaultVendor},
		},
		States: states(),
	}
}

// doc is what the published extension reference says about this driver.
func doc() extension.Doc {
	return extension.Doc{
		Summary: "A Prusa MK3S or MK2.5S printer reached through PrusaLink over HTTP.",
		Description: "The host dials the address in the endpoint list, reads the printer's " +
			"identity, and polls its state. It supports pause, resume, stop, " +
			"nozzle/bed temperature, home, disable steppers, speed and flow. " +
			"Print start (file upload) is not implemented. " +
			"Set auth_type to api_key or digest in the config block.",
		Version:   "0.1.0",
		Contract:  connectorapi.Contract,
		Stability: extension.StabilityExperimental,
		Options: []extension.Option{
			{
				Key:     "timeout",
				Type:    extension.OptionDuration,
				Default: DefaultTimeout.String(),
				Summary: "How long one HTTP request to the printer may take.",
			},
			{
				Key:     "poll_interval",
				Type:    extension.OptionDuration,
				Default: DefaultPollInterval.String(),
				Summary: "How often the driver fetches the printer state.",
			},
			{
				Key:     "auth_type",
				Type:    extension.OptionString,
				Default: "api_key",
				Summary: "Authentication method: api_key or digest.",
			},
			{
				Key: "api_key",
				Type: extension.OptionString,
				Summary: "X-Api-Key credential shared by every printer in this connector. " +
					"Set api_key on the endpoint instead to give each printer its own key (recommended for a fleet).",
			},
			{
				Key:     "password",
				Type:    extension.OptionString,
				Summary: "Maker password for HTTP Digest, shared by every printer in this connector. Set password on the endpoint for per-printer credentials.",
			},
		},
	}
}

// Config is what an operator writes under a connector's `config` block.
type Config struct {
	Timeout      string `json:"timeout,omitempty"`
	PollInterval string `json:"poll_interval,omitempty"`
	AuthType     string `json:"auth_type,omitempty"`
	APIKey       string `json:"api_key,omitempty"`
	Password     string `json:"password,omitempty"`
}

// Driver is the connectorapi.Outbound this package registers. It holds no
// per-device state: each device's state lives on the Session built for it.
type Driver struct {
	timeout      time.Duration
	pollInterval time.Duration
	transport    http.RoundTripper
}

var _ connectorapi.Outbound = (*Driver)(nil)

// New builds a Driver from its spec. It is the connectorapi.Factory for Type.
func New(spec connectorapi.Spec) (connectorapi.Driver, error) {
	var cfg Config
	if err := spec.DecodeConfig(&cfg); err != nil {
		return nil, InvalidConfig.New("the config block is not readable").Wrap(err)
	}

	timeout := DefaultTimeout
	if cfg.Timeout != "" {
		parsed, err := time.ParseDuration(cfg.Timeout)
		if err != nil {
			return nil, InvalidConfig.New("timeout is not a duration").
				With(fault.StringParam("key", "timeout")).Wrap(err)
		}
		if parsed <= 0 {
			return nil, InvalidConfig.New("timeout must be positive, and it is "+parsed.String()).
				With(fault.StringParam("key", "timeout"))
		}
		timeout = parsed
	}

	pollInterval := DefaultPollInterval
	if cfg.PollInterval != "" {
		parsed, err := time.ParseDuration(cfg.PollInterval)
		if err != nil {
			return nil, InvalidConfig.New("poll_interval is not a duration").
				With(fault.StringParam("key", "poll_interval")).Wrap(err)
		}
		if parsed <= 0 {
			return nil, InvalidConfig.New("poll_interval must be positive, and it is "+parsed.String()).
				With(fault.StringParam("key", "poll_interval"))
		}
		pollInterval = parsed
	}

	transport := buildTransport(cfg)

	return NewDriver(timeout, pollInterval, transport), nil
}

// buildTransport returns the HTTP transport to use for a given config.
func buildTransport(cfg Config) http.RoundTripper {
	base := http.DefaultTransport

	authType := strings.ToLower(strings.TrimSpace(cfg.AuthType))

	switch {
	case authType == "digest" || (authType == "" && cfg.Password != "" && cfg.APIKey == ""):
		return &digestTransport{base: base, username: "maker", password: cfg.Password}
	case cfg.APIKey != "":
		return &apiKeyTransport{base: base, key: cfg.APIKey}
	default:
		return base
	}
}

// NewDriver returns a driver with its parameters given directly, for a host
// that wires its own built-ins and for tests. Zero or negative values take
// the defaults.
func NewDriver(timeout, pollInterval time.Duration, transport http.RoundTripper) *Driver {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}
	if transport == nil {
		transport = http.DefaultTransport
	}

	return &Driver{
		timeout:      timeout,
		pollInterval: pollInterval,
		transport:    transport,
	}
}

// Baseline is what this driver's code can do, for any PrusaLink device.
//
// It is pure: it reads nothing and returns a fresh set each time, so a
// caller that edits what it was handed cannot change the next answer.
func (d *Driver) Baseline() connectorapi.Set {
	ak := connectorapi.ArgumentKey
	return connectorapi.Set{
		VerbSendStateInfo:   {Flag: true},
		VerbPausePrint:      {Flag: true},
		VerbResumePrint:     {Flag: true},
		VerbStopPrint:       {Flag: true},
		VerbSetNozzleTemp:   {Flag: true},
		VerbSetBedTemp:      {Flag: true},
		VerbDisableSteppers: {Flag: true},
		VerbHome:            {Flag: true},
		VerbSetSpeed:        {Flag: true},
		VerbSetFlow:         {Flag: true},
		VerbSetPrinterReady: {Flag: true},
		VerbSendInfo:        {Flag: true},
		VerbSendFileInfo:    {Flag: true},
		VerbFileUpload:      {Flag: true},
		VerbDeleteFile:      {Flag: true},
		VerbDeleteFolder:    {Flag: true},
		VerbStartPrint:      {Flag: true},
		connectorapi.ArgumentKey(VerbStartPrint, startPrintArgument): {
			Flag: true, Kind: connectorapi.KindString, Required: true, HasLimit: true, Limit: 1024,
		},

		ak(VerbSetNozzleTemp, "nozzle_temperature"): {
			Flag: true, Kind: connectorapi.KindInteger, Required: true,
			HasMin: true, Min: 0, HasLimit: true, Limit: 300,
			Unit: connectorapi.UnitCelsius,
		},
		ak(VerbSetBedTemp, "bed_temperature"): {
			Flag: true, Kind: connectorapi.KindInteger, Required: true,
			HasMin: true, Min: 0, HasLimit: true, Limit: 120,
			Unit: connectorapi.UnitCelsius,
		},
		ak(VerbHome, "axis"): {
			Flag: true, Kind: connectorapi.KindString,
			Supported: []string{"X", "Y", "Z"},
		},
		ak(VerbSetSpeed, "speed"): {
			Flag: true, Kind: connectorapi.KindInteger, Required: true,
			HasMin: true, Min: 20, HasLimit: true, Limit: 999,
			Unit: connectorapi.UnitPercent,
		},
		ak(VerbSetFlow, "flow"): {
			Flag: true, Kind: connectorapi.KindInteger, Required: true,
			HasMin: true, Min: 20, HasLimit: true, Limit: 999,
			Unit: connectorapi.UnitPercent,
		},
	}
}

// Connect performs the identity exchange and returns a session. profile is
// what the host offers. The driver and the device can only narrow it.
func (d *Driver) Connect(
	ctx context.Context, endpoint connectorapi.Endpoint, profile connectorapi.Set,
) (connectorapi.Session, error) {
	base := strings.TrimSuffix(strings.TrimSpace(endpoint.Address), "/")
	if base == "" {
		return nil, InvalidConfig.New("the endpoint names no address").
			With(fault.StringParam("key", "address"))
	}

	// Per-endpoint credentials override the connector-level transport. Each
	// printer has its own API key, so the most common deployment leaves the
	// connector config's api_key empty and fills in api_key (or password) on
	// each endpoint's options map instead.
	transport := d.endpointTransport(endpoint)

	identity, err := d.identify(ctx, base, endpoint, transport)
	if err != nil {
		return nil, err
	}

	resolved := d.Baseline().Intersect(profile)

	client := &http.Client{Transport: transport}

	return newSession(client, base, d.timeout, d.pollInterval, identity, resolved), nil
}

// endpointTransport returns the HTTP transport to use for one endpoint.
// Options on the endpoint override the connector-level transport so that each
// printer can carry its own credential without a separate connector instance.
func (d *Driver) endpointTransport(endpoint connectorapi.Endpoint) http.RoundTripper {
	if key := endpoint.Options[optionAPIKey]; key != "" {
		return &apiKeyTransport{base: http.DefaultTransport, key: key}
	}
	if pwd := endpoint.Options[optionPassword]; pwd != "" {
		return &digestTransport{base: http.DefaultTransport, username: "maker", password: pwd}
	}
	return d.transport
}

// identify fetches the printer's identity from /api/v1/info and /api/version.
func (d *Driver) identify(
	ctx context.Context, base string, endpoint connectorapi.Endpoint, transport http.RoundTripper,
) (connectorapi.Identity, error) {
	client := &http.Client{Transport: transport}

	info, err := getJSON[infoResponse](ctx, client, d.timeout, base+"/api/v1/info")
	if err != nil {
		return connectorapi.Identity{}, unreachable(base, "identity request to /api/v1/info failed").Wrap(err)
	}

	version, err := getJSON[versionResponse](ctx, client, d.timeout, base+"/api/version")
	if err != nil {
		return connectorapi.Identity{}, unreachable(base, "identity request to /api/version failed").Wrap(err)
	}

	model := endpoint.Options[optionModel]
	if model == "" {
		model = normalizeModel(info.Name)
	}

	vendor := endpoint.Options[optionVendor]
	if vendor == "" {
		vendor = defaultVendor
	}

	unitUID := "prusalink:" + base
	if info.Serial != "" {
		unitUID = "prusalink:serial:" + info.Serial
	}

	// Marlin-based PrusaLink reports the firmware version in "server"; fall
	// back to it when the "version" field is empty.
	fw := version.Version
	if fw == "" {
		fw = version.Server
	}

	return connectorapi.Identity{
		Vendor:   vendor,
		Model:    model,
		Firmware: connectorapi.NewFirmwareLabel(fw),
		Serial:   info.Serial,
		UnitUID:  unitUID,
	}, nil
}

// normalizeModel maps a printer name from /api/v1/info to one of the model
// rows declared in dialect(), so the UI shows the right label. If the name
// does not match a known model, it is returned as-is.
func normalizeModel(name string) string {
	upper := strings.ToUpper(strings.TrimSpace(name))

	switch {
	case strings.Contains(upper, "MK3S"):
		return "MK3S"
	case strings.Contains(upper, "MK2.5S"):
		return "MK2.5S"
	}

	if name != "" {
		return name
	}

	return "PrusaLink"
}

// unreachable builds a DeviceUnreachable fault naming the address.
func unreachable(address, message string) *fault.Fault {
	return DeviceUnreachable.New(message).With(fault.StringParam("address", address))
}

// getRaw fetches one endpoint and returns its body as raw bytes. A non-200
// response is an error. It is used for binary responses such as thumbnails.
func getRaw(ctx context.Context, client *http.Client, timeout time.Duration, url string) ([]byte, error) {
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("prusalink: build request for %s: %w", url, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("prusalink: GET %s: %w", url, err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("prusalink: GET %s: %s", url, resp.Status)
	}

	return io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
}

// getJSON fetches one endpoint, decodes its JSON response body into T, and
// returns the value. It is the common path for the two identity calls and the
// polling calls.
func getJSON[T any](ctx context.Context, client *http.Client, timeout time.Duration, url string) (T, error) {
	var zero T

	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, url, nil)
	if err != nil {
		return zero, fmt.Errorf("prusalink: build request for %s: %w", url, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return zero, fmt.Errorf("prusalink: GET %s: %w", url, err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return zero, fmt.Errorf("prusalink: GET %s: %s", url, resp.Status)
	}

	var result T
	if err = json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&result); err != nil {
		return zero, fmt.Errorf("prusalink: decode %s: %w", url, err)
	}

	return result, nil
}
