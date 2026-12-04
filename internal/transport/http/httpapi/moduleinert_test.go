package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
)

// answering is a module route that writes the given headers and a body.
func answering(headers map[string]string, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for name, value := range headers {
			w.Header().Set(name, value)
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	})
}

func farmAnswering(t *testing.T, mount string, handler http.Handler) *Server {
	t.Helper()

	instance, err := ref.Parse(moduleInstance)
	require.NoError(t, err)

	access := &fakeModuleAccess{
		who: "user:operator", instance: instance,
		actions: []authz.Action{authz.ActionViewResource, authz.ActionOperateResource},
	}

	return moduleServer(t,
		fakeModulePlane{namespace: moduleNamespace, instance: instance, handler: handler, mount: mount},
		access, "user:operator")
}

// TestAModuleAnswerThatABrowserCouldRenderAsADocumentIsInert holds the core to
// sending the inert policy and nosniff with every module answer, whatever the
// module wrote, on the namespace address and on a root mount.
func TestAModuleAnswerThatABrowserCouldRenderAsADocumentIsInert(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		headers map[string]string
	}{
		{"html", map[string]string{"Content-Type": "text/html; charset=utf-8"}},
		{"svg", map[string]string{"Content-Type": "image/svg+xml"}},
		{"xml", map[string]string{"Content-Type": "application/xml"}},
		{"xhtml", map[string]string{"Content-Type": "application/xhtml+xml"}},
		{"json", map[string]string{"Content-Type": "application/json"}},
		{"javascript", map[string]string{"Content-Type": "text/javascript"}},
		{"no type, so the server sniffs one", nil},
		{"html with a weaker policy of its own", map[string]string{
			"Content-Type": "text/html", "Content-Security-Policy": "default-src *",
		}},
		{"html that turns nosniff off", map[string]string{
			"Content-Type": "text/html", "X-Content-Type-Options": "",
		}},
	}

	for _, tc := range cases {
		for _, mount := range []string{"", rootMount} {
			t.Run(tc.name+" at "+mount, func(t *testing.T) {
				t.Parallel()

				server := farmAnswering(t, mount, answering(tc.headers, "<script>alert(1)</script>"))

				target := ModuleMount(moduleNamespace) + "/page"
				if mount != "" {
					target = mount + "/page"
				}

				served := ask(t, server, http.MethodGet, target, "")
				require.Equal(t, http.StatusOK, served.Code, served.Body.String())
				require.Equal(t, []string{inertPolicy}, served.Result().Header.Values("Content-Security-Policy"))
				require.Equal(t, []string{"nosniff"}, served.Result().Header.Values("X-Content-Type-Options"))
			})
		}
	}
}

// TestAModuleScriptCarriesThePolicyToo holds a script answer to the policy: a
// frame opened on one is a same-origin document whatever nosniff says.
func TestAModuleScriptCarriesThePolicyToo(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"text/javascript; charset=utf-8", "application/javascript", "Text/JavaScript"} {
		server := farmAnswering(t, "", answering(map[string]string{"Content-Type": kind}, "export {}"))

		served := ask(t, server, http.MethodGet, ModuleMount(moduleNamespace)+"/worker.js", "")
		require.Equal(t, http.StatusOK, served.Code)
		require.Equal(t, []string{inertPolicy}, served.Result().Header.Values("Content-Security-Policy"), kind)
		require.Equal(t, []string{"nosniff"}, served.Result().Header.Values("X-Content-Type-Options"), kind)
	}
}

// TestAModuleBundleFileIsInert is the bundle half: a page, a drawing, a
// stylesheet and a script all carry the policy and nosniff.
func TestAModuleBundleFileIsInert(t *testing.T) {
	t.Parallel()

	bundle := aBundle()
	bundle.Files.(fstest.MapFS)["page.html"] = &fstest.MapFile{Data: []byte("<script>alert(1)</script>")}

	instance, err := ref.Parse("asset:planner")
	require.NoError(t, err)

	for _, mount := range []string{"", rootMount} {
		access := &fakeModuleAccess{
			who: "user:operator", instance: instance, actions: []authz.Action{authz.ActionViewResource},
		}
		plane := fakeModulePlane{
			namespace: moduleNamespace, instance: instance, handler: ModuleUIHandler(bundle), mount: mount,
		}
		server := moduleServer(t, plane, access, "user:operator")

		base := ModuleMount(moduleNamespace) + "/ui/"
		if mount != "" {
			base = mount + "/ui/"
		}

		for _, file := range []string{"index.js", "assets/chunk.js", "style.css", "logo.svg", "page.html"} {
			served := ask(t, server, http.MethodGet, base+file, "")
			require.Equal(t, http.StatusOK, served.Code, mount+file)
			require.Equal(t, "nosniff", served.Result().Header.Get("X-Content-Type-Options"), mount+file)
			require.Equal(t, inertPolicy, served.Result().Header.Get("Content-Security-Policy"), mount+file)
		}
	}
}

