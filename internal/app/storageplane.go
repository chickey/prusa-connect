package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
	"github.com/prusa3d/prusa-connect/internal/printfile"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
	"github.com/prusa3d/prusa-connect/sdk/storageapi"
)

var _ httpapi.Storages = storagePlane{}

// storagePlane is the server's own storage as a transport sees it: the
// authorization decision, then the supervised call.
//
// The decision always comes first, so a refused caller learns nothing about
// what a storage holds. The resource store takes the same order
// (internal/app/resource/access.go).
type storagePlane struct {
	graph  *authz.Store
	stores stores

	// previews holds what was read out of the files a caller already asked
	// about, so a page that shows a folder does not reopen every file each time
	// it refreshes. It is in memory and never on disk.
	previews *previewCache

	// incoming writes the temporary copies. A plane built without one writes
	// them all the same and deletes none.
	incoming *incomingCopies

	// analysis asks the module that reads a file's type before the core
	// reads the file itself. A plane built without one reads every file
	// itself.
	analysis *fileAnalysis

	// names holds a name from the taken-name check until its write or move
	// is done (ADR-20261113-4ds rule 3). A plane built without one does not
	// serialise them.
	names *nameLocks
}

// nameLocks serialises the work on one name in one storage. A name is held
// while anyone wants it and is forgotten after, so the map stays as small as
// the work in flight.
//
// The lock is in-process because one server owns the storage. If several
// processes ever write one storage, a provider-level create-only write
// (RENAME_NOREPLACE) has to replace it.
type nameLocks struct {
	mu   sync.Mutex
	held map[string]*nameLock
}

type nameLock struct {
	// turn has room for one holder. A channel and not a mutex, so a caller
	// that gives up waiting returns with its context.
	turn  chan struct{}
	wants int
}

// lock holds every path of one storage and answers the release. It takes them
// in sorted order, so two moves that cross each other cannot each hold the
// name the other waits for. A key ignores case, because a disk that ignores
// case writes both spellings to one file.
func (l *nameLocks) lock(ctx context.Context, storage string, paths ...string) (func(), error) {
	if l == nil {
		return func() {}, nil
	}

	keys := make([]string, 0, len(paths))
	for _, path := range paths {
		keys = append(keys, storage+"\x00"+strings.ToLower(path))
	}

	slices.Sort(keys)
	keys = slices.Compact(keys)

	held := make([]string, 0, len(keys))
	release := func() {
		for _, key := range held {
			l.leave(key, true)
		}
	}

	for _, key := range keys {
		turn := l.want(key)

		select {
		case turn <- struct{}{}:
			held = append(held, key)
		case <-ctx.Done():
			l.leave(key, false)
			release()

			return nil, ctx.Err()
		}
	}

	return release, nil
}

func (l *nameLocks) want(key string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.held == nil {
		l.held = map[string]*nameLock{}
	}

	entry := l.held[key]
	if entry == nil {
		entry = &nameLock{turn: make(chan struct{}, 1)}
		l.held[key] = entry
	}

	entry.wants++

	return entry.turn
}

func (l *nameLocks) leave(key string, holding bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry := l.held[key]
	if holding {
		<-entry.turn
	}

	entry.wants--
	if entry.wants == 0 {
		delete(l.held, key)
	}
}

