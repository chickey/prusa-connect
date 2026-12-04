package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

const appImportMap = `{"imports":{"svelte":"/assets/svelte-abc123.js"}}`

// appWithInlineScript is the entry document the build writes: the import map
// is an inline script, which a policy of 'self' alone would refuse.
const appWithInlineScript = `<!doctype html>
<html lang="en">
  <head><script type="importmap">` + appImportMap + `</script>
    <script type="module" src="/assets/index-abc123.js"></script>
  </head>
  <body><div id="app"></div></body>
</html>
`

func appPolicyFixture(t *testing.T, opts AppOptions) http.Handler {
	t.Helper()

	files := fstest.MapFS{
		"index.html":                {Data: []byte(appWithInlineScript)},
		"assets/index-abc123.js":    {Data: []byte("export {};")},
		"assets/svelte-abc123.js":   {Data: []byte("export {};")},
		"favicon.svg":               {Data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>")},
		"assets/index-abc123.css":   {Data: []byte("body{}")},
		"assets/dashboard-abc12.js": {Data: []byte("export {};")},
	}

	return serverWithMounts(t, Mount{
		Pattern: rootCatchAll,
		Handler: AppHandler(files, opts),
		Reason:  appMountReason,
	}).Handler()
}

func directivesOf(policy string) map[string]string {
	out := map[string]string{}

	for part := range strings.SplitSeq(policy, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), " ")
		out[name] = value
	}

	return out
}

// TestTheAppDocumentIsSentWithAContentSecurityPolicy is ADR-20260911-4p6 rule
// 22: the page loads and connects to its own origin alone, and the import map
// is the one inline script it may run.
func TestTheAppDocumentIsSentWithAContentSecurityPolicy(t *testing.T) {
	t.Parallel()

	handler := appPolicyFixture(t, AppOptions{})
	sum := sha256.Sum256([]byte(appImportMap))
	hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

	for _, path := range []string{"/", "/index.html", "/settings", "/printers/one/", "/missing/route"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := call(t, handler, method, path, "")

			require.Equalf(t, http.StatusOK, rec.Code, "%s %s", method, path)

			policy := rec.Header().Get("Content-Security-Policy")
			require.NotEmptyf(t, policy, "%s %s carries no policy", method, path)
			require.Empty(t, rec.Header().Get("Content-Security-Policy-Report-Only"))

			got := directivesOf(policy)
			require.Equal(t, "'self'", got["default-src"])
			require.Equal(t, "'self' 'unsafe-eval' "+hash, got["script-src"])
			require.Equal(t, "'self'", got["connect-src"])
			require.Equal(t, "'none'", got["worker-src"])
			require.Equal(t, "'self' 'unsafe-inline'", got["style-src"])
			require.Equal(t, "'self' data: blob:", got["img-src"])
			require.Equal(t, "'self'", got["form-action"])
			require.NotContains(t, got, "frame-ancestors")
			require.Equal(t, "'none'", got["base-uri"])
			require.Equal(t, "'none'", got["object-src"])
		}
	}
}

// TestTheAppPolicyHoldsOnEveryFormOfTheDocument covers the answers that are
// built from the same document by other paths: a 304, and the page of a tab
// that asks for isolation.
func TestTheAppPolicyHoldsOnEveryFormOfTheDocument(t *testing.T) {
	t.Parallel()

	handler := appPolicyFixture(t, AppOptions{
		IsolatedTab: (&askedTabs{}).isolatedTab,
	})

	first := call(t, handler, http.MethodGet, "/", "")
	require.NotEmpty(t, first.Header().Get("Content-Security-Policy"))

	rec := get(t, handler, http.MethodGet, "/", http.Header{"If-None-Match": {first.Header().Get("ETag")}})
	require.Equal(t, http.StatusNotModified, rec.Code)
	require.Equal(t, first.Header().Get("Content-Security-Policy"), rec.Header().Get("Content-Security-Policy"))

	isolated := call(t, handler, http.MethodGet, isolatedTabPage, "")
	require.Equal(t, "same-origin", isolated.Header().Get("Cross-Origin-Opener-Policy"))
	require.Equal(t, first.Header().Get("Content-Security-Policy"), isolated.Header().Get("Content-Security-Policy"))
}

// TestTheAppPolicyNamesEveryInlineScriptByItsHash keeps the policy in step
// with the document: a build that writes two inline scripts, or none, gets a
// policy that allows exactly those.
func TestTheAppPolicyNamesEveryInlineScriptByItsHash(t *testing.T) {
	t.Parallel()

	none := fstest.MapFS{"index.html": {Data: []byte(`<script type="module" src="/a.js"></script>`)}}
	two := fstest.MapFS{"index.html": {Data: []byte(`<script>a()</script><script type="importmap">{}</script>`)}}

	require.Equal(t, "'self' 'unsafe-eval'", directivesOf(appPolicy(none))["script-src"])

	sum := func(code string) string {
		h := sha256.Sum256([]byte(code))

		return "'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'"
	}

	require.Equal(t, "'self' 'unsafe-eval' "+sum("a()")+" "+sum("{}"), directivesOf(appPolicy(two))["script-src"])
}

// TestTheAppPolicyIsReadFromAnEntryDocumentStoredOnlyAsGzip is the form a
// build stores when it keeps no plain copy of the document.
func TestTheAppPolicyIsReadFromAnEntryDocumentStoredOnlyAsGzip(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{"index.html.gz": {Data: gzipBytes(t, []byte(appWithInlineScript))}}

	plain := fstest.MapFS{"index.html": {Data: []byte(appWithInlineScript)}}

	require.Equal(t, appPolicy(plain), appPolicy(files))
}

