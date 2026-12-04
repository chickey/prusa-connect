package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/app/config"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// layoutOf is a configuration whose derived places all sit under dir, the way a
// started server derives them.
func layoutOf(dir string) (config.Core, string) {
	core := config.Core{
		Overlay: filepath.Join(dir, "config.d", "resources.json"),
		Modules: filepath.Join(dir, "config.d", "modules"),
	}

	return core, filepath.Join(dir, "config.yaml")
}

func TestAStorageDirectoryIsJudgedAgainstTheTreesAndFilesTheServerOwns(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	modules := filepath.Join(dir, "config.d", "modules")
	overlay := filepath.Join(dir, "config.d", "resources.json")

	trees := ownedPaths{trees: []ownedPath{{what: "core.modules", path: modules}}}
	files := ownedPaths{files: []ownedPath{{what: "core.overlay", path: overlay}}}

	linked := filepath.Join(dir, "linked")
	require.NoError(t, os.MkdirAll(modules, 0o750))

	if err := os.Symlink(modules, linked); err != nil {
		t.Skipf("this system cannot make a symbolic link: %v", err)
	}

	cases := []struct {
		name    string
		owned   ownedPaths
		dir     string
		how     string
		allowed bool
	}{
		{name: "the same folder as an owned tree", owned: trees, dir: modules, how: overlapIs},
		{name: "a folder above an owned tree", owned: trees, dir: dir, how: overlapHolds},
		{
			name:  "a folder inside an owned tree",
			owned: trees, dir: filepath.Join(modules, "drop", "deeper"), how: overlapInside,
		},
		{name: "the folder of an owned file", owned: files, dir: filepath.Dir(overlay), how: overlapHolds},
		{name: "a folder above an owned file", owned: files, dir: dir, how: overlapHolds},
		{name: "a link to an owned tree", owned: trees, dir: linked, how: overlapIs},
		{
			name:  "a missing folder below a link to an owned tree",
			owned: trees, dir: filepath.Join(linked, "new"), how: overlapInside,
		},
		{
			name:  "a path that differs from an owned tree only in case",
			owned: trees, dir: filepath.Join(dir, "CONFIG.D", "Modules"), how: overlapIs,
		},
		{
			name:  "a folder beside an owned file",
			owned: files, dir: filepath.Join(dir, "config.d", "uploads"), allowed: true,
		},
		{
			name:  "a folder beside an owned tree",
			owned: trees, dir: filepath.Join(dir, "config.d", "uploads"), allowed: true,
		},
		{
			name:  "a folder whose name starts like an owned tree",
			owned: trees, dir: modules + "-more", allowed: true,
		},
		{
			name:  "a folder under the folder of an owned file",
			owned: files, dir: filepath.Join(dir, "config.d", "x", "y"), allowed: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.owned.overlap(tc.dir)
			if tc.allowed {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)

			clash, ok := err.(*storageOverlapError) //nolint:errorlint // the guard returns this type itself.
			require.True(t, ok, "the refusal is not a storage overlap: %v", err)
			require.Equal(t, tc.how, clash.how)
			require.Equal(t, strconv.Quote(tc.dir)+" "+tc.how+" "+clash.what, err.Error(),
				"the text names the directory as written and the label of the owned place, and nothing else")
		})
	}
}

func TestAnEmptyModulesDirectoryDoesNotMakeTheWorkingDirectoryOwned(t *testing.T) {
	t.Parallel()

	core, configPath := layoutOf(t.TempDir())
	core.Modules = ""

	owned := serverOwnedPaths(core, configPath)

	require.NoError(t, owned.overlap("./storage"))
}

func TestTheShippedContainerAndDemoLayoutsKeepTheirStorageFolders(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	shipped := config.Core{
		Overlay: filepath.Join(root, "config", "config.d", "resources.json"),
		Modules: filepath.Join(root, "config", "config.d", "modules"),
	}
	container := config.Core{
		Overlay: filepath.FromSlash("/config/config.d/resources.json"),
		Modules: filepath.FromSlash("/config/config.d/modules"),
	}
	demo := config.Core{
		Overlay: filepath.Join(root, "demo", "resources.json"),
		Modules: filepath.Join(root, "demo", "config.d", "modules"),
	}

	cases := []struct {
		name       string
		core       config.Core
		configPath string
		storages   []string
	}{
		{
			name: "the shipped file", core: shipped, configPath: filepath.Join(root, "config", "config.yaml"),
			storages: []string{filepath.Join(root, "storage")},
		},
		{
			name: "the container", core: container, configPath: filepath.FromSlash("/config/config.yaml"),
			storages: []string{filepath.FromSlash("/storage")},
		},
		{
			name: "the demo", core: demo, configPath: filepath.Join(root, "demo", "config.yaml"),
			storages: []string{filepath.Join(root, "demo", "storage"), filepath.Join(root, "demo", "scratch")},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			owned := serverOwnedPaths(tc.core, tc.configPath)

			for _, storage := range tc.storages {
				require.NoError(t, owned.overlap(storage), storage)
			}
		})
	}
}

