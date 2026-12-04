package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/prusa3d/prusa-connect/internal/app/config"
	"github.com/prusa3d/prusa-connect/internal/app/config/install"
	"github.com/prusa3d/prusa-connect/internal/kernel/httporigin"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// Fetching a release over the network. A fetched release is somebody else's
// bytes. The address is held to https, and every redirect is held to the same
// rule. The body is bounded. The bytes are hashed while they are written.
// When they are not the bytes the request or the marketplace named, they are
// refused before anything unpacks them.

// The bounds a fetch runs under.
const (
	fetchTimeout    = 10 * time.Minute
	releaseTempName = "module-fetch-*.tar.gz"
	// maxRedirects is how many hops a download follows. A release on a code
	// host is one redirect to its storage, and a chain longer than this is not
	// a download.
	maxRedirects = 5
)

// What this build fetches a release over, and the separator that tells an
// address from a path.
const (
	httpsPrefix     = "https://"
	httpPrefix      = "http://"
	schemeSeparator = "://"
)

// The catalogues an install reads a row from, as a log names them.
const (
	indexCatalogue  = "index.json in the modules directory"
	localCatalogue  = "core.modules_local"
	marketCatalogue = "the marketplace"
)

// errRedirect is a redirect this server does not follow.
var errRedirect = errors.New("the release's address redirected somewhere this server does not fetch from")

// remoteAllowed reports an address this server fetches from: https, or http to
// a loopback host. A signed storage URL carries a query, so unlike the
// marketplace's own origin this does not refuse one.
func remoteAllowed(address *url.URL) bool {
	if address.Hostname() == "" || address.User != nil {
		return false
	}

	switch address.Scheme {
	case "https":
		return true
	case "http":
		return config.IsLoopbackHost(address.Hostname())
	}

	return false
}

// checkRemoteRedirect holds every hop of a download to the rule the first
// address was held to, and to a hop limit.
func checkRemoteRedirect(next *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("%w: more than %d redirects", errRedirect, maxRedirects)
	}

	if !remoteAllowed(next.URL) {
		return fmt.Errorf("%w: %s", errRedirect, next.URL.Redacted())
	}
	if len(via) > 0 && via[0].Header.Get("Authorization") != "" &&
		!httporigin.Same(via[0].URL, next.URL) {
		return fmt.Errorf("%w: an authenticated request left its configured origin", errRedirect)
	}

	return nil
}

// releaseSource is where an install's bytes are, the digest they must have,
// and what the marketplace said about the release when it named them.
type releaseSource struct {
	address string
	digest  string
	// listed is what the marketplace lists the release as asking for, and nil
	// for a release the caller named.
	listed  *install.ModuleAsks
	channel string
	// authorized is true only when the marketplace selected this artifact and
	// its address is on the configured Beta Portal origin.
	authorized bool
}

// addressOf is where an install's bytes are and the digest they must have,
// taken from the catalogue this server reads and never from the request. The
// local index and core.modules_local come first, then the marketplace, which
// is asked for exactly the version named. A from or a sha256 in the request is
// only a claim about what the catalogue says, and one that differs is refused.
func (m *moduleInstaller) addressOf(ctx context.Context, release httpapi.ModuleRelease) (releaseSource, error) {
	module, version := strings.TrimSpace(release.Module), strings.TrimSpace(release.Version)
	claim := strings.TrimSpace(release.From)

	offer, catalogue, err := m.localRelease(ctx, module, version)
	if err != nil {
		return releaseSource{}, err
	}

	if catalogue != "" {
		source := releaseSource{address: strings.TrimSpace(offer.Source), digest: lowerDigest(offer.Sha256)}
		if claim == "" || claim == source.address {
			if err = m.installable(ctx, catalogue, module, version, source); err != nil {
				return releaseSource{}, err
			}

			return checkedClaim(source, release)
		}

		return releaseSource{}, httpfault.ModuleSourceNotListed(module, version)
	}

	notListed := httpfault.ModuleSourceNotListed(module, version)

	if err = m.marketplaceReadable(claim != "", notListed, module, version); err != nil {
		return releaseSource{}, err
	}

	offered, err := m.market.release(ctx, module, version)
	if err != nil {
		return releaseSource{}, err
	}

	if offered.DownloadURL == "" || offered.Sha256 == "" {
		return releaseSource{}, httpfault.ModuleNotOffered(module, version)
	}

	listed := offered.asks()

	source := m.marketSource(offered.DownloadURL, offered.Sha256)
	source.listed, source.channel = &listed, offered.channel()

	if claim != "" && claim != source.address {
		return releaseSource{}, notListed
	}

	if err = m.installable(ctx, marketCatalogue, module, version, source); err != nil {
		return releaseSource{}, err
	}

	return checkedClaim(source, release)
}

