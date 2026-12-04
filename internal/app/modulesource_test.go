package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/app/resource"
	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// The install operation takes the release's address and digest from the
// catalogue this server reads, and never from the request.

// listLocally writes the index file of the modules directory with one row.
func listLocally(t *testing.T, installer *moduleInstaller, version, source, digest string) {
	t.Helper()

	row := map[string]string{"module": theModulePath, "version": version, "source": source}
	if digest != "" {
		row["sha256"] = digest
	}

	body, err := json.Marshal(map[string]any{"modules": []any{row}})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(installer.core.Modules, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(installer.core.Modules, moduleIndexName), body, 0o600))
}

func notInstalled(t *testing.T, installer *moduleInstaller, configPath string) {
	t.Helper()

	rows, err := resource.Installed(resource.Paths{File: configPath, Overlay: installer.core.Overlay})
	require.NoError(t, err)
	require.Empty(t, rows, "a refused install declared something")
	require.NoDirExists(t, filepath.Join(installer.core.Modules, "spools"))
}

func TestInstallRefusesAPathTheCatalogueDoesNotName(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)
	named := aRelease(t, bothHalvesManifest(), true)
	other := aRelease(t, bothHalvesManifest(), true)
	listLocally(t, installer, "1.0.0", named, "")

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: other, Approve: true,
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	notInstalled(t, installer, configPath)
}

func TestInstallRefusesAPathWhenTheCatalogueIsEmpty(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: aRelease(t, bothHalvesManifest(), true), Approve: true,
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	notInstalled(t, installer, configPath)
}

func TestInstallNeverFetchesAnAddressTheCatalogueDoesNotName(t *testing.T) {
	t.Parallel()

	body := archiveBytes(t, bothHalvesManifest())
	sum := sha256.Sum256(body)

	var asked atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	installer, configPath := theInstaller(t, true)

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", Approve: true,
		From: server.URL + "/spools.tar.gz", Sha256: hex.EncodeToString(sum[:]),
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	require.Zero(t, asked.Load(), "an address the catalogue does not name was requested")
	notInstalled(t, installer, configPath)
}

func TestInstallTakesTheReleaseFromTheLocalIndex(t *testing.T) {
	t.Parallel()

	installer, _ := theInstaller(t, true)
	named := aRelease(t, bothHalvesManifest(), true)
	listLocally(t, installer, "1.0.0", named, "")

	for name, release := range map[string]httpapi.ModuleRelease{
		"no address":       {Module: theModulePath, Version: "1.0.0"},
		"the listed one":   {Module: theModulePath, Version: "1.0.0", From: named},
		"an unused digest": {Module: theModulePath, Version: "1.0.0", Sha256: strings.Repeat("a", 64)},
	} {
		held, err := installer.Install(t.Context(), "user:operator", release)
		require.NoError(t, err, name)
		require.Equal(t, "1.0.0", held.Version, name)
	}
}

func TestInstallRefusesADigestThatDiffersFromTheCatalogue(t *testing.T) {
	t.Parallel()

	body := archiveBytes(t, bothHalvesManifest())
	sum := sha256.Sum256(body)
	listed := hex.EncodeToString(sum[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	installer, configPath := theInstaller(t, true)
	listLocally(t, installer, "1.0.0", server.URL+"/spools.tar.gz", listed)

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", Sha256: strings.Repeat("b", 64),
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	notInstalled(t, installer, configPath)
}

func TestInstallRefusesAMarketplaceReleaseNamedByAnotherAddress(t *testing.T) {
	t.Parallel()

	body := archiveBytes(t, bothHalvesManifest())
	market := newFakeMarketplace(t, body, "1.0.0")
	installer, configPath := marketInstaller(t, market.server.URL)

	other := aRelease(t, bothHalvesManifest(), true)

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: other, Approve: true,
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	notInstalled(t, installer, configPath)

	_, err = installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: market.release("1.0.0").DownloadURL,
		Sha256: strings.ToUpper(market.digest), Approve: true,
	})
	require.NoError(t, err, "the marketplace's own address was refused")
}

func versioned(version string) string {
	return strings.Replace(bothHalvesManifest(), "version: 1.0.0", "version: "+version, 1)
}