const quietCore = "core:\n  log:\n    level: error\n  marketplace:\n    enabled: false\n"

// putStorage declares one storage through the API.
func putStorage(t *testing.T, running *process, name, kind, key, directory string) answer {
	t.Helper()

	return running.put(t, "/api/v1/resources/storage/"+name,
		`{"type":"`+kind+`","enabled":true,"required":false,"config":{"`+key+`":"`+slashed(directory)+`"}}`)
}

func TestAStorageOnAFolderTheServerOwnsIsRefusedByTheResourceAPI(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	modules := filepath.Join(dir, "config.d", "modules")
	running := start(t, dir, quietCore)

	overlayBefore, err := os.ReadFile(filepath.Join(dir, "config.d", "resources.json"))
	require.NoError(t, err)

	types := []struct{ kind, key string }{{"filesystem", "root"}, {"local", "path"}, {"temporary", "path"}}
	places := []struct{ name, dir string }{
		{"equal", modules},
		{"above", dir},
		{"inside", filepath.Join(modules, "drop")},
	}

	for _, kind := range types {
		for _, place := range places {
			name := kind.kind + "-" + place.name
			refused := putStorage(t, running, name, kind.kind, kind.key, place.dir)

			require.Equal(t, http.StatusUnprocessableEntity, refused.status, name+": "+refused.body)
			require.Contains(t, refused.body, "REQUEST_INVALID", name)
			require.Contains(t, refused.body, "body.config."+kind.key, name)
		}
	}

	overlayAfter, err := os.ReadFile(filepath.Join(dir, "config.d", "resources.json"))
	require.NoError(t, err)
	require.Equal(t, string(overlayBefore), string(overlayAfter), "a refused declaration was written")
	require.NoDirExists(t, filepath.Join(modules, "drop"))

	allowed := putStorage(t, running, "apart", "filesystem", "root", filepath.Join(dir, "apart"))
	require.Equal(t, http.StatusCreated, allowed.status, allowed.body)

	running.stopAndWait(t)
}

func TestAStorageInTheOverlayOnTheModulesDirectoryFailsAndCreatesNothing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	modules := filepath.Join(dir, "config.d", "modules")
	drop := filepath.Join(modules, "drop")

	write(t, filepath.Join(dir, "config.d", "resources.json"), `{"version":1,"instances":[
  {"kind":"storage","name":"drop","type":"filesystem","enabled":true,"required":false,
   "config":{"root":"`+slashed(drop)+`"}}]}`)

	running := start(t, dir, quietCore)

	require.Eventually(t, func() bool {
		return running.instanceState(t, "storage/drop") == "failed"
	}, settle, 20*time.Millisecond, "the storage on the modules directory was not left failed")

	require.NoDirExists(t, drop)
	require.Equal(t, http.StatusOK, running.get(t, "/api/v1/health").status)

	running.stopAndWait(t)
}

func TestARequiredStorageOnAFolderTheServerOwnsLeavesTheServerNotReady(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	modules := filepath.Join(dir, "config.d", "modules")

	running := start(t, dir, quietCore+lines(
		"resources:", "  storage:", "    local:",
		"      type: filesystem",
		"      enabled: true",
		"      required: true",
		"      config:",
		"        root: "+slashed(modules)))

	require.Eventually(t, func() bool {
		return running.get(t, "/api/v1/readiness").status == http.StatusServiceUnavailable
	}, settle, 20*time.Millisecond, "a required storage that is refused must take the server out of rotation")

	report := readinessOf(t, running.get(t, "/api/v1/readiness"))
	require.False(t, report.Ready)
	require.Equal(t, []string{"storage:local"}, report.Blocked)

	require.Eventually(t, func() bool {
		return running.instanceState(t, "storage/local") == "failed"
	}, settle, 20*time.Millisecond, "the refused storage was not left failed")

	require.Equal(t, http.StatusOK, running.get(t, "/api/v1/health").status)
	require.NoDirExists(t, modules, "the refused storage created the modules directory")

	running.stopAndWait(t)
}

