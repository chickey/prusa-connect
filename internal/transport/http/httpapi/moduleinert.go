package httpapi

import (
	"net/http"

	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
)

// inertModuleAnswers makes every answer of a module a thing a browser cannot
// run on this origin. It wraps what a module's handler writes, so the headers
// are set after the module's own have been written and a module cannot weaken
// them.
//
// An answer gets nosniff and inertPolicy. The policy makes an answer that is
// rendered as a document, such as HTML or SVG, a sandboxed document with no
// script and no reach into the session. Scripts carry it too: a frame opened
// on a script answer is a same-origin document whatever nosniff says, and its
// window can fetch from any origin. A script a page of the app loads with
// `import` or a script element runs under the policy of that page, and the
// policy of the script's own response does not apply to it.
//
// A browser that fetches a service worker script sends the Service-Worker
// request header. The request is refused before the module runs, so no module
// address becomes the script of a worker that controls the app.
// Service-Worker-Allowed, which widens a worker's scope, stays out of every
// answer because the response-header allowlist drops it.
func inertModuleAnswers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Service-Worker") != "" {
			writeProblem(w, r, httpfault.ModuleServiceWorkerRefused(r.URL.Path))

			return
		}

		next.ServeHTTP(&inertWriter{ResponseWriter: w}, r)
	})
}

// inertWriter sets the headers on the first write of a header or a body.
type inertWriter struct {
	http.ResponseWriter

	sealed bool
}

func (w *inertWriter) seal() {
	if w.sealed {
		return
	}

	w.sealed = true

	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	// A 304 carries the policy too. A browser updates the headers of the
	// answer it stored from a 304, so a document it cached without the policy
	// takes it.
	header.Set("Content-Security-Policy", inertPolicy)
}

func (w *inertWriter) WriteHeader(status int) {
	// A 1xx answer is informational and leaves the header open for the final one.
	if status >= http.StatusOK || status == http.StatusSwitchingProtocols {
		w.seal()
	}

	w.ResponseWriter.WriteHeader(status)
}

func (w *inertWriter) Write(b []byte) (int, error) {
	w.seal()

	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the connection. A staged module
// route moves its read and write deadlines through it (requestOf in
// internal/app/resourcehost/modules.go).
func (w *inertWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush seals the headers first. http.ResponseController looks for Flush on
// this writer before it unwraps, so without this a flush would send the
// module's headers unsealed.
func (w *inertWriter) Flush() {
	w.seal()

	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
