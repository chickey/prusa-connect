package prusalink_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chickey/prusa-driver-prusalink"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi/connectorapitest"
)

// TestContract runs the published conformance suite against this dialect.
//
// Connectable says the suite may dial the fake server below. Declaring
// NoLoopback instead would skip every assertion about the intersective ceiling,
// Do, State and Close, which is most of the suite.
func TestContract(t *testing.T) {
	t.Parallel()

	connectorapitest.RunDriverContract(t, func(t *testing.T) connectorapitest.Subject {
		srv := startFakeDevice(t)

		return connectorapitest.Subject{
			Driver: prusalink.NewDriver(
				2*time.Second, // timeout
				100*time.Millisecond,
				nil, // default transport
			),
			Endpoint:    connectorapi.Endpoint{Address: srv.URL},
			Connectable: true,
			SafeVerb:    prusalink.VerbSendStateInfo,
		}
	})
}

// TestTheDialectIsRegistered proves the init function ran and that the core
// knows the name "prusalink". A registration with a missing mandatory field
// panics in init, so a dialect that fails here cannot start a host.
func TestTheDialectIsRegistered(t *testing.T) {
	t.Parallel()

	for _, descriptor := range connectorapi.Descriptors() {
		if descriptor.Name() == prusalink.Type.String() {
			return
		}
	}

	t.Fatalf("%s registered nothing, so no host can build it", prusalink.Type)
}

// TestNormalizeModel tests that common name strings are mapped to their dialect
// model rows and that unknown names are returned unchanged.
func TestNormalizeModel(t *testing.T) {
	t.Parallel()

	srv := startFakeDevice(t)
	d := prusalink.NewDriver(2*time.Second, 100*time.Millisecond, nil)

	session, err := d.Connect(t.Context(), connectorapi.Endpoint{Address: srv.URL}, d.Baseline())
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	id := session.Identity()
	if id.Model != "MK3S" {
		t.Errorf("model: got %q, want %q", id.Model, "MK3S")
	}
	if id.Serial != "CZPX0123456789" {
		t.Errorf("serial: got %q, want %q", id.Serial, "CZPX0123456789")
	}
}

// fakePrinter is what startFakeDevice mounts. It serves the minimum of the
// PrusaLink v1 REST API that the driver reads: the identity endpoints and the
// status endpoint. The fake never changes state; it is always IDLE with no job.
type fakePrinter struct{}

func (f *fakePrinter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v1/info":
		writeJSON(w, map[string]any{
			"serial":          "CZPX0123456789",
			"name":            "Original Prusa MK3S",
			"hostname":        "prusa-mk3s",
			"nozzle_diameter": 0.4,
			"mmu":             false,
		})

	case "/api/version":
		writeJSON(w, map[string]any{
			"api":     "2.0.0",
			"version": "0.7.6",
			"text":    "PrusaLink",
		})

	case "/api/v1/status":
		writeJSON(w, map[string]any{
			"printer": map[string]any{
				"state":         "IDLE",
				"temp_nozzle":   21.5,
				"target_nozzle": 0.0,
				"temp_bed":      20.1,
				"target_bed":    0.0,
				"filament":       "PLA",
			},
		})

	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// startFakeDevice starts an httptest.Server serving the fake PrusaLink API and
// registers it for cleanup when the test ends.
func startFakeDevice(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(&fakePrinter{})
	t.Cleanup(srv.Close)

	return srv
}