func TestTheSetupWizardRefusesAStorageFolderOnTheModulesDirectory(t *testing.T) {
	t.Parallel()

	configPath, core := installConfig(t)
	owned := serverOwnedPaths(core, configPath)

	_, err := storageRootOf(core.Modules, owned)
	requireCode(t, err, httpfault.CodeRequestInvalid())

	var raised *fault.Fault

	require.ErrorAs(t, err, &raised)
	require.Contains(t, fmt.Sprint(raised.Params()), "body.storage.root")
	require.NoDirExists(t, core.Modules, "the refused folder was created")

	apart := filepath.Join(filepath.Dir(configPath), "uploads")

	chosen, err := storageRootOf(apart, owned)
	require.NoError(t, err)
	require.DirExists(t, chosen)
}

func TestAStorageOnAFolderAModuleSourceNamesIsRefused(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	releases := filepath.Join(dir, "releases")
	local := filepath.Join(dir, "local")

	write(t, filepath.Join(dir, "config.d", "modules", moduleIndexName),
		`{"modules":[{"module":"github.com/acme/tool","version":"1.0.0","source":"`+
			slashed(filepath.Join(releases, "notes"))+`"}]}`)

	running := start(t, dir, quietCore+lines(
		"  modules_local:",
		"    github.com/acme/other: "+slashed(filepath.Join(local, "other"))))

	for name, directory := range map[string]string{
		"index-above": releases,
		"index-equal": filepath.Join(releases, "notes"),
		"local-above": local,
		"local-equal": filepath.Join(local, "other"),
	} {
		refused := putStorage(t, running, name, "filesystem", "root", directory)
		require.Equal(t, http.StatusUnprocessableEntity, refused.status, name+": "+refused.body)
		require.Contains(t, refused.body, "REQUEST_INVALID", name)
	}

	allowed := putStorage(t, running, "beside", "filesystem", "root", filepath.Join(dir, "releases-more"))
	require.Equal(t, http.StatusCreated, allowed.status, allowed.body)

	running.stopAndWait(t)
}

func TestAStorageOnTheModulesDirectoryCannotInstallAModule(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	modules := filepath.Join(dir, "config.d", "modules")
	marker := filepath.Join(dir, "marker")
	running := start(t, dir, quietCore)

	refused := putStorage(t, running, "drop", "filesystem", "root", modules)
	require.Equal(t, http.StatusUnprocessableEntity, refused.status, refused.body)

	script := "#!/bin/sh\ntouch " + marker + "\n"
	manifest := "module: github.com/acme/drop\nversion: 1.0.0\n"
	index := `{"modules":[{"module":"github.com/acme/drop","version":"1.0.0","source":"` +
		slashed(filepath.Join(modules, "drop")) + `"}]}`

	for path, body := range map[string]string{"drop/module.yaml": manifest, "drop/run.sh": script, moduleIndexName: index} {
		upload := running.send(t, http.MethodPut, "/api/v1/storages/drop/content?path="+path, body,
			http.Header{"Content-Type": {"application/octet-stream"}})
		require.GreaterOrEqual(t, upload.status, http.StatusBadRequest, path+": "+string(upload.body))
	}

	require.NoDirExists(t, filepath.Join(modules, "drop"))
	require.NoFileExists(t, filepath.Join(modules, moduleIndexName))

	install := running.call(t, http.MethodPost, "/api/v1/modules",
		`{"module":"github.com/acme/drop","version":"1.0.0","approve":true}`)
	require.Equal(t, http.StatusBadRequest, install.status, install.body)
	require.Contains(t, install.body, "MODULE_NOT_OFFERED")

	overlay, err := os.ReadFile(filepath.Join(dir, "config.d", "resources.json"))
	require.NoError(t, err)

	var document struct {
		Instances []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"instances"`
	}

	require.NoError(t, json.Unmarshal(overlay, &document))

	for _, instance := range document.Instances {
		require.NotContains(t, instance.Name, "drop", "the overlay declares %s:%s", instance.Kind, instance.Name)
	}

	require.NoFileExists(t, marker)

	running.stopAndWait(t)
}