// installable is nil when the row a catalogue gave names a release this server
// can install from. A row it cannot install from is a row nobody offers, and
// the log says which row and why.
func (m *moduleInstaller) installable(
	ctx context.Context, catalogue, module, version string, source releaseSource,
) error {
	if _, flaw := usableSource(source.address, source.digest); flaw != nil {
		m.log.WarnContext(ctx, "a catalogue row names a release this server cannot install from",
			"catalogue", catalogue, "module", module, "version", version,
			"source", loggable(source.address), "reason", flaw.reason)

		return httpfault.ModuleNotOffered(module, version)
	}

	return nil
}

// marketplaceReadable is nil when the marketplace can name the release. With
// a claim in the request, a marketplace that is absent or switched off leaves
// the claim unlisted.
func (m *moduleInstaller) marketplaceReadable(claimed bool, notListed *fault.Fault, module, version string) error {
	if m.market == nil {
		if claimed {
			return notListed
		}

		return httpfault.ModuleNotOffered(module, version)
	}

	on, err := m.marketplaceOn()
	if err != nil {
		return err
	}

	if !on {
		if claimed {
			return notListed
		}

		return httpfault.MarketplaceDisabled(m.market.base)
	}

	return nil
}

// checkedClaim refuses a request whose sha256 differs from the digest the
// catalogue lists. A row that lists none has nothing to compare, and the
// request's digest is not used.
func checkedClaim(source releaseSource, release httpapi.ModuleRelease) (releaseSource, error) {
	claim := lowerDigest(release.Sha256)
	if claim != "" && source.digest != "" && claim != source.digest {
		return releaseSource{}, httpfault.ModuleSourceNotListed(
			strings.TrimSpace(release.Module), strings.TrimSpace(release.Version))
	}

	return source, nil
}

func lowerDigest(digest string) string { return strings.ToLower(strings.TrimSpace(digest)) }

// localRelease is the row of the local index or core.modules_local that
// offers the module at exactly the requested version, as the marketplace
// lookup matches, and the name of the catalogue the row came from. That name is
// empty when no row offers it. A row that states no version offers whatever its
// manifest says, which is held to the request's range once it is read. An
// index file that cannot be read fails the install, as it fails the listing.
func (m *moduleInstaller) localRelease(
	ctx context.Context, module, version string,
) (httpapi.ModuleOffer, string, error) {
	rows, err := readModuleIndex(filepath.Join(m.core.Modules, moduleIndexName))
	if err != nil {
		return httpapi.ModuleOffer{}, "", err
	}

	var found httpapi.ModuleOffer

	listed := false

	offers := m.localModuleOffers(ctx, rows)

	for _, row := range offers {
		if row.Module != module || strings.TrimSpace(row.Source) == "" {
			continue
		}

		if row.Version == version {
			found, listed = row, true

			break
		}

		if !listed && row.Version == "" {
			found, listed = row, true
		}
	}

	if !listed {
		return httpapi.ModuleOffer{}, "", nil
	}

	// The same module and version listed again must name the same bytes.
	for _, row := range offers {
		if row.Module == module && row.Version == found.Version && found.Version != "" &&
			strings.TrimSpace(row.Source) != "" &&
			(strings.TrimSpace(row.Source) != strings.TrimSpace(found.Source) ||
				lowerDigest(row.Sha256) != lowerDigest(found.Sha256)) {
			return httpapi.ModuleOffer{}, "", httpfault.ModuleSourceAmbiguous(module, found.Version)
		}
	}

	catalogue := localCatalogue
	if slices.ContainsFunc(rows, func(row httpapi.ModuleOffer) bool { return row.Module == module }) {
		catalogue = indexCatalogue
	}

	return found, catalogue, nil
}

