package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/prusa3d/prusa-connect/internal/app/builtin"
	"github.com/prusa3d/prusa-connect/internal/app/config"
	"github.com/prusa3d/prusa-connect/internal/app/moduledeps"
	"github.com/prusa3d/prusa-connect/internal/betaportal"
	"github.com/prusa3d/prusa-connect/internal/extension/registry"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
)

// A disk storage lets a caller write files, so its directory must stay clear
// of the places this server reads its own configuration, modules and
// credentials from. These are the ways a storage directory can relate to one
// of those places.
const (
	overlapIs     = "is"
	overlapHolds  = "holds"
	overlapInside = "is inside"
)

// ownedPath is one place this server keeps its own files. what names it in a
// refusal, and has to be safe to show to the caller.
type ownedPath struct {
	what string
	path string
}

// ownedPaths is every place the server keeps its own files. A tree is a
// directory with everything under it. A file is one file, and its directory
// and the directories above it are what a storage must not be.
type ownedPaths struct {
	trees []ownedPath
	files []ownedPath
}

// tree adds a directory with everything under it. An empty path adds nothing,
// because the working directory is what an empty path would resolve to.
func (o *ownedPaths) tree(what, path string) {
	if strings.TrimSpace(path) != "" {
		o.trees = append(o.trees, ownedPath{what: what, path: strings.TrimSpace(path)})
	}
}

// file adds one file. An empty path adds nothing.
func (o *ownedPaths) file(what, path string) {
	if strings.TrimSpace(path) != "" {
		o.files = append(o.files, ownedPath{what: what, path: strings.TrimSpace(path)})
	}
}

// serverOwnedPaths is the one place a path the server owns is added. The paths
// come from the functions that open them, so a place moved there is moved here
// too.
func serverOwnedPaths(core config.Core, configPath string) ownedPaths {
	var owned ownedPaths

	owned.tree("core.modules", core.Modules)
	owned.tree("the module data folder", moduleDataRoot(core))

	for _, dir := range core.ModulesLocal {
		owned.tree("a folder in core.modules_local", dir)
	}

	owned.tree("the upgrade folder", filepath.Dir(upgradeJournalPath(core)))
	owned.tree("the printer thumbnail folder", thumbnailDiskPath(core))
	owned.tree("the certificates folder", certsPath(configPath))

	addIndexSources(&owned, core)

	owned.file("core.overlay", core.Overlay)
	owned.file("the module lock file", moduledeps.LockPath(core.Overlay))
	owned.file("the safe mode marker", safeModeMarker(core.Overlay))
	owned.file("the pairing file", betaportal.Path(core.Overlay))
	owned.file("the crash log", crashLogPath(core))
	owned.file("the setup file", config.SetupFile(configPath))
	owned.file("the first run file", firstRunPath(configPath))
	owned.file("the first run failure file", failurePath(configPath))
	owned.file("the setup history file", wizardHistoryPath(configPath))
	owned.file("the earlier pairing file", betaportal.EarlierPath(configPath))
	owned.file("the configuration file", configPath)
	owned.file("core.authz.database", core.Authz.Database)
	owned.file("core.auth.accounts", core.Auth.Accounts)
	owned.file("the API certificate", core.API.TLS.Certificate)
	owned.file("the API certificate key", core.API.TLS.Key)

	if binary, err := os.Executable(); err == nil {
		owned.file("the server binary", binary)
	}

	return owned
}

// addIndexSources adds each local source a row of the module index names. The
// index is read on every call, so a row added later counts the next time a
// storage is checked. An index that cannot be read adds nothing.
func addIndexSources(owned *ownedPaths, core config.Core) {
	if strings.TrimSpace(core.Modules) == "" {
		return
	}

	rows, err := readModuleIndex(filepath.Join(core.Modules, moduleIndexName))
	if err != nil {
		return
	}

	for _, row := range rows {
		switch {
		case isRemote(row.Source):
		case strings.HasSuffix(strings.ToLower(strings.TrimSpace(row.Source)), archiveSuffix):
			owned.file("a source in the module index", row.Source)
		default:
			owned.tree("a source in the module index", row.Source)
		}
	}
}

// storageOverlapError is a storage directory that clashes with a place the server
// owns. Its text names the directory as the caller wrote it and the label of
// the owned place, and never the resolved path of that place.
type storageOverlapError struct {
	dir   string
	how   string
	what  string
	owned string
}

func (e *storageOverlapError) Error() string {
	return strconv.Quote(e.dir) + " " + e.how + " " + e.what
}