// TestANotModifiedAnswerCarriesThePolicy holds a 304 to nosniff and the
// policy. A browser updates the headers of the answer it stored from a 304, so
// a document it cached without the policy takes it on the next revalidation.
func TestANotModifiedAnswerCarriesThePolicy(t *testing.T) {
	t.Parallel()

	notModified := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	})
	served := ask(t, farmAnswering(t, "", notModified), http.MethodGet, ModuleMount(moduleNamespace)+"/x", "")
	require.Equal(t, http.StatusNotModified, served.Code)
	require.Equal(t, []string{inertPolicy}, served.Result().Header.Values("Content-Security-Policy"))
	require.Equal(t, []string{"nosniff"}, served.Result().Header.Values("X-Content-Type-Options"))
}

// TestTheWrapperKeepsWhatAStagedRouteAndAFlushNeed runs the wrapper under a
// real server, because a recorder cannot move a deadline. A staged route moves
// its read and write deadlines through http.ResponseController, and a flush
// before the first write must still send the sealed headers.
func TestTheWrapperKeepsWhatAStagedRouteAndAFlushNeed(t *testing.T) {
	t.Parallel()

	t.Run("deadlines", func(t *testing.T) {
		t.Parallel()

		failures := make(chan error, 2)
		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			control := http.NewResponseController(w)
			deadline := time.Now().Add(time.Minute)
			failures <- control.SetReadDeadline(deadline)
			failures <- control.SetWriteDeadline(deadline)
		})
		server := httptest.NewServer(inertModuleAnswers(handler))
		t.Cleanup(server.Close)

		response := fetch(t, server.URL)
		_ = response.Body.Close()

		require.NoError(t, <-failures, "the read deadline could not be moved")
		require.NoError(t, <-failures, "the write deadline could not be moved")
	})

	t.Run("flush before the first write", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_ = http.NewResponseController(w).Flush()
			_, _ = w.Write([]byte("<script>1</script>"))
		})
		server := httptest.NewServer(inertModuleAnswers(handler))
		t.Cleanup(server.Close)

		response := fetch(t, server.URL)
		_ = response.Body.Close()

		require.Equal(t, []string{inertPolicy}, response.Header.Values("Content-Security-Policy"))
		require.Equal(t, []string{"nosniff"}, response.Header.Values("X-Content-Type-Options"))
	})
}

func fetch(t *testing.T, address string) *http.Response {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	require.NoError(t, err)

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	return response
}

// TestAModuleAddressServesNoServiceWorker holds the core to refusing the
// request a browser sends for a service worker script, before the module runs.
func TestAModuleAddressServesNoServiceWorker(t *testing.T) {
	t.Parallel()

	for _, mount := range []string{"", rootMount} {
		reached := false
		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			reached = true
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write([]byte("self.onfetch = () => {}"))
		})
		server := farmAnswering(t, mount, handler)

		target := ModuleMount(moduleNamespace) + "/worker.js"
		if mount != "" {
			target = mount + "/worker.js"
		}

		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.Header.Set("Service-Worker", "script")
		refused := httptest.NewRecorder()
		server.Handler().ServeHTTP(refused, request)

		body := requireProblem(t, refused, http.StatusForbidden)
		require.Equal(t, httpfault.CodeModuleServiceWorkerRefused(), body.Code, mount)
		require.False(t, reached, "the module ran for a service worker request")

		plain := ask(t, server, http.MethodGet, target, "")
		require.Equal(t, http.StatusOK, plain.Code, mount)
		require.Equal(t, "self.onfetch = () => {}", plain.Body.String())
		require.Equal(t, []string{"nosniff"}, plain.Result().Header.Values("X-Content-Type-Options"))
	}
}

// TestAnInformationalStatusLeavesTheHeaderOpenForTheFinalAnswer pins the 1xx
// branch: a header a module changes between a 103 and the final status is still
// replaced, and a 101, which is final, is sealed.
func TestAnInformationalStatusLeavesTheHeaderOpenForTheFinalAnswer(t *testing.T) {
	t.Parallel()

	early := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Set("Content-Security-Policy", "default-src *")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<script>1</script>"))
	})
	// The recorder's snapshot is taken at the 103, so the final header is read live.
	served := ask(t, farmAnswering(t, "", early), http.MethodGet, ModuleMount(moduleNamespace)+"/x", "")
	require.Equal(t, []string{inertPolicy}, served.Header().Values("Content-Security-Policy"))
	require.Equal(t, []string{"nosniff"}, served.Header().Values("X-Content-Type-Options"))

	switching := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusSwitchingProtocols)
	})
	// The recorder's snapshot is taken at the 101.
	served = ask(t, farmAnswering(t, "", switching), http.MethodGet, ModuleMount(moduleNamespace)+"/x", "")
	require.Equal(t, http.StatusSwitchingProtocols, served.Code)
	require.Equal(t, []string{inertPolicy}, served.Result().Header.Values("Content-Security-Policy"))
	require.Equal(t, []string{"nosniff"}, served.Result().Header.Values("X-Content-Type-Options"))
}