// isRemote reports a source that is fetched over the network, which needs a
// digest.
func isRemote(address string) bool {
	lower := strings.ToLower(strings.TrimSpace(address))

	return strings.HasPrefix(lower, httpsPrefix) || strings.HasPrefix(lower, httpPrefix)
}

// marketSource is a release the marketplace selected, at its address and
// with its digest. A download is signed only when the marketplace listing it
// is the portal itself, so another marketplace cannot spend the pairing.
func (m *moduleInstaller) marketSource(address, digest string) releaseSource {
	authorized := false
	if m.market != nil {
		at, atErr := url.Parse(address)
		market, marketErr := url.Parse(m.market.base)
		authorized = atErr == nil && marketErr == nil && m.portal.matches(at) && m.portal.matches(market)
	}

	return releaseSource{
		address:    strings.TrimSpace(address),
		digest:     strings.ToLower(strings.TrimSpace(digest)),
		authorized: authorized,
	}
}

// usableSource is the address as a URL, nil for a path, when this server can
// install a release from it with this digest. An error says what is missing.
//
// The two prefixes and not url.Parse's scheme tell a URL from a path. On
// Windows a path begins with a drive letter and a colon, which parses as a
// scheme, so asking the parser what this is answers "the c scheme" for
// C:\releases\spools.
//
// A URL is held to remoteAllowed and takes the digest that pins its bytes,
// because a fetched release has no checksum file this server trusts. An archive
// on this server may take a digest. A directory has no single digest to check.
func usableSource(address, digest string) (*url.URL, *sourceFlaw) {
	address = strings.TrimSpace(address)

	if !isRemote(address) {
		if scheme, _, found := strings.Cut(address, schemeSeparator); found && len(scheme) > 1 {
			return nil, &sourceFlaw{field: "body.from", what: "the release's address",
				reason: "name an https URL of a " + archiveSuffix + ", or a path on this server"}
		}

		if digest != "" && !strings.HasSuffix(strings.ToLower(address), archiveSuffix) {
			return nil, &sourceFlaw{field: "body.sha256", what: "the release's digest",
				reason: "a directory has no single digest, so only a " + archiveSuffix + " archive takes one"}
		}

		return nil, nil
	}

	parsed, err := url.Parse(address)
	if err != nil {
		return nil, &sourceFlaw{field: "body.from", what: "the release's address",
			reason: "the address is not a valid URL"}
	}

	if !remoteAllowed(parsed) {
		return nil, &sourceFlaw{field: "body.from", what: "the release's address",
			reason: "a release is fetched over https, and only a loopback host may be reached over http"}
	}

	if digest == "" {
		return nil, &sourceFlaw{field: "body.sha256", what: "the release's digest",
			reason: "a release fetched from a URL takes its SHA-256, so this server installs exactly those bytes"}
	}

	return parsed, nil
}

// sourceFlaw is what usableSource found wrong, with the request field and the
// words the request-invalid answer names it by.
type sourceFlaw struct{ field, what, reason string }

// loggable names a source in a log without a credential or a query: the scheme,
// host and path of a URL, and a path as it is.
func loggable(address string) string {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, schemeSeparator) {
		return address
	}

	parsed, err := url.Parse(address)
	if err != nil {
		return "an address that does not parse"
	}

	return sourceOf(parsed)
}

