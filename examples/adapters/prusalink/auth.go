package prusalink

import (
	"crypto/md5" //nolint:gosec // HTTP Digest authentication specifies MD5; RFC 7616.
	"fmt"
	"net/http"
	"strings"
)

// apiKeyTransport adds the X-Api-Key header to every request. This is the
// auth method PrusaLink supports on all firmware versions.
type apiKeyTransport struct {
	base http.RoundTripper
	key  string
}

func (t *apiKeyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req2 := req.Clone(req.Context())
	req2.Header.Set("X-Api-Key", t.key)

	return t.base.RoundTrip(req2)
}

// digestTransport does HTTP Digest authentication (RFC 7616, MD5, no qop).
// It performs a challenge-response: send the request unauthenticated, read
// the WWW-Authenticate header from the 401, then resend with credentials.
//
// All requests this driver makes have no body (GET, PUT/DELETE with no
// payload), so replaying the request after the challenge is safe.
type digestTransport struct {
	base     http.RoundTripper
	username string
	password string
}

func (t *digestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}

	_ = resp.Body.Close()

	www := resp.Header.Get("WWW-Authenticate")
	if !strings.HasPrefix(www, "Digest ") {
		return resp, nil
	}

	params := parseDigestParams(www[len("Digest "):])
	realm := params["realm"]
	nonce := params["nonce"]

	//nolint:gosec // HTTP Digest specifies MD5 as the hash function.
	ha1 := fmt.Sprintf("%x", md5.Sum([]byte(t.username+":"+realm+":"+t.password)))
	//nolint:gosec
	ha2 := fmt.Sprintf("%x", md5.Sum([]byte(req.Method+":"+req.URL.RequestURI())))
	//nolint:gosec
	response := fmt.Sprintf("%x", md5.Sum([]byte(ha1+":"+nonce+":"+ha2)))

	authorization := fmt.Sprintf(
		`Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s"`,
		t.username, realm, nonce, req.URL.RequestURI(), response,
	)

	req2 := req.Clone(req.Context())
	req2.Header.Set("Authorization", authorization)

	return t.base.RoundTrip(req2)
}

// parseDigestParams reads the key="value" pairs from a Digest challenge.
func parseDigestParams(s string) map[string]string {
	out := make(map[string]string)

	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)

		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}

		out[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
	}

	return out
}
