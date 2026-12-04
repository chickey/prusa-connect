package httpapi

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
)

// inertByDefault sends every answer that a handler or a middleware of the
// router writes, and that carries no policy of its own, with inertPolicy. A
// browser that opens such an answer as a document, in a frame, a pop-up or a
// tab, then runs no script in it and loads nothing through it. Without it a
// module's code could open a same-origin answer in a pop-up and use the page
// it gets, which has no policy at all.
//
// net/http's own refusal of a request it cannot parse does not pass through
// it.
//
// An answer that sets Content-Security-Policy or its report-only form keeps it
// as it is, so the app's page, the reference page and a stored file are not
// changed. The rule does not follow the app's report-only switch: it is
// enforced in both modes.
//
// It belongs to the router of the main listener alone. The device and the
// metrics listeners are other origins.
func inertByDefault(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &defaultPolicyWriter{ResponseWriter: w}

		next.ServeHTTP(writer, r)

		// A handler that returns without writing leaves net/http to send an
		// empty 200 once this handler returns, and the header is still open.
		writer.fill()
	})
}

// defaultPolicyWriter fills in the default policy when the header of the
// answer is first sent.
//
// It forwards Flush, Hijack and Unwrap like statusWriter does. The event stream
// flushes every frame, a printer's websocket takes over the connection, and
// http.ResponseController reaches the real writer through Unwrap.
type defaultPolicyWriter struct {
	http.ResponseWriter

	filled bool
}

// fill sets the default policy once, on the header map the answer is about to
// send, unless the handler set a policy of its own.
func (w *defaultPolicyWriter) fill() {
	if w.filled {
		return
	}

	w.filled = true

	header := w.Header()
	if len(header.Values(policyHeader)) == 0 && len(header.Values(policyReportOnlyHeader)) == 0 {
		header.Set(policyHeader, inertPolicy)
	}
}

// WriteHeader fills the policy for the final status. An informational status
// other than 101 is followed by the real answer, whose headers are the ones
// that count, so it leaves the header open.
func (w *defaultPolicyWriter) WriteHeader(status int) {
	informational := status >= http.StatusContinue && status < http.StatusOK && status != http.StatusSwitchingProtocols
	if !informational {
		w.fill()
	}

	w.ResponseWriter.WriteHeader(status)
}

func (w *defaultPolicyWriter) Write(b []byte) (int, error) {
	w.fill()

	return w.ResponseWriter.Write(b)
}

// Flush fills the policy first. The writer underneath sends the header on a
// flush without calling WriteHeader on this wrapper, so a handler that flushes
// before it writes would send the answer bare.
func (w *defaultPolicyWriter) Flush() {
	w.fill()

	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Unwrap is what http.ResponseController follows to reach the real writer.
func (w *defaultPolicyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Hijack hands the connection to a handler that wants it. The handler writes
// its own response on it, so there is no header here to fill.
func (w *defaultPolicyWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, ErrNotHijackable
	}

	conn, buffered, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("hijack the connection: %w", err)
	}

	return conn, buffered, nil
}