// reachable turns what the caller named into a path on this machine, and
// returns what to call when the install is over.
//
// A path is used where it is: an operator who put a release on the server meant
// that release. A URL is fetched into a file of this server's own, because
// stageRelease reads a directory or an archive and nothing about the rest of
// the install should know whether the bytes arrived over a network.
func (m *moduleInstaller) reachable(ctx context.Context, source releaseSource) (string, func(), error) {
	from := strings.TrimSpace(source.address)

	parsed, flaw := usableSource(from, source.digest)
	if flaw != nil {
		return "", nil, httpfault.RequestInvalid(flaw.field, flaw.what, flaw.reason)
	}

	if parsed == nil {
		if source.digest != "" {
			found, ok, err := matchesArchive(from, source.digest)
			if err != nil {
				return "", nil, err
			}

			if !ok {
				return "", nil, httpfault.ModuleDigestMismatch(from, source.digest, found)
			}
		}

		return from, func() {}, nil
	}

	staged, err := m.fetch(ctx, parsed, source.digest, source.authorized)
	if err != nil {
		return "", nil, err
	}

	return staged, func() { _ = os.Remove(staged) }, nil
}

// matchesArchive hashes the archive at path, and reports the digest it has and
// whether that is the digest wanted.
func matchesArchive(path, digest string) (string, bool, error) {
	found, err := fileSHA256(path)
	if err != nil {
		return "", false, err
	}

	return found, strings.EqualFold(found, digest), nil
}

// fetch downloads one release archive into a file this server owns, hashing it
// on the way. The body is bounded, because the file is somebody else's and a
// length header is only a claim. A digest that was stated and is not met
// removes the file and refuses the install.
func (m *moduleInstaller) fetch(
	ctx context.Context, from *url.URL, digest string, authorized bool,
) (string, error) {
	source := sourceOf(from)

	// Every failure to download answers the same fault, and only the log says
	// what happened, so the answer tells a caller nothing about the address.
	failed := func(reason string, attrs ...any) (string, error) {
		m.log.WarnContext(ctx, "a module release could not be downloaded",
			append([]any{"source", source, "reason", reason}, attrs...)...)

		return "", httpfault.ModuleDownloadFailed(source)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, from.String(), nil)
	if err != nil {
		return "", httpfault.RequestInvalid("body.from", "the release's address", err.Error())
	}
	if authorized {
		if err = m.portal.authorize(request); err != nil {
			return failed("the authorization proof could not be made")
		}
	}

	send := m.client.Do
	if authorized {
		send = func(request *http.Request) (*http.Response, error) { return m.portal.send(m.client, request) }
	}
	response, err := send(request)
	if err != nil {
		return failed("the request failed", "error", err.Error())
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return failed("the address answered something other than the release", "status", response.StatusCode)
	}

	file, err := os.CreateTemp("", releaseTempName)
	if err != nil {
		return "", httpfault.Unexpected("make a file for the release")
	}

	staged := file.Name()
	sum := sha256.New()

	written, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(response.Body, maxArchiveBytes+1))

	// The close is checked here and not deferred. On FAT and on a full disk,
	// out of space is reported only by the close, and a truncated archive that
	// looked written is one this server would then unpack.
	closeErr := file.Close()

	refuse := func(raised error) (string, error) {
		_ = os.Remove(staged)

		return "", raised
	}

	switch {
	case err != nil:
		_ = os.Remove(staged)

		return failed("the body could not be read", "error", err.Error())
	case closeErr != nil:
		return refuse(httpfault.Unexpected("write the release to disk"))
	case written > maxArchiveBytes:
		return refuse(httpfault.RequestInvalid("body.from", "the release's size",
			fmt.Sprintf("a release is at most %d bytes", int64(maxArchiveBytes))))
	}

	if actual := hex.EncodeToString(sum.Sum(nil)); digest != "" && actual != digest {
		return refuse(httpfault.ModuleDigestMismatch(source, digest, actual))
	}

	return staged, nil
}

// sourceOf is a download's address as an answer and a log name it: the
// scheme, the host and the path. The query is left out, because a signed
// storage address carries its signature there.
func sourceOf(address *url.URL) string {
	return (&url.URL{Scheme: address.Scheme, Host: address.Host, Path: address.Path}).String()
}
