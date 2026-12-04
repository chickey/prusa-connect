package httpapi

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"io/fs"
	"regexp"
	"strings"
)

// inlineScript matches a script element that carries its code in the document.
// The build writes one, the import map that tells the page where each shared
// package is. The pattern needs no more than that: the document is the
// build's own output, not markup from a person.
var inlineScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)

// scriptSource finds the src attribute of a script element's tag.
var scriptSource = regexp.MustCompile(`(?i)\ssrc\s*=`)

// policyTag is a short hash of a policy, for an entity tag.
func policyTag(policy string) string {
	sum := sha256.Sum256([]byte(policy))

	return hex.EncodeToString(sum[:6])
}

// The two headers a Content-Security-Policy travels in.
const (
	policyHeader           = "Content-Security-Policy"
	policyReportOnlyHeader = "Content-Security-Policy-Report-Only"
)

// appPolicyHeader names the header that carries the policy.
func appPolicyHeader(opts AppOptions) string {
	if opts.PolicyReportOnly {
		return policyReportOnlyHeader
	}

	return policyHeader
}

// appPolicy is the Content-Security-Policy of the app's entry document
// (ADR-20260911-4p6 rule 22). The page loads and connects to its own origin
// and nothing else: a module bundle is a script of this origin, so it cannot
// import code from another one, or send data to another origin.
//
//   - script-src names each inline script of the document by its hash. The
//     import map lists hashed file names, so its text changes with each build
//     and the policy is read from the document at first use. It also allows
//     'unsafe-eval', because the PrusaSlicer web view runs every call it makes
//     into the page through eval and probes the page with new Function. A
//     refused eval makes the slicer show its page for an outdated browser.
//   - style-src allows inline styles. A module bundle puts its stylesheet in a
//     style element it creates, and the library sets style attributes.
//   - img-src allows data: and blob:, for the pictures the page draws from a
//     file the person chose and from a camera snapshot.
//   - connect-src names this origin and the origins the server is configured to
//     send data to from the browser, which is the portal of the diagnostics
//     upload.
//   - worker-src is none. The page starts no worker. A worker runs under the
//     policy of its script's response, and a service worker can answer an
//     address with a document that has no policy.
//   - form-action, base-uri and object-src close the ways a page could post a
//     form to another origin, change where its relative addresses point, or
//     embed a plug-in. There is no frame-ancestors, so a page that frames the
//     app, such as the Home Assistant panel, keeps working.
//
// A frame, a font, a manifest and a media file fall back to default-src, which
// is the origin itself.
func appPolicy(files fs.FS, connectOrigins ...string) string {
	connect := strings.Join(append([]string{"'self'"}, connectOrigins...), " ")
	script := "'self' 'unsafe-eval'" + inlineScriptHashes(files)

	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + script,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"connect-src " + connect,
		"worker-src 'none'",
		"form-action 'self'",
		"base-uri 'none'",
		"object-src 'none'",
	}, "; ")
}

// inlineScriptHashes lists the hash source of each inline script of the entry
// document, each with a leading space. A document that cannot be read has
// none, so its inline scripts are refused.
func inlineScriptHashes(files fs.FS) string {
	document, err := readAppEntry(files)
	if err != nil {
		return ""
	}

	var hashes strings.Builder

	for _, match := range inlineScript.FindAllStringSubmatch(document, -1) {
		if scriptSource.MatchString(match[1]) {
			continue
		}

		sum := sha256.Sum256([]byte(match[2]))

		hashes.WriteString(" 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'")
	}

	return hashes.String()
}

// readAppEntry reads the entry document as the browser receives it, from the
// plain file or from the gzip copy the build stores in its place.
func readAppEntry(files fs.FS) (string, error) {
	if body, err := fs.ReadFile(files, appEntry); err == nil {
		return string(body), nil
	}

	stored, err := files.Open(appEntry + appCompressedSuffix)
	if err != nil {
		return "", err
	}

	defer func() { _ = stored.Close() }()

	reader, err := gzip.NewReader(stored)
	if err != nil {
		return "", err
	}

	defer func() { _ = reader.Close() }()

	body, err := io.ReadAll(reader)

	return string(body), err
}