func TestAnOlderReleaseIsNotInstalledOverANewerOneUnlessAllowed(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)

	newer, older := aRelease(t, versioned("2.0.0"), true), aRelease(t, versioned("1.0.0"), true)

	listLocally(t, installer, "2.0.0", newer, "")
	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "2.0.0",
	})
	require.NoError(t, err)

	listLocally(t, installer, "1.0.0", older, "")
	_, err = installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	requireCode(t, err, httpfault.CodeModuleDowngrade())
	require.Equal(t, "2.0.0", declarationOf(t, installer, configPath).Spec.Module.Version,
		"a refused downgrade changed the declaration")

	held, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", AllowDowngrade: true,
	})
	require.NoError(t, err)
	require.Equal(t, "1.0.0", held.Version)
}

func TestTheSameOrANewerReleaseIsNotADowngrade(t *testing.T) {
	t.Parallel()

	installer, _ := theInstaller(t, true)

	for _, version := range []string{"1.0.0", "1.0.0", "1.1.0"} {
		listLocally(t, installer, version, aRelease(t, versioned(version), true), "")

		_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
			Module: theModulePath, Version: version,
		})
		require.NoError(t, err, version)
	}
}

// installAt is a shortcut for tests about what happens after the source is
// known: a request that carries from and sha256 is installed from exactly
// those, skipping the catalogue but not the admin check. One that carries
// neither goes through Install.
func installAt(
	ctx context.Context, installer *moduleInstaller, principal string, release httpapi.ModuleRelease,
) (httpapi.ModuleInstallation, error) {
	if strings.TrimSpace(release.From) == "" {
		return installer.Install(ctx, principal, release)
	}

	who, err := authz.ParseSubject(principal)
	if err != nil {
		return httpapi.ModuleInstallation{}, err
	}

	if err = installer.mayInstall(ctx, who); err != nil {
		return httpapi.ModuleInstallation{}, err
	}

	return installer.installFrom(ctx, who, release, releaseSource{
		address: strings.TrimSpace(release.From), digest: lowerDigest(release.Sha256),
	})
}

func TestInstallTakesTheReleaseFromModulesLocalAndRefusesAnotherAddress(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)
	named := aRelease(t, bothHalvesManifest(), true)
	installer.core.ModulesLocal = map[string]string{theModulePath: named}

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: aRelease(t, bothHalvesManifest(), true),
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	notInstalled(t, installer, configPath)

	_, err = installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	require.NoError(t, err)
}

func TestAnIndexRowNamingAURLWithNoDigestIsNotInstalled(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)
	listLocally(t, installer, "1.0.0", "https://releases.example/spools.tar.gz", "")

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	requireCode(t, err, httpfault.CodeModuleNotOffered())
	notInstalled(t, installer, configPath)
}

func TestAPreReleaseUpdateIsNotADowngrade(t *testing.T) {
	t.Parallel()

	installer, _ := theInstaller(t, true)

	for _, version := range []string{"1.2.0-beta2", "1.2.0-beta10"} {
		listLocally(t, installer, version, aRelease(t, versioned(version), true), "")

		_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
			Module: theModulePath, Version: version,
		})
		require.NoError(t, err, version)
	}
}

func TestASwitchedOffMarketplaceNamesNoRelease(t *testing.T) {
	t.Parallel()

	market := newFakeMarketplace(t, archiveBytes(t, bothHalvesManifest()), "1.0.0")
	installer := switchedInstaller(t, market.server.URL, &memorySwitch{enabled: false, recorded: true})

	// The marketplace's own address, claimed while it is off, is refused too.
	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: market.release("1.0.0").DownloadURL,
		Sha256: market.digest, Approve: true,
	})
	requireCode(t, err, httpfault.CodeModuleSourceNotListed())
	require.Zero(t, market.lists(), "a switched-off marketplace was read")
}

// The community switch only chooses which rows the page lists. An install
// that names a hidden row is not refused, as before.
func TestTheCommunitySwitchDoesNotRefuseAMarketplaceInstall(t *testing.T) {
	t.Parallel()

	market := newFakeMarketplace(t, archiveBytes(t, bothHalvesManifest()), "1.0.0")
	installer := switchedInstaller(t, market.server.URL,
		&memorySwitch{enabled: true, recorded: true, community: false})

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", Approve: true,
	})
	require.NoError(t, err)
}

