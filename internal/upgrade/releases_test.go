package upgrade

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestReleaseClientSelectsSignedPlatformAssets(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/repos/acme/core/releases" {
			http.NotFound(response, request)

			return
		}

		fmt.Fprintf(response, `[{
			"tag_name":"v1.1.0","name":"One","body":"notes","draft":false,"prerelease":false,
			"published_at":"2026-10-26T12:00:00Z",
			"assets":[
				{"name":%q,"browser_download_url":"%s/binary","size":8},
				{"name":"SHA256SUMS","browser_download_url":"%s/sums","size":80},
				{"name":"SHA256SUMS.sig","browser_download_url":"%s/signature","size":120}
			]
		}]`, releaseBinaryName(), serverURL(request), serverURL(request), serverURL(request))
	}))
	defer server.Close()

	client := ReleaseClient{Repository: "acme/core", BaseURL: server.URL, Client: server.Client()}
	releases, err := client.List(t.Context(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(releases) != 1 || releases[0].Version != "1.1.0" {
		t.Fatalf("releases are %#v", releases)
	}
}

func TestReleaseDownloadIsBounded(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		_, _ = response.Write([]byte("too large"))
	}))
	defer server.Close()

	var destination bytes.Buffer
	err := (ReleaseClient{Client: server.Client(), MaxBytes: 3}).Download(
		t.Context(), Asset{Name: "core", URL: server.URL}, &destination,
	)
	if err == nil {
		t.Fatal("oversized release was accepted")
	}
}

func serverURL(request *http.Request) string {
	return "http://" + request.Host
}

func TestCompatibleReleasesOfferPrereleasesToPrereleaseOnly(t *testing.T) {
	t.Parallel()

	release := func(tag string, prerelease bool) githubRelease {
		return githubRelease{TagName: tag, Prerelease: prerelease, Assets: []githubAsset{
			{Name: "core"}, {Name: "SHA256SUMS"}, {Name: "SHA256SUMS.sig"},
		}}
	}
	payload := []githubRelease{
		release("v1.2.0", false), release("v1.3.0-beta.1", true),
		release("v1.1.0", false), release("v1.0.0", false), release("v1.2.0-beta.3", true),
	}

	tests := []struct {
		current string
		want    []string
	}{
		{current: "1.1.0", want: []string{"1.2.0"}},
		{current: "1.1.0+build.7", want: []string{"1.2.0"}},
		{current: "1.2.0-beta.3", want: []string{"1.2.0", "1.3.0-beta.1"}},
	}
	for _, test := range tests {
		var got []string
		for _, offered := range compatibleReleases(payload, test.current, "core") {
			got = append(got, offered.Version)
		}
		if fmt.Sprint(got) != fmt.Sprint(test.want) {
			t.Errorf("on %s offered %v, want %v", test.current, got, test.want)
		}
	}
}

func TestReleaseClientListsTheHighestVersionFirst(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		entry := func(tag string) string {
			return fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":%q},{"name":"SHA256SUMS"},{"name":"SHA256SUMS.sig"}]}`,
				tag, releaseBinaryName())
		}
		fmt.Fprintf(response, "[%s,%s,%s]", entry("v1.1.5"), entry("v1.2.0"), entry("v1.10.0"))
	}))
	defer server.Close()

	client := ReleaseClient{Repository: "acme/core", BaseURL: server.URL, Client: server.Client()}
	releases, err := client.List(t.Context(), "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, release := range releases {
		got = append(got, release.Version)
	}
	if fmt.Sprint(got) != "[1.10.0 1.2.0 1.1.5]" {
		t.Fatalf("listed %v", got)
	}
}

func TestReleaseClientReportsGitHubRateLimitWithItsWait(t *testing.T) {
	t.Parallel()

	reset := strconv.FormatInt(time.Now().Add(10*time.Minute).Unix(), 10)
	tests := []struct {
		name   string
		status int
		header map[string]string
		least  time.Duration
		most   time.Duration
	}{
		{
			"429 with Retry-After",
			http.StatusTooManyRequests,
			map[string]string{"Retry-After": "120"},
			120 * time.Second,
			120 * time.Second,
		},
		{
			"403 with nothing left",
			http.StatusForbidden,
			map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset},
			9 * time.Minute,
			10 * time.Minute,
		},
		{
			"403 secondary limit",
			http.StatusForbidden,
			map[string]string{"Retry-After": "60"},
			60 * time.Second,
			60 * time.Second,
		},
	}
	for _, test := range tests {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			for key, value := range test.header {
				response.Header().Set(key, value)
			}
			response.WriteHeader(test.status)
		}))
		client := ReleaseClient{Repository: "acme/core", BaseURL: server.URL, Client: server.Client()}
		_, err := client.List(t.Context(), "1.0.0")
		server.Close()

		limited, ok := errors.AsType[*LimitedError](err)
		if !ok || !errors.Is(err, ErrRelease) {
			t.Fatalf("%s: error is %v, want a LimitedError under ErrRelease", test.name, err)
		}
		if limited.RetryAfter < test.least || limited.RetryAfter > test.most {
			t.Fatalf("%s: wait is %s, want %s to %s", test.name, limited.RetryAfter, test.least, test.most)
		}
	}
}

func TestReleaseClientKeepsAPlain403AsAFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	client := ReleaseClient{Repository: "acme/core", BaseURL: server.URL, Client: server.Client()}
	_, err := client.List(t.Context(), "1.0.0")
	if _, limited := errors.AsType[*LimitedError](err); limited || !errors.Is(err, ErrRelease) {
		t.Fatalf("error is %v, want ErrRelease and no wait", err)
	}
}

// A release asset downloads under the download timeout, not the shorter one
// that bounds reading the release list, which would cut a binary on a slow
// link.
func TestAReleaseAssetDownloadsUnderTheDownloadTimeout(t *testing.T) {
	t.Parallel()

	if timeout := (ReleaseClient{}).downloadClient().Timeout; timeout != defaultMachineDownloadTimeout {
		t.Fatalf("download timeout = %v, want %v", timeout, defaultMachineDownloadTimeout)
	}
}