// TestEveryOtherFileOfTheAppIsSentInert is rule 10 of ADR-20261201-ptp for the
// app's own files: a script, a stylesheet and a picture carry the inert policy,
// so a browser that opens one as a document runs nothing in it.
func TestEveryOtherFileOfTheAppIsSentInert(t *testing.T) {
	t.Parallel()

	handler := appPolicyFixture(t, AppOptions{})

	for _, path := range []string{"/assets/index-abc123.js", "/assets/index-abc123.css", "/favicon.svg"} {
		rec := call(t, handler, http.MethodGet, path, "")
		require.Equal(t, http.StatusOK, rec.Code, path)
		require.Equal(t, inertPolicy, rec.Header().Get("Content-Security-Policy"), path)
	}
}

func gzipBytes(t *testing.T, body []byte) []byte {
	t.Helper()

	var packed bytes.Buffer

	writer := gzip.NewWriter(&packed)
	_, err := writer.Write(body)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	return packed.Bytes()
}

func TestAReportOnlyPolicyIsSentInItsOwnHeaderAlone(t *testing.T) {
	t.Parallel()

	rec := call(t, appPolicyFixture(t, AppOptions{PolicyReportOnly: true}), http.MethodGet, "/settings", "")

	require.Empty(t, rec.Header().Get("Content-Security-Policy"))
	require.Equal(t, appPolicy(fstest.MapFS{"index.html": {Data: []byte(appWithInlineScript)}}),
		rec.Header().Get("Content-Security-Policy-Report-Only"))
}

func TestTheOriginsTheServerSendsToAreNamedInConnectSrc(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{"index.html": {Data: []byte(appWithInlineScript)}}

	require.Equal(t, "'self' https://portal.example",
		directivesOf(appPolicy(files, "https://portal.example"))["connect-src"])

	// A build without the support bundle has nothing to upload, so the page
	// names no portal there.
	want := "'self'"
	if diagnosticsCarried {
		want = "'self' https://portal.example"
	}

	rec := call(t, appPolicyFixture(t, AppOptions{ConnectOrigins: []string{"https://portal.example"}}),
		http.MethodGet, "/", "")

	require.Equal(t, want, directivesOf(rec.Header().Get("Content-Security-Policy"))["connect-src"])
}

// TestAChangeOfPolicyIsNotAnsweredWithA304 holds that a browser which stored the
// page under one policy is given the page again when the policy changes.
func TestAChangeOfPolicyIsNotAnsweredWithA304(t *testing.T) {
	t.Parallel()

	enforced := appPolicyFixture(t, AppOptions{})
	reported := appPolicyFixture(t, AppOptions{PolicyReportOnly: true})
	withOrigin := appPolicyFixture(t, AppOptions{ConnectOrigins: []string{"https://portal.example"}})

	tag := call(t, enforced, http.MethodGet, "/", "").Header().Get("ETag")

	changed := map[string]http.Handler{"report-only": reported}
	if diagnosticsCarried {
		changed["another origin"] = withOrigin
	}

	for name, handler := range changed {
		rec := get(t, handler, http.MethodGet, "/", http.Header{"If-None-Match": {tag}})

		require.Equal(t, http.StatusOK, rec.Code, name)
		require.NotEqual(t, tag, rec.Header().Get("ETag"), name)
	}
}

// TestTheEntityTagMovesWithThePolicy holds that even the default policy is
// part of the tag: a release whose files are the same bytes but whose policy
// differs must not be answered with a 304.
func TestTheEntityTagMovesWithThePolicy(t *testing.T) {
	t.Parallel()

	tag := call(t, appPolicyFixture(t, AppOptions{}), http.MethodGet, "/", "").Header().Get("ETag")

	require.Contains(t, tag, appPolicyTagPrefix)
}

func TestThePolicyIsSentWithAGzipAnswerToo(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{
		"index.html":    {Data: []byte(appWithInlineScript)},
		"index.html.gz": {Data: gzipBytes(t, []byte(appWithInlineScript))},
	}
	handler := serverWithMounts(t, Mount{
		Pattern: rootCatchAll, Handler: AppHandler(files, AppOptions{}), Reason: appMountReason,
	}).Handler()

	rec := get(t, handler, http.MethodGet, "/settings", http.Header{"Accept-Encoding": {"gzip"}})

	require.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
	require.NotEmpty(t, rec.Header().Get("Content-Security-Policy"))
}

// TestTheScriptPolicyAllowsEvalForThePrusaSlicerWebView fails if script-src
// loses 'unsafe-eval'. The PrusaSlicer web view runs each call it makes into
// the page through eval and probes the page with new Function. Without it the
// slicer shows its page for an outdated browser and cannot drive the app.
func TestTheScriptPolicyAllowsEvalForThePrusaSlicerWebView(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/", "/printers", "/index.html"} {
		policy := call(
			t,
			appPolicyFixture(t, AppOptions{}),
			http.MethodGet,
			path,
			"",
		).Header().
			Get("Content-Security-Policy")

		require.Contains(t, strings.Fields(directivesOf(policy)["script-src"]), "'unsafe-eval'", path)
	}

	require.Contains(t, strings.Fields(directivesOf(appPolicy(fstest.MapFS{}))["script-src"]), "'unsafe-eval'")
}