// overlap reports whether dir is, holds or lies inside a place the server
// owns. It creates nothing: a directory that does not exist yet is judged
// through its nearest existing parent, and what is missing below it is kept as
// written. A folder beside an owned file, or beside an owned tree, is allowed.
func (o *ownedPaths) overlap(dir string) error {
	target, err := resolveLoosely(dir)
	if err != nil {
		return fmt.Errorf("the directory %s cannot be checked: %w", strconv.Quote(dir), err)
	}

	target = strings.ToLower(target)

	for _, owned := range o.trees {
		place := ownedPlace(owned.path)

		switch {
		case place == target:
			return &storageOverlapError{dir: dir, how: overlapIs, what: owned.what, owned: place}
		case within(target, place):
			return &storageOverlapError{dir: dir, how: overlapInside, what: owned.what, owned: place}
		case within(place, target):
			return &storageOverlapError{dir: dir, how: overlapHolds, what: owned.what, owned: place}
		}
	}

	for _, owned := range o.files {
		place := ownedPlace(owned.path)

		if within(place, target) {
			return &storageOverlapError{dir: dir, how: overlapHolds, what: owned.what, owned: place}
		}
	}

	return nil
}

// ownedPlace is an owned path made absolute with its links followed. A path
// that cannot be followed is compared as written, so an owned path that
// cannot be read never lets a storage through by being unresolvable.
func ownedPlace(path string) string {
	resolved, err := resolveLoosely(path)
	if err != nil {
		resolved, err = filepath.Abs(path)
		if err != nil {
			resolved = filepath.Clean(path)
		}
	}

	return strings.ToLower(resolved)
}

// resolveLoosely makes path absolute and follows every link in the part that
// exists. The part below the first missing folder is appended unchanged. A
// filesystem that ignores case is covered by the caller, which compares in
// lower case.
func resolveLoosely(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	missing := ""

	for existing := absolute; ; {
		resolved, evalErr := filepath.EvalSymlinks(existing)
		if evalErr == nil {
			return filepath.Join(resolved, missing), nil
		}

		if !errors.Is(evalErr, fs.ErrNotExist) {
			return "", evalErr
		}

		parent := filepath.Dir(existing)
		if parent == existing {
			return absolute, nil
		}

		missing = filepath.Join(filepath.Base(existing), missing)
		existing = parent
	}
}

// within reports whether child is parent or lies below it, by path elements and
// never by text prefix, so /data/store does not lie inside /data/stor.
func within(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)

	return err == nil && filepath.IsLocal(rel)
}

// storageGuard refuses a disk storage whose directory overlaps a place the
// server owns. The resource API runs it as the validator, before anything is
// written, and the resource host runs it before a storage is built, so a
// declaration read from a file is judged too.
type storageGuard struct {
	core       config.Core
	configPath string
	log        *slog.Logger
	// types is the table of types compiled into this binary. A storage of any
	// other type is run by a module, which keeps its own files, and is not
	// judged here. Nil judges every storage.
	types *registry.Registry
}

// check judges every directory a storage declaration names. It returns the
// settings key of the first one that overlaps.
func (g storageGuard) check(
	ctx context.Context, instance ref.Ref, typeName string, settings json.RawMessage,
) (string, error) {
	if instance.Kind() != ref.KindStorage || !g.compiledIn(instance.Kind(), typeName) {
		return "", nil
	}

	directories := builtin.StorageDirectories(settings)
	if len(directories) == 0 {
		return "", nil
	}

	owned := serverOwnedPaths(g.core, g.configPath)

	for _, entry := range directories {
		err := owned.overlap(entry.Dir)
		if err == nil {
			continue
		}

		attrs := []any{"resource", instance.String(), "directory", entry.Dir, "reason", err.Error()}
		if clash, ok := errors.AsType[*storageOverlapError](err); ok {
			attrs = append(attrs, "owned", clash.owned)
		}

		g.log.WarnContext(ctx, "a storage directory overlaps a place this server keeps its own files", attrs...)

		return entry.Key, err
	}

	return "", nil
}

// compiledIn reports whether the type is one this binary implements.
func (g storageGuard) compiledIn(kind ref.Kind, typeName string) bool {
	if g.types == nil {
		return true
	}

	_, err := g.types.Lookup(kind, typeName)

	return err == nil
}

// refuse is the check the resource host makes before it builds a storage.
func (g storageGuard) refuse(
	ctx context.Context, instance ref.Ref, typeName string, settings json.RawMessage,
) error {
	_, err := g.check(ctx, instance, typeName, settings)

	return err
}

// Validate is the check the resource API makes before it writes a declaration.
func (g storageGuard) Validate(
	ctx context.Context, instance ref.Ref, typeName string, settings json.RawMessage,
) error {
	key, err := g.check(ctx, instance, typeName, settings)
	if err != nil {
		return httpfault.RequestInvalid("body.config."+key,
			"a directory apart from the ones this server keeps its own files in", err.Error())
	}

	return nil
}