func writeIndex(t *testing.T, installer *moduleInstaller, rows ...map[string]string) {
	t.Helper()

	body, err := json.Marshal(map[string]any{"modules": rows})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(installer.core.Modules, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(installer.core.Modules, moduleIndexName), body, 0o600))
}

func TestARepeatedIndexRowWithAnotherSourceRefusesTheInstall(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)
	first, second := aRelease(t, bothHalvesManifest(), true), aRelease(t, bothHalvesManifest(), true)

	writeIndex(t, installer,
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": first},
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": second})

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", From: first,
	})
	requireCode(t, err, httpfault.CodeModuleSourceAmbiguous())
	notInstalled(t, installer, configPath)

	writeIndex(
		t,
		installer,
		map[string]string{
			"module":  theModulePath,
			"version": "1.0.0",
			"source":  first,
			"sha256":  strings.Repeat("a", 64),
		},
		map[string]string{
			"module":  theModulePath,
			"version": "1.0.0",
			"source":  first,
			"sha256":  strings.Repeat("b", 64),
		},
	)

	_, err = installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	requireCode(t, err, httpfault.CodeModuleSourceAmbiguous())
}

func TestARepeatedIndexRowWithTheSameSourceInstalls(t *testing.T) {
	t.Parallel()

	installer, _ := theInstaller(t, true)
	named := aRelease(t, bothHalvesManifest(), true)
	row := map[string]string{"module": theModulePath, "version": "1.0.0", "source": named}

	writeIndex(t, installer, row, row)

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	require.NoError(t, err)
}

// A refused downgrade changes nothing, the modules the older release
// requires included.
func TestARefusedDowngradeInstallsNoDependency(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)

	// The newer viewer requires nothing. The older one requires the reader,
	// which is not installed and which the request's plan would add.
	newer := strings.Replace(viewerManifest("^1.0"), "version: 1.0.0", "version: 2.0.0", 1)
	newer = strings.Replace(newer, "require:\n  com.github.aux.acme.reader: \"^1.0\"\n", "", 1)
	older := aRelease(t, viewerManifest("^1.0"), false)

	index := func(viewerVersion, viewerSource string) {
		writeIndex(t, installer,
			map[string]string{"module": viewerPath, "version": viewerVersion, "source": viewerSource},
			map[string]string{
				"module": readerPath, "version": "1.2.0", "source": aRelease(t, readerManifest("1.2.0"), false),
			})
	}

	index("2.0.0", aRelease(t, newer, false))
	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: viewerPath, Version: "2.0.0",
	})
	require.NoError(t, err)

	before := declaredCount(t, installer, configPath)

	index("1.0.0", older)
	_, err = installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: viewerPath, Version: "1.0.0",
		Dependencies: []httpapi.ModuleReleaseRef{{Module: readerPath, Version: "1.2.0"}},
	})
	requireCode(t, err, httpfault.CodeModuleDowngrade())
	require.Equal(t, before, declaredCount(t, installer, configPath), "a refused downgrade changed the declarations")
	require.NoDirExists(t, filepath.Join(installer.core.Modules, "reader"))
}

func declaredCount(t *testing.T, installer *moduleInstaller, configPath string) int {
	t.Helper()

	rows, err := resource.Installed(resource.Paths{File: configPath, Overlay: installer.core.Overlay})
	require.NoError(t, err)

	return len(rows)
}

func TestRepeatedIndexRowsAreCheckedForTheRequestedVersionButNotWhenEmpty(t *testing.T) {
	t.Parallel()

	installer, _ := theInstaller(t, true)
	first, second := aRelease(t, bothHalvesManifest(), true), aRelease(t, bothHalvesManifest(), true)

	writeIndex(t, installer,
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": first},
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": second})

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	requireCode(t, err, httpfault.CodeModuleSourceAmbiguous())

	// A row with no source offers nothing, so it does not make the other one
	// ambiguous.
	writeIndex(t, installer,
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": ""},
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": first})

	_, err = installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0",
	})
	require.NoError(t, err)
}

