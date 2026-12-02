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

// octoOriginName maps the raw origin strings PrusaLink reports to something
// readable. Unknown origins are returned as-is.
func octoOriginName(origin string) string {
	switch strings.ToLower(origin) {
	case "sdcard":
		return "SD Card"
	case "local":
		return "Local"
	}
	return origin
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
	if s.octoFilesAPI.Load() {
		return s.storagesViaOctoAPI(ctx)
	}

	resp, err := getJSON[storageListResponse](ctx, s.client, s.timeout, s.base+"/api/v1/files")
	if err != nil {
		if errNotFound(err) {
			// Firmware predates /api/v1/files; fall back to the OctoPrint
			// API for the rest of this session.
			s.octoFilesAPI.Store(true)
			return s.storagesViaOctoAPI(ctx)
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

// storagesViaOctoAPI fetches storage locations via the OctoPrint-compatible
// /api/files endpoint and returns one Storage per distinct origin.
func (s *Session) storagesViaOctoAPI(ctx context.Context) ([]connectorapi.Storage, error) {
	resp, err := getJSON[octoFilesResponse](ctx, s.client, s.timeout, s.base+"/api/files")
	if err != nil {
		return nil, nil
	}

	seen := map[string]bool{}
	var storages []connectorapi.Storage
	for _, f := range resp.Files {
		origin := strings.ToLower(f.Origin)
		if origin == "" || seen[origin] {
			continue
		}
		seen[origin] = true
		storages = append(storages, connectorapi.Storage{
			Mountpoint:     "/" + origin,
			Name:           octoOriginName(origin),
			Type:           origin,
			FreeSpaceKnown: resp.Free > 0,
			FreeSpace:      resp.Free,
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
// storage-prefixed (e.g. "sdcard" or "sdcard/models/part.gcode").
//
// When path names a file, the medium thumbnail is fetched from
// /api/v1/files/{path}?thumbnail=m and stored in Listing.Directory.Preview.
// A missing or unreadable thumbnail is silently ignored.
func (s *Session) listPath(ctx context.Context, path string) (connectorapi.Listing, error) {
	if s.octoFilesAPI.Load() {
		return s.listPathViaOctoAPI(ctx, path)
	}

	resp, err := getJSON[folderResponse](ctx, s.client, s.timeout, s.base+"/api/v1/files/"+path)
	if err != nil {
		if errNotFound(err) {
			s.octoFilesAPI.Store(true)
			return s.listPathViaOctoAPI(ctx, path)
		}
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

// listPathViaOctoAPI lists a path using the OctoPrint-compatible /api/files
// endpoint. The path format is the same (storage-prefixed), but the API URL
// and response shape differ between listing a storage root and a subfolder.
func (s *Session) listPathViaOctoAPI(ctx context.Context, path string) (connectorapi.Listing, error) {
	if !strings.Contains(path, "/") {
		return s.listStorageRootViaOctoAPI(ctx, path)
	}
	return s.listFolderViaOctoAPI(ctx, path)
}

// listStorageRootViaOctoAPI handles GET /api/files/{origin} which returns
// {"files": [...], "free": N} rather than a single item.
func (s *Session) listStorageRootViaOctoAPI(ctx context.Context, origin string) (connectorapi.Listing, error) {
	resp, err := getJSON[octoFilesResponse](ctx, s.client, s.timeout, s.base+"/api/files/"+origin)
	if err != nil {
		return connectorapi.Listing{}, fmt.Errorf("list %q: %w", origin, err)
	}

	entries := make([]connectorapi.File, 0, len(resp.Files))
	for _, f := range resp.Files {
		isFolder := strings.ToLower(f.Type) == "folder"
		entry := connectorapi.File{
			Path:   origin + "/" + f.Name,
			Name:   f.Name,
			Folder: isFolder,
		}
		if !isFolder {
			entry.Size = f.Size
			entry.Modified = f.Date
		}
		entries = append(entries, entry)
	}

	return connectorapi.Listing{
		Directory: connectorapi.File{Path: origin, Name: octoOriginName(origin), Folder: true},
		Entries:   entries,
	}, nil
}

// listFolderViaOctoAPI handles GET /api/files/{origin}/{path} which returns
// a single item with a "children" array.
func (s *Session) listFolderViaOctoAPI(ctx context.Context, path string) (connectorapi.Listing, error) {
	resp, err := getJSON[octoFile](ctx, s.client, s.timeout, s.base+"/api/files/"+path)
	if err != nil {
		return connectorapi.Listing{}, fmt.Errorf("list %q: %w", path, err)
	}

	entries := make([]connectorapi.File, 0, len(resp.Children))
	for _, child := range resp.Children {
		isFolder := strings.ToLower(child.Type) == "folder"
		entry := connectorapi.File{
			Path:   path + "/" + child.Name,
			Name:   child.Name,
			Folder: isFolder,
		}
		if !isFolder {
			entry.Size = child.Size
			entry.Modified = child.Date
		}
		entries = append(entries, entry)
	}

	isFolder := strings.ToLower(resp.Type) == "folder"
	return connectorapi.Listing{
		Directory: connectorapi.File{
			Path:   path,
			Name:   resp.Name,
			Folder: isFolder,
			Size:   resp.Size,
		},
		Entries: entries,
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

	apiBase := "/api/v1/files/"
	if s.octoFilesAPI.Load() {
		apiBase = "/api/files/"
	}

	req, err := http.NewRequestWithContext(callCtx, http.MethodDelete,
		s.base+apiBase+path, nil)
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
