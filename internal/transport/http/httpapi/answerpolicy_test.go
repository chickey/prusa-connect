package httpapi

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/authz"
)

// flushingBeforeWriting is a handler that sends its header with Flush, which
// the writer underneath does without calling WriteHeader on a wrapper.
// It writes nothing after the flush, so only the fill on Flush can give the
// answer its policy.
var flushingBeforeWriting = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.(http.Flusher).Flush()
})

// writingNothing is a handler that returns without Write, WriteHeader or
// Flush, so net/http sends its empty 200 after the router has returned.
var writingNothing = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

// TestAnAnswerWithNoPolicyOfItsOwnIsSentInert is rule 10 of ADR-20261201-ptp
// through the whole server: an API answer, a problem document, the contract,
// a handler that flushes first, and a file of a module's bundle.
func TestAnAnswerWithNoPolicyOfItsOwnIsSentInert(t *testing.T) {
	t.Parallel()

	handler := serverWithMounts(t,
		Mount{Pattern: "/p/flush", Handler: flushingBeforeWriting, Reason: "a handler that flushes first"},
		Mount{Pattern: "/p/empty", Handler: writingNothing, Reason: "a handler that writes nothing"},
		Mount{Pattern: "/p/text", Handler: mountedText("text"), Reason: "a plain answer"},
	).Handler()

	for _, path := range []string{"/api/v1/nothing-here", specJSONPath, "/p/flush", "/p/empty", "/p/text"} {
		rec := call(t, handler, http.MethodGet, path, "")

		require.Equalf(t, inertPolicy, rec.Header().Get("Content-Security-Policy"), "%s", path)
		require.Emptyf(t, rec.Header().Values("Content-Security-Policy-Report-Only"), "%s", path)
	}

	server := assetPlanner(t, "user:operator", authz.ActionViewResource)
	file := ask(t, server, http.MethodGet, "/api/v1/modules/"+moduleNamespace+"/ui/index.js", "")

	require.Equal(t, http.StatusOK, file.Code)
	require.Equal(t, inertPolicy, file.Header().Get("Content-Security-Policy"))
}

// TestAPreflightAndARefusedMethodAreSentInertToo holds that the policy is the
// first middleware, so an answer given before the router is reached has it.
func TestAPreflightAndARefusedMethodAreSentInertToo(t *testing.T) {
	t.Parallel()

	handler := serverWithMounts(t).Handler()

	rec := call(t, handler, http.MethodOptions, "/api/v1/nothing-here", "")
	require.Equal(t, inertPolicy, rec.Header().Get("Content-Security-Policy"))

	rec = call(t, handler, http.MethodPost, specJSONPath, "")
	require.Equal(t, inertPolicy, rec.Header().Get("Content-Security-Policy"))
}

// TestAPolicyOfItsOwnIsKept holds that the default never replaces a policy a
// handler chose, and never adds an enforced one beside a report-only one.
func TestAPolicyOfItsOwnIsKept(t *testing.T) {
	t.Parallel()

	own := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		_, _ = w.Write([]byte("own"))
	})
	reportOnly := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy-Report-Only", "default-src 'self'")
		_, _ = w.Write([]byte("report"))
	})
	handler := serverWithMounts(t,
		Mount{Pattern: "/p/own", Handler: own, Reason: "a page with a policy"},
		Mount{Pattern: "/p/report", Handler: reportOnly, Reason: "a page with a report-only policy"},
	).Handler()

	rec := call(t, handler, http.MethodGet, "/p/own", "")
	require.Equal(t, []string{"default-src 'self'"}, rec.Header().Values("Content-Security-Policy"))

	rec = call(t, handler, http.MethodGet, "/p/report", "")
	require.Empty(t, rec.Header().Values("Content-Security-Policy"))
	require.Equal(t, []string{"default-src 'self'"}, rec.Header().Values("Content-Security-Policy-Report-Only"))
}

type hijackableRecorder struct {
	*httptest.ResponseRecorder

	hijacked bool
}

func (h *hijackableRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hijacked = true

	return nil, nil, nil
}

func TestTheDefaultPolicyWriterForwardsHijackFlushAndUnwrap(t *testing.T) {
	t.Parallel()

	under := &hijackableRecorder{ResponseRecorder: httptest.NewRecorder()}
	writer := &defaultPolicyWriter{ResponseWriter: under}

	_, _, err := writer.Hijack()
	require.NoError(t, err)
	require.True(t, under.hijacked)
	require.Same(t, http.ResponseWriter(under), writer.Unwrap())

	writer.Flush()
	require.True(t, under.Flushed)
	require.Equal(t, inertPolicy, under.Header().Get("Content-Security-Policy"))

	bare := &defaultPolicyWriter{ResponseWriter: httptest.NewRecorder()}
	_, _, err = bare.Hijack()
	require.ErrorIs(t, err, ErrNotHijackable)
}

// A 1xx status is followed by the real answer, so it leaves the header open.
// A 101 is the answer.
func TestTheDefaultPolicyWaitsForTheFinalStatus(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	writer := &defaultPolicyWriter{ResponseWriter: rec}

	writer.WriteHeader(http.StatusEarlyHints)
	require.Empty(t, rec.Header().Values("Content-Security-Policy"))

	writer.WriteHeader(http.StatusOK)
	require.Equal(t, inertPolicy, rec.Header().Get("Content-Security-Policy"))

	switching := httptest.NewRecorder()
	(&defaultPolicyWriter{ResponseWriter: switching}).WriteHeader(http.StatusSwitchingProtocols)
	require.Equal(t, inertPolicy, switching.Header().Get("Content-Security-Policy"))
}

func TestAnAnswerOf304IsFilledLikeAnyOther(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	(&defaultPolicyWriter{ResponseWriter: rec}).WriteHeader(http.StatusNotModified)

	require.Equal(t, inertPolicy, rec.Header().Get("Content-Security-Policy"))
}
