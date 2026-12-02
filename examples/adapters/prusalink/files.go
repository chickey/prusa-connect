package prusalink

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// errNotFound reports whether err came from a 404 response.
func errNotFound(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "404 Not Found")
}

// PrusaLink file API wire types. Field names follow the PrusaLink v1 REST API
// exactly.

// storageListResponse is what GET /api/v1/files answers.
type storageListResponse struct {
	StorageList []storageItem `json:"storage_list"`
}

type storageItem struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Path      string `json:"path"`
	Available bool   `json:"available"`
	ReadOnly  bool   `json:"read_only"`
	FreeSpace int64  `json:"free_space"`
}

// folderResponse is what GET /api/v1/files/{path} answers for a folder or a
// file. Children is populated only for a folder.
type folderResponse struct {
	Type     string      `json:"type"`
	Name     string      `json:"name"`
	ReadOnly bool        `json:"ro"`
	Size     int64       `json:"size"`
	Modified int64       `json:"m_timestamp"`
	Children []fileEntry `json:"children"`
}

type fileEntry struct {
	Name     string `json:"name"`
	LongName string `json:"long_name"`
	Type     string `json:"type"`
	ReadOnly bool   `json:"ro"`
	Size     int64  `json:"size"`
	Modified int64  `json:"m_timestamp"`
}

// Compile-time interface checks.
var (
	_ connectorapi.Filesystem   = (*Session)(nil)
	_ connectorapi.FileManager  = (*Session)(nil)
)

// Storages implements connectorapi.Filesystem. It fetches the storage list
// from /api/v1/files and returns only the storages the printer reports as
// available.
func (s *Session) Storages(ctx context.Context) ([]connectorapi.Storage, error) {
	resp, err := getJSON[storageListResponse](ctx, s.client, s.timeout, s.base+"/api/v1/files")
	if err != nil {
		// Older PrusaLink firmware does not have this endpoint; treat it as
		// no storages rather than propagating an UNEXPECTED error.
		if errNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	storages := make([]connectorapi.Storage, 0, len(resp.StorageList))
	for _, item := range resp.StorageList {
		if !item.Available {
			continue
		}

		name := item.Name
		if name == "" {
			name = strings.TrimPrefix(item.Path, "/")
		}

		mountpoint := item.Path
		if mountpoint == "" {
			mountpoint = "/" + name
		}

		storages = append(storages, connectorapi.Storage{
			Mountpoint:     mountpoint,
			Name:           name,
			Type:           item.Type,
			ReadOnly:       item.ReadOnly,
			FreeSpace:      item.FreeSpace,
			FreeSpaceKnown: item.FreeSpace > 0,
		})
	}

	return storages, nil
}

// List implements connectorapi.Filesystem. path is storage-prefixed and
// relative (e.g. "usb" or "usb/models"). The empty path returns the
// available storages as root entries without asking the printer again.
func (s *Session) List(ctx context.Context, path string) (connectorapi.Listing, error) {
	if path == "" {
		return s.listRoot(ctx)
	}

	return s.listPath(ctx, path)
}

// listRoot returns the available storages as folder entries, which the core
// uses as the root directory when no path is given.
func (s *Session) listRoot(ctx context.Context) (connectorapi.Listing, error) {
	storages, err := s.Storages(ctx)
	if err != nil {
		return connectorapi.Listing{}, err
	}

	entries := make([]connectorapi.File, 0, len(storages))
	for _, st := range storages {
		entries = append(entries, connectorapi.File{
			Path:     st.Name,
			Name:     st.Name,
			Folder:   true,
			ReadOnly: st.ReadOnly,
		})
	}

	return connectorapi.Listing{
		Directory: connectorapi.File{Path: "", Folder: true},
		Entries:   entries,
	}, nil
}

// listPath lists one directory or file on the printer. path is
// storage-prefixed (e.g. "usb" or "usb/models/part.gcode").
//
// When path names a file, the medium thumbnail is fetched from
// /api/v1/files/{path}?thumbnail=m and stored in Listing.Directory.Preview.
// A missing or unreadable thumbnail is silently ignored.
func (s *Session) listPath(ctx context.Context, path string) (connectorapi.Listing, error) {
	resp, err := getJSON[folderResponse](ctx, s.client, s.timeout, s.base+"/api/v1/files/"+path)
	if err != nil {
		return connectorapi.Listing{}, fmt.Errorf("list %q: %w", path, err)
	}

	isFolder := strings.ToUpper(resp.Type) == "FOLDER"

	entries := make([]connectorapi.File, 0, len(resp.Children))
	for _, child := range resp.Children {
		childIsFolder := strings.ToUpper(child.Type) == "FOLDER"

		entry := connectorapi.File{
			Path:        path + "/" + child.Name,
			Name:        child.Name,
			DisplayName: child.LongName,
			Folder:      childIsFolder,
			ReadOnly:    child.ReadOnly,
		}

		if !childIsFolder {
			entry.Size = child.Size
			entry.Modified = child.Modified
		}

		entries = append(entries, entry)
	}

	dir := connectorapi.File{
		Path:     path,
		Name:     resp.Name,
		Folder:   isFolder,
		ReadOnly: resp.ReadOnly,
		Size:     resp.Size,
		Modified: resp.Modified,
	}

	// Fetch the thumbnail when the caller asked about a specific file. The
	// host calls List(filePath) in readThumbnail and reads Directory.Preview.
	if !isFolder {
		thumbURL := s.base + "/api/v1/files/" + path + "?thumbnail=m"
		if thumb, fetchErr := getRaw(ctx, s.client, s.timeout, thumbURL); fetchErr == nil {
			dir.Preview = thumb
		}
	}

	return connectorapi.Listing{
		Directory: dir,
		Entries:   entries,
	}, nil
}

// DeleteFile implements connectorapi.FileManager. It removes one file from
// the printer's storage via DELETE /api/v1/files/{path}.
func (s *Session) DeleteFile(ctx context.Context, path string) error {
	if err := connectorapi.RefusePathEscape(path); err != nil {
		return err
	}

	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodDelete,
		s.base+"/api/v1/files/"+path, nil)
	if err != nil {
		return fmt.Errorf("prusalink: build delete request for %s: %w", path, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return unreachable(s.base, "delete request failed").Wrap(err)
	}

	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusConflict:
		return connectorapi.ErrFileChangeRefused
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return fmt.Errorf("prusalink: delete %s: %s", path, resp.Status)
	}

	return nil
}

// CreateFolder implements connectorapi.FileManager. PrusaLink does not expose
// a folder-creation endpoint, so this always returns ErrNoFileManager.
func (s *Session) CreateFolder(_ context.Context, path string) error {
	return fmt.Errorf("prusalink: create folder %s: %w", path, connectorapi.ErrNoFileManager)
}

// DeleteFolder implements connectorapi.FileManager. PrusaLink does not expose
// a folder-deletion endpoint, so this always returns ErrNoFileManager.
func (s *Session) DeleteFolder(_ context.Context, path string) error {
	return fmt.Errorf("prusalink: delete folder %s: %w", path, connectorapi.ErrNoFileManager)
}