func TestARangeMatchesAnUnversionedIndexRowAndNeverAVersionedOne(t *testing.T) {
	t.Parallel()

	installer, configPath := theInstaller(t, true)
	oldest, middle := aRelease(t, versioned("1.0.0"), true), aRelease(t, versioned("1.5.0"), true)
	beta := aRelease(t, versioned("1.6.0-beta.1"), true)

	writeIndex(t, installer,
		map[string]string{"module": theModulePath, "version": "1.0.0", "source": oldest},
		map[string]string{"module": theModulePath, "version": "1.5.0", "source": middle},
		map[string]string{"module": theModulePath, "version": "1.6.0-beta.1", "source": beta})

	for _, asked := range []string{"^1.0.0", "*"} {
		_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
			Module: theModulePath, Version: asked,
		})
		requireCode(t, err, httpfault.CodeModuleNotOffered())
		notInstalled(t, installer, configPath)
	}

	held, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.5.0",
	})
	require.NoError(t, err)
	require.Equal(t, "1.5.0", held.Version)

	other, otherConfig := theInstaller(t, true)
	writeIndex(t, other, map[string]string{"module": theModulePath, "source": oldest})

	held, err = other.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "^1.0.0",
	})
	require.NoError(t, err, "a range was refused for an unversioned row")
	require.Equal(t, "1.0.0", held.Version)
	require.Equal(t, "1.0.0", declarationOf(t, other, otherConfig).Spec.Module.Version)
}

func TestAnIndexThatCannotBeReadFailsTheInstallAsItFailsTheListing(t *testing.T) {
	t.Parallel()

	market := newFakeMarketplace(t, archiveBytes(t, bothHalvesManifest()), "1.0.0")
	installer, configPath := marketInstaller(t, market.server.URL)
	require.NoError(t, os.MkdirAll(installer.core.Modules, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(installer.core.Modules, moduleIndexName), []byte("not json"), 0o600))

	_, listErr := installer.Index(t.Context(), "user:operator")
	require.Error(t, listErr)

	_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
		Module: theModulePath, Version: "1.0.0", Approve: true,
	})
	requireCode(t, err, faultCodeOf(t, listErr))
	notInstalled(t, installer, configPath)

	market.mu.Lock()
	defer market.mu.Unlock()
	require.Empty(t, market.queries, "the marketplace was asked for a release while the index was unreadable")
	require.Zero(t, market.listed)
}

func faultCodeOf(t *testing.T, err error) fault.Code {
	t.Helper()

	var raised *fault.Fault

	require.ErrorAs(t, err, &raised)

	return raised.Code()
}

func TestAnIndexRowThisServerCannotInstallFromIsNotOffered(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("a", 64)

	for name, row := range map[string]struct{ source, digest string }{
		"another scheme":                 {"ftp://host/spools.tar.gz", digest},
		"plain http to another host":     {"http://releases.example/spools.tar.gz", digest},
		"a URL that carries credentials": {"https://user:pass@host/spools.tar.gz", digest},
		"a URL with no digest":           {"https://releases.example/spools.tar.gz", ""},
		"a directory that has a digest":  {"", digest},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			installer, configPath := theInstaller(t, true)

			source := row.source
			if source == "" {
				source = aRelease(t, bothHalvesManifest(), true)
			}

			listLocally(t, installer, "1.0.0", source, row.digest)

			_, err := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
				Module: theModulePath, Version: "1.0.0", Approve: true,
			})
			requireCode(t, err, httpfault.CodeModuleNotOffered())
			notInstalled(t, installer, configPath)
		})
	}
}

func TestAnIndexRowNamingALocalArchiveIsCheckedAgainstItsDigest(t *testing.T) {
	t.Parallel()

	archive := anArchiveOf(t, aRelease(t, bothHalvesManifest(), true))
	digest, err := fileSHA256(archive)
	require.NoError(t, err)

	t.Run("the right digest installs", func(t *testing.T) {
		t.Parallel()

		installer, _ := theInstaller(t, true)
		listLocally(t, installer, "1.0.0", archive, digest)

		held, installErr := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
			Module: theModulePath, Version: "1.0.0", Approve: true,
		})
		require.NoError(t, installErr)
		require.Equal(t, "1.0.0", held.Version)
	})

	t.Run("another digest is refused", func(t *testing.T) {
		t.Parallel()

		installer, configPath := theInstaller(t, true)
		listLocally(t, installer, "1.0.0", archive, strings.Repeat("0", 64))

		_, installErr := installer.Install(t.Context(), "user:operator", httpapi.ModuleRelease{
			Module: theModulePath, Version: "1.0.0", Approve: true,
		})
		requireCode(t, installErr, httpfault.CodeModuleDigestMismatch())
		notInstalled(t, installer, configPath)
	})
}