// refuseClimb refuses a path carrying a ".." segment, in either spelling of a
// separator.
//
// The provider does not refuse one. storageapi.CleanRelPath normalises "\" to
// "/" and then resolves "..\..\etc\passwd" to "etc/passwd" inside the store.
// Nothing escapes, but the caller silently gets a different path from the one
// it asked for, and a refusal is better than that. This check reads a path
// the way the provider does: a split on "/" alone would let the backslash
// spelling through.
func refuseClimb(instance, name string) error {
	for segment := range strings.SplitSeq(strings.ReplaceAll(name, `\`, "/"), "/") {
		if segment != ".." {
			continue
		}

		return fault.StorageInvalidPath.
			New("the path leaves the storage it names").
			With(fault.StringParam("storage_id", instance), fault.StringParam("path", name)).
			Wrap(storageapi.ErrInvalidPath)
	}

	return nil
}

// canonical is the path the provider will act on: refuseClimb on the raw input,
// because cleaning resolves a ".." it must refuse, then storageapi.CleanRelPath.
// Every later check reads the canonical form, so a spelling the provider
// normalises, such as "x.gcode/", cannot pass a check as a different name. The
// storage root is refused: no write or move names it.
func canonical(storage, raw string) (string, error) {
	if err := refuseClimb(storage, raw); err != nil {
		return "", err
	}

	clean := storageapi.CleanRelPath(raw)
	if clean == "" {
		return "", fault.StorageInvalidPath.
			New("the path names the storage root").
			With(fault.StringParam("storage_id", storage), fault.StringParam("path", raw)).
			Wrap(storageapi.ErrInvalidPath)
	}

	return clean, nil
}

// refuseTaken refuses a write or a move onto a path that already holds an
// entry. A file there is replaced only when the caller said replace. A folder
// is never replaced and never replaces a file, and has a code of its own, so a
// client does not offer a replace that can only be refused again
// (ADR-20261113-4ds rule 2).
//
// A name the store holds nothing under reads as free: the SDK contract answers
// it with storageapi.ErrInvalidPath, a disk store adds os.ErrNotExist, and a
// path through a file is a bare ENOTDIR. The write that follows refuses an
// invalid name with 400 core.storage/INVALID_PATH.
//
// source is the entry a move takes the name from, and the zero FileInfo for a
// write. Finding the source itself at path is no taken name.
func (p storagePlane) refuseTaken(
	ctx context.Context, storage, path string, replace bool, source storageapi.FileInfo,
) error {
	info, err := p.stores.Stat(ctx, storage, path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, storageapi.ErrInvalidPath) ||
		errors.Is(err, syscall.ENOTDIR) {
		return nil
	}

	if err != nil {
		return err
	}

	if source.Path != "" {
		same, listErr := p.sameEntry(ctx, storage, source.Path, path)
		if listErr != nil || same {
			return listErr
		}
	}

	if info.IsDir || source.IsDir {
		return fault.StorageFolderNameTaken.
			New("a folder holds that name, or a folder is moved onto a file").
			With(fault.StringParam("storage_id", storage), fault.StringParam("path", path))
	}

	if replace {
		return nil
	}

	return fault.StorageFileNameTaken.
		New("the storage already holds a file of that name").
		With(fault.StringParam("storage_id", storage), fault.StringParam("path", path))
}

// sameEntry reports whether a move's target, which a stat found, is the
// move's source. A disk that ignores case (FAT, exFAT, NTFS, APFS) finds
// "Benchy.gcode" under "benchy.gcode", so a rename that changes only the case
// meets its own source. A stat answers the name it was asked, so the folder's
// listing decides: a disk that keeps case lists both names, and a disk that
// ignores case lists one. Only a rename inside one folder that changes only
// the case reads the listing.
func (p storagePlane) sameEntry(ctx context.Context, storage, from, to string) (bool, error) {
	folder, name := splitPath(to)
	if source, own := splitPath(from); source != folder || !strings.EqualFold(own, name) {
		return false, nil
	}

	listed, err := p.stores.List(ctx, storage, folder)
	if err != nil {
		return false, err
	}

	for _, entry := range listed {
		if entry.Name == name {
			return false, nil
		}
	}

	return true, nil
}

// splitPath is a canonical path's folder, empty for the root, and its name.
func splitPath(p string) (string, string) {
	folder, name, found := strings.CutLast(p, "/")
	if !found {
		return "", p
	}

	return folder, name
}

// refuseHead refuses a body on its way to a print name whose head is not
// G-code (ADR-20261113-4ds rule 5). It reads the head before anything is
// written, so a refused file leaves nothing on disk, and returns a reader that
// gives the head back in front of the rest of the body.
func refuseHead(storage, path string, body io.Reader) (io.Reader, error) {
	head := make([]byte, printfile.HeadSize)

	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		// The mapping a failure inside the provider's copy takes, so a body over
		// the upload bound is still the published 413.
		return nil, stagingFault(storage, path, "save", err)
	}

	head = head[:n]

	if !printfile.HeadLooksPrintable(head) {
		return nil, fault.StorageNotAPrintFile.
			New("the file has a print extension but does not start like G-code").
			With(fault.StringParam("storage_id", storage), fault.StringParam("path", path))
	}

	return io.MultiReader(bytes.NewReader(head), body), nil
}

// refuseNotPrintContent refuses a stored file sent to a printer under a print
// extension its stored name does not have, when its head is not G-code
// (ADR-20261113-4ds rule 6). A file stored under a print name keeps sending:
// it was checked on upload, or stored before uploads were checked.
func refuseNotPrintContent(ctx context.Context, upload httpapi.DeviceUpload, content connectorapi.Content) error {
	if printfile.IsPrintName(upload.Source) || !printfile.IsPrintName(upload.Path) {
		return nil
	}

	reader, err := content.Open(ctx, 0)
	if err != nil {
		return fmt.Errorf("open %s for its head: %w", upload.Source, err)
	}

	defer func() { _ = reader.Close() }() // read only; nothing to flush

	_, err = refuseHead(upload.Storage, upload.Source, reader)

	return err
}

// permit refuses the caller before any storage is touched.
//
// The two actions a storage's contents take are separate from the three that
// cover an instance's declaration. Configuring a storage is permission to say
// where it points. Reading one is permission to see what somebody put in it.
// Each route below names the action it takes, so a reader and internal/arch's
// reachability gate see the same answer.
//
// A grant is held on the storage kind and not on one instance, so these are
// all-or-nothing across a deployment's storages. A per-instance boundary would
// be a change to the graph and not to this file.
func (p storagePlane) permit(ctx context.Context, principal string, action authz.Action) error {
	return permitStorageContents(ctx, p.graph, principal, action)
}

// permitStorageContents is the one check a storage's contents take, wherever
// they are reached from.
//
// It is a function and not a method because the storage routes are not the only
// way into a storage's bytes. Putting a file on a printer reads one too, and
// that path is a printer operation on a different plane. Both call this one
// check.
func permitStorageContents(
	ctx context.Context, graph *authz.Store, principal string, action authz.Action,
) error {
	who, err := authz.ParseSubject(principal)
	if err != nil {
		return fmt.Errorf("read the caller's principal: %w", err)
	}

	object, err := authz.NewObject(authz.TypeResourceKind, ref.KindStorage.String())
	if err != nil {
		return fmt.Errorf("name the storage kind: %w", err)
	}

	// Require and not Can, so the refusal is the graph's own and reads the
	// same as every other one. The object it names is the storage kind, where
	// the grant is held.
	if requireErr := graph.Require(ctx, who, action, object); requireErr != nil {
		return requireErr //nolint:wrapcheck // the graph's refusal is what the caller is owed.
	}

	return nil
}

// List returns the storages that are declared and running.
func (p storagePlane) List(ctx context.Context, principal string) ([]httpapi.Storage, error) {
	if err := p.permit(ctx, principal, authz.ActionReadStorage); err != nil {
		return nil, err
	}

	names := p.stores.Serving()
	slices.Sort(names)

	out := make([]httpapi.Storage, 0, len(names))

	for _, name := range names {
		caps, err := p.stores.capabilitiesOf(ctx, name)
		if err != nil {
			// A storage that stopped between Serving and this call is left out,
			// because every operation on it would fail.
			continue
		}

		label, err := p.stores.displayNameOf(ctx, name)
		if err != nil {
			label = name
		}

		allowed, err := p.stores.allowedExtensionsOf(ctx, name)
		if err != nil {
			continue
		}

		out = append(out, httpapi.Storage{
			Name: name, DisplayName: label,
			Browse: caps.Browse, Write: caps.Write,
			Move: caps.Rename, Ranges: caps.Range, DownloadURL: caps.DownloadURL,
			AllowedExtensions: allowed,
		})
	}

	return out, nil
}

// Files returns one directory of a storage.
func (p storagePlane) Files(
	ctx context.Context, principal string, storage string, path string,
) ([]httpapi.StorageEntry, error) {
	if err := p.permit(ctx, principal, authz.ActionReadStorage); err != nil {
		return nil, err
	}

	if err := refuseClimb(storage, path); err != nil {
		return nil, err
	}

	entries, err := p.stores.List(ctx, storage, path)
	if err != nil {
		return nil, err
	}

	out := make([]httpapi.StorageEntry, 0, len(entries))
	for _, entry := range entries {
		// The temporary copies are files on their way to a printer, and not
		// files anybody keeps here.
		if entry.IsDir && isIncoming(entry.Path) {
			continue
		}

		rendered := entryOf(entry)
		// A folder row states how many entries are inside it, and that needs
		// a listing of the folder.
		// ponytail: one readdir per folder on the page, so a directory of a
		// hundred folders is a hundred readdirs. A count on storageapi.FileInfo
		// would avoid it, and every module author would then have to fill it.
		if entry.IsDir {
			held, listErr := p.stores.List(ctx, storage, entry.Path)
			if listErr == nil {
				count := len(held)
				rendered.Entries = &count
			}
		}

		out = append(out, rendered)
	}

	return out, nil
}

// Stat describes one entry. For a file a slicer wrote it opens the file and
// reads a bounded part of it, which is where the print details come from.
func (p storagePlane) Stat(
	ctx context.Context, principal string, storage string, path string,
) (httpapi.StorageEntry, error) {
	if err := p.permit(ctx, principal, authz.ActionReadStorage); err != nil {
		return httpapi.StorageEntry{}, err
	}

	if err := refuseClimb(storage, path); err != nil {
		return httpapi.StorageEntry{}, err
	}

	info, err := p.stores.Stat(ctx, storage, path)
	if err != nil {
		return httpapi.StorageEntry{}, err
	}

	entry := entryOf(info)
	found, analysis := p.preview(ctx, storage, info, analysisWaitOf(ctx, analysisDetailWait))
	entry.Print = detailsOf(found)
	entry.Analysis = analysis

	return entry, nil
}

// Open returns one file for reading, and what a download needs to describe it.
func (p storagePlane) Open(
	ctx context.Context, principal string, storage string, path string,
) (httpapi.Object, error) {
	if err := p.permit(ctx, principal, authz.ActionReadStorage); err != nil {
		return httpapi.Object{}, err
	}

	if err := refuseClimb(storage, path); err != nil {
		return httpapi.Object{}, err
	}

	// Stat first: a directory has no bytes to serve, and a failed read would
	// show that only after the response has started.
	info, err := p.stores.Stat(ctx, storage, path)
	if err != nil {
		return httpapi.Object{}, err
	}

	if info.IsDir {
		return httpapi.Object{}, stagingFault(storage, path, "open",
			fmt.Errorf("%w: %q names a directory", ErrStorageCannotRead, path))
	}

	file, err := p.stores.Open(ctx, storage, path)
	if err != nil {
		return httpapi.Object{}, err
	}

	return httpapi.Object{
		Name:     info.Name,
		Modified: time.Unix(info.MTime, 0),
		Content:  file,
	}, nil
}

// DownloadURL returns a URL a client can fetch one file from directly, when
// the storage hands one out. ok is false for a storage that does not, and the
// caller then reads the file through Open.
//
// It is checked the same way Open is, permission first, so the URL goes only
// to a caller that may read the file. A folder has no URL.
func (p storagePlane) DownloadURL(
	ctx context.Context, principal string, storage string, path string,
) (string, bool, error) {
	if err := p.permit(ctx, principal, authz.ActionReadStorage); err != nil {
		return "", false, err
	}

	if err := refuseClimb(storage, path); err != nil {
		return "", false, err
	}

	// The capability is read first because it costs no I/O, so a download from
	// a storage that presigns nothing pays no extra stat.
	caps, err := p.stores.capabilitiesOf(ctx, storage)
	if err != nil {
		return "", false, err
	}

	if !caps.DownloadURL {
		return "", false, nil
	}

	info, err := p.stores.Stat(ctx, storage, path)
	if err != nil {
		return "", false, err
	}

	if info.IsDir {
		return "", false, nil
	}

	return p.stores.downloadURL(ctx, storage, path)
}

// Save writes a stream into a storage. A taken name is refused unless replace
// is set, and a print file's head is checked before anything is written.
func (p storagePlane) Save(
	ctx context.Context, principal string, storage string, path string, body io.Reader, replace bool,
) (httpapi.SaveResult, error) {
	return p.save(ctx, principal, storage, path, body, replace, true)
}

// saveForModule is the write a module makes through storageapi.MethodWrite.
// It asks nothing about the name and reads no content: the SDK contract says
// a write replaces, and a module gains no new error (ADR-20261113-4ds rules 4
// and 5). The storage root it is refused was never a name a write could take.
func (p storagePlane) saveForModule(
	ctx context.Context, principal string, storage string, path string, body io.Reader,
) (httpapi.SaveResult, error) {
	return p.save(ctx, principal, storage, path, body, true, false)
}

// save writes one stream. checked is a person's write, whose name and head are
// asked about first; replace matters only to one.
func (p storagePlane) save(
	ctx context.Context, principal string, storage string, path string, body io.Reader,
	replace bool, checked bool,
) (httpapi.SaveResult, error) {
	if err := p.permit(ctx, principal, authz.ActionWriteStorage); err != nil {
		return httpapi.SaveResult{}, err
	}

	path, err := canonical(storage, path)
	if err != nil {
		return httpapi.SaveResult{}, err
	}

	if err = refuseIncoming(storage, path); err != nil {
		return httpapi.SaveResult{}, err
	}

	release, err := p.names.lock(ctx, storage, path)
	if err != nil {
		return httpapi.SaveResult{}, err
	}

	defer release()

	if checked {
		if err = p.refuseTaken(ctx, storage, path, replace, storageapi.FileInfo{}); err != nil {
			return httpapi.SaveResult{}, err
		}

		if printfile.IsPrintName(path) {
			if body, err = refuseHead(storage, path, body); err != nil {
				return httpapi.SaveResult{}, err
			}
		}
	}

	written, err := p.stores.Save(ctx, storage, path, body)
	if err != nil {
		return httpapi.SaveResult{}, err
	}

	return httpapi.SaveResult{Path: path, Size: written.Size, SHA256: written.SHA256}, nil
}

// SaveTemporary writes a stream as a temporary copy: a file on its way to a
// printer that this server deletes once it is sent. See incomingCopies.
func (p storagePlane) SaveTemporary(
	ctx context.Context, principal string, storage string, name string, body io.Reader,
) (httpapi.SaveResult, error) {
	if err := p.permit(ctx, principal, authz.ActionWriteStorage); err != nil {
		return httpapi.SaveResult{}, err
	}

	name, err := canonical(storage, name)
	if err != nil {
		return httpapi.SaveResult{}, err
	}

	if printfile.IsPrintName(name) {
		if body, err = refuseHead(storage, name, body); err != nil {
			return httpapi.SaveResult{}, err
		}
	}

	copies := p.incoming
	if copies == nil {
		copies = newIncomingCopies(p.stores, slog.New(slog.DiscardHandler))
	}

	return copies.save(ctx, storage, name, body)
}

// Delete removes one entry.
func (p storagePlane) Delete(ctx context.Context, principal string, storage string, path string) error {
	if err := p.permit(ctx, principal, authz.ActionWriteStorage); err != nil {
		return err
	}

	if err := refuseClimb(storage, path); err != nil {
		return err
	}

	return p.stores.Delete(ctx, storage, path)
}

// DeleteMany removes several entries in one call.
//
// Every path is checked before any is removed, so a batch carrying one path
// that climbs or names the root removes nothing. The root is refused here
// because a batch has no required-path check at the transport, and a provider
// told to remove "" is told to empty the whole storage.
func (p storagePlane) DeleteMany(ctx context.Context, principal string, storage string, paths []string) error {
	if err := p.permit(ctx, principal, authz.ActionWriteStorage); err != nil {
		return err
	}

	for _, path := range paths {
		if err := refuseClimb(storage, path); err != nil {
			return err
		}

		if storageapi.CleanRelPath(path) == "" {
			return fault.StorageInvalidPath.
				New("a delete names the storage root").
				With(fault.StringParam("storage_id", storage), fault.StringParam("path", path)).
				Wrap(storageapi.ErrInvalidPath)
		}
	}

	if len(paths) == 0 {
		return nil
	}

	return p.stores.DeleteMany(ctx, storage, paths)
}

// CreateFolder makes a folder.
func (p storagePlane) CreateFolder(
	ctx context.Context, principal string, storage string, path string,
) error {
	if err := p.permit(ctx, principal, authz.ActionWriteStorage); err != nil {
		return err
	}

	if err := refuseClimb(storage, path); err != nil {
		return err
	}

	if err := refuseIncoming(storage, path); err != nil {
		return err
	}

	return p.stores.CreateFolder(ctx, storage, path)
}

// Move renames an entry inside one storage. A taken target is refused unless
// replace is set, and a file that gains a print extension has its head checked.
func (p storagePlane) Move(
	ctx context.Context, principal string, storage string, from string, to string, replace bool,
) error {
	if err := p.permit(ctx, principal, authz.ActionWriteStorage); err != nil {
		return err
	}

	from, err := canonical(storage, from)
	if err != nil {
		return err
	}

	to, err = canonical(storage, to)
	if err != nil {
		return err
	}

	if err = refuseIncoming(storage, from); err != nil {
		return err
	}

	if err = refuseIncoming(storage, to); err != nil {
		return err
	}

	release, err := p.names.lock(ctx, storage, from, to)
	if err != nil {
		return err
	}

	defer release()

	source, err := p.stores.Stat(ctx, storage, from)
	if err != nil {
		return err
	}

	// A path does not take its own name.
	if from == to {
		return nil
	}

	if err = p.refuseTaken(ctx, storage, to, replace, source); err != nil {
		return err
	}

	if !source.IsDir && !printfile.IsPrintName(from) && printfile.IsPrintName(to) {
		if err = p.refuseNotPrintFile(ctx, storage, from, to); err != nil {
			return err
		}
	}

	return p.stores.Move(ctx, storage, from, to)
}

// refuseNotPrintFile checks the head of the stored file at from as if it were
// written under to (ADR-20261113-4ds rule 6).
func (p storagePlane) refuseNotPrintFile(ctx context.Context, storage, from, to string) error {
	file, err := p.stores.Open(ctx, storage, from)
	if err != nil {
		return err
	}

	defer func() { _ = file.Close() }()

	_, err = refuseHead(storage, to, file)

	return err
}

// entryOf renders one entry. The provider's own path is already relative to its
// root and "/"-separated, which is the namespace every path here is in.
func entryOf(entry storageapi.FileInfo) httpapi.StorageEntry {
	return httpapi.StorageEntry{
		Name:      entry.Name,
		Path:      entry.Path,
		Folder:    entry.IsDir,
		Size:      entry.Size,
		Modified:  time.Unix(entry.MTime, 0).UTC(),
		SHA256:    entry.SHA256,
		Irregular: entry.Irregular,
	}
}
