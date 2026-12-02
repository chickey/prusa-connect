package connectorapi

// Profiler is the half of a driver that ships capability profiles as raw JSON.
//
// A driver in its own module cannot import internal/printer/profile, so it
// cannot implement the core-internal profiled interface that returns
// profile.Registry. This interface lets such a driver supply its profiles as
// raw JSON bytes: the host loads them with profile.Load and builds the resolver
// the same way.
//
// A driver that implements both this interface and the core-internal profiled
// interface (by being inside the core module) may return either. The
// core-internal form takes precedence when both are present.
//
// The returned bytes must be a valid profiles.json (schema 1). An error or an
// invalid file is treated as a missing file, not as an empty registry: the host
// logs the error and falls back to the driver's baseline alone.
type Profiler interface {
	// ProfileData returns the driver's capability profiles as a JSON document.
	// It is called once at startup, before any device connects.
	ProfileData() ([]byte, error)
}
