package prusalink

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

const (
	pathStorage  = "/api/v1/storage"
	pathFiles    = "/api/v1/files"
	progressStep = 256 << 10
	gcodeType    = "text/x.gcode"
	sfTrue       = "?1"

	startPrintArgument = "path"
)

// storageListResponse is what GET /api/v1/storage answers.
type storageListResponse struct {
	StorageList []storageItem `json:"storage_list"`
}

type storageItem struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Path      string `json:"path"`
	Available *bool  `json:"available"`
	ReadOnly  bool   `json:"read_only"`
	FreeSpace *int64 `json:"free_space"`
}

// folderResponse is what GET /api/v1/files/{path} answers for a folder or file.
// Children is populated only for a folder.
type folderResponse struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	DisplayName string         `json:"display_name"`
	ReadOnly    bool           `json:"read_only"`
	Size        int64          `json:"size"`
	Modified    int64          `json:"m_timestamp"`
	Children    []fileEntry    `json:"children"`
	Meta        map[string]any `json:"meta"`
	Refs        fileRefs       `json:"refs"`
}

// fileRefs holds the optional URL references PrusaLink includes in a file
// response. Thumbnail is a server-relative path to the embedded preview image.
type fileRefs struct {
	Thumbnail string `json:"thumbnail"`
	Icon      string `json:"icon"`
}

type fileEntry struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Type        string `json:"type"`
	ReadOnly    bool   `json:"read_only"`
	Size        int64  `json:"size"`
	Modified    int64  `json:"m_timestamp"`
}

var (
	_ connectorapi.Filesystem  = (*Session)(nil)
	_ connectorapi.FileManager = (*Session)(nil)
	_ connectorapi.Transfers   = (*Session)(nil)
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

// Storages implements connectorapi.Filesystem. It fetches the storage list from
// /api/v1/storage and returns only the storages the printer reports as available.
// When /api/v1/storage returns 404 (older Marlin-based firmware), the OctoPrint
// /api/files endpoint is used instead for the rest of the session.
func (s *Session) Storages(ctx context.Context) ([]connectorapi.Storage, error) {
	if s.octoFilesAPI.Load() {
		return s.storagesViaOctoAPI(ctx)
	}

	resp, err := getJSON[storageListResponse](ctx, s.client, s.timeout, s.base+pathStorage)
	if err != nil {
		if errNotFound(err) {
			s.octoFilesAPI.Store(true)
			return s.storagesViaOctoAPI(ctx)
		}
		return nil, err
	}

	out := make([]connectorapi.Storage, 0, len(resp.StorageList))
	seen := map[string]bool{}
	for _, item := range resp.StorageList {
		if item.Available != nil && !*item.Available {
			continue
		}

		mount := "/" + strings.Trim(item.Path, "/")
		name := item.Name
		if name == "" {
			name = strings.TrimPrefix(mount, "/")
		}

		storage := connectorapi.Storage{
			Mountpoint: mount,
			Name:       name,
			Type:       item.Type,
			ReadOnly:   item.ReadOnly,
		}
		if item.FreeSpace != nil {
			storage.FreeSpace, storage.FreeSpaceKnown = *item.FreeSpace, true
		}
		out = append(out, storage)
		seen[mount] = true
	}

	// Marlin-based firmware (MK3S/MK2.5S) only lists the local USB storage in
	// /api/v1/storage; the SD card is only discoverable via the OctoPrint
	// /api/files endpoint. Merge in any storages that the v1 list missed.
	if extra, err := s.storagesViaOctoAPI(ctx); err == nil {
		for _, st := range extra {
			if !seen[st.Mountpoint] {
				out = append(out, st)
			}
		}
	}

	return out, nil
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
// relative (e.g. "sdcard" or "sdcard/models"). The empty path returns the
// available storages as root entries without asking the printer again.
func (s *Session) List(ctx context.Context, path string) (connectorapi.Listing, error) {
	if path == "" {
		return s.listRoot(ctx)
	}
	if err := connectorapi.RefusePathEscape(path); err != nil {
		return connectorapi.Listing{}, err
	}
	return s.listPath(ctx, path)
}

// listRoot returns the available storages as folder entries.
func (s *Session) listRoot(ctx context.Context) (connectorapi.Listing, error) {
	storages, err := s.Storages(ctx)
	if err != nil {
		return connectorapi.Listing{}, err
	}

	entries := make([]connectorapi.File, 0, len(storages))
	for _, st := range storages {
		// Use the mountpoint (without leading /) as the path identifier so that
		// subsequent List calls produce the right /api/v1/files/{path} URL.
		storagePath := strings.TrimPrefix(st.Mountpoint, "/")
		entry := connectorapi.File{
			Path:     storagePath,
			Name:     st.Name,
			Folder:   true,
			ReadOnly: st.ReadOnly,
		}
		if st.Name != storagePath {
			entry.DisplayName = st.Name
		}
		entries = append(entries, entry)
	}

	return connectorapi.Listing{
		Directory: connectorapi.File{Path: "", Folder: true},
		Entries:   entries,
	}, nil
}

// listPath lists one directory or file on the printer.
func (s *Session) listPath(ctx context.Context, path string) (connectorapi.Listing, error) {
	if s.octoFilesAPI.Load() {
		return s.listPathViaOctoAPI(ctx, path)
	}

	resp, err := getJSON[folderResponse](ctx, s.client, listingTimeout, s.base+filesPath(path))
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
			Path:     path + "/" + child.Name,
			Name:     child.Name,
			Folder:   childIsFolder,
			ReadOnly: child.ReadOnly,
		}
		if child.DisplayName != "" && child.DisplayName != child.Name {
			entry.DisplayName = child.DisplayName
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
	if resp.DisplayName != "" && resp.DisplayName != resp.Name {
		dir.DisplayName = resp.DisplayName
	}

	if !isFolder {
		dir.EstimatedSeconds = metaInt(resp.Meta, "estimated_print_time")
		dir.LayerHeightMM = metaFloat(resp.Meta, "layer_height")
		dir.Material = metaText(resp.Meta, "filament_type")
		dir.PrinterModel = metaText(resp.Meta, "printer_model")

		if resp.Refs.Thumbnail != "" {
			thumbURL := s.base + resp.Refs.Thumbnail
			if thumb, fetchErr := getRaw(ctx, s.client, s.timeout, thumbURL); fetchErr == nil {
				dir.Preview = thumb
			}
		}
	}

	return connectorapi.Listing{Directory: dir, Entries: entries}, nil
}

// listPathViaOctoAPI lists a path using the OctoPrint-compatible /api/files endpoint.
func (s *Session) listPathViaOctoAPI(ctx context.Context, path string) (connectorapi.Listing, error) {
	if !strings.Contains(path, "/") {
		return s.listStorageRootViaOctoAPI(ctx, path)
	}
	return s.listFolderViaOctoAPI(ctx, path)
}

// listStorageRootViaOctoAPI handles GET /api/files/{origin}, which returns
// {"files": [...], "free": N} rather than a single item.
func (s *Session) listStorageRootViaOctoAPI(ctx context.Context, origin string) (connectorapi.Listing, error) {
	resp, err := getJSON[octoFilesResponse](ctx, s.client, listingTimeout, s.base+"/api/files/"+origin)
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

// listFolderViaOctoAPI handles GET /api/files/{origin}/{path}, which returns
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
	dir := connectorapi.File{
		Path:   path,
		Name:   resp.Name,
		Folder: isFolder,
		Size:   resp.Size,
	}

	if !isFolder && resp.Refs.Thumbnail != "" {
		thumbURL := s.base + resp.Refs.Thumbnail
		if thumb, fetchErr := getRaw(ctx, s.client, s.timeout, thumbURL); fetchErr == nil {
			dir.Preview = thumb
		}
	}

	return connectorapi.Listing{Directory: dir, Entries: entries}, nil
}

// CreateFolder implements connectorapi.FileManager. PrusaLink does not expose
// a folder-creation endpoint, so this always returns ErrNoFileManager.
func (s *Session) CreateFolder(_ context.Context, path string) error {
	return fmt.Errorf("prusalink: create folder %s: %w", path, connectorapi.ErrNoFileManager)
}

// DeleteFile implements connectorapi.FileManager. It removes one file from the
// printer's storage. PrusaLink refuses with 409 the file it is currently printing.
func (s *Session) DeleteFile(ctx context.Context, path string) error {
	return s.remove(ctx, path, false)
}

// DeleteFolder implements connectorapi.FileManager. It removes a folder and all
// of its contents using the Force header PrusaLink requires.
func (s *Session) DeleteFolder(ctx context.Context, path string) error {
	return s.remove(ctx, path, true)
}

// remove sends a DELETE request for a file or folder.
func (s *Session) remove(ctx context.Context, path string, folder bool) error {
	if err := connectorapi.RefusePathEscape(path); err != nil {
		return err
	}

	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	apiURL := s.base + filesPath(path)
	if s.octoFilesAPI.Load() {
		apiURL = s.base + "/api/files/" + path
	}

	req, err := http.NewRequestWithContext(callCtx, http.MethodDelete, apiURL, nil)
	if err != nil {
		return fmt.Errorf("prusalink: build delete request for %s: %w", path, err)
	}

	if folder {
		req.Header.Set("Force", sfTrue)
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

// Send implements connectorapi.Transfers. It puts one file on the printer via
// PUT /api/v1/files/{path} and verifies its size on the printer after the
// transfer.
func (s *Session) Send(ctx context.Context, up connectorapi.Upload) error {
	if err := connectorapi.RefusePathEscape(up.Path); err != nil {
		return err
	}

	path := strings.Trim(up.Path, "/")

	if !s.sending.CompareAndSwap(false, true) {
		return connectorapi.TransferBusy.New("the printer is already taking a file").
			With(fault.StringParam("path", path))
	}
	defer s.sending.Store(false)

	total := up.Content.Size()
	report := func(sent int64) {
		if up.Progress != nil {
			up.Progress(connectorapi.Progress{Total: total, Sent: sent})
		}
	}
	report(0)

	// A Digest server refuses the first request it sees, and a refused body is
	// gone. A status read first makes sure the challenge is known before the
	// upload starts.
	_, _ = getJSON[statusResponse](ctx, s.client, s.timeout, s.base+"/api/v1/status")

	body, err := up.Content.Open(ctx, 0)
	if err != nil {
		return connectorapi.TransferFailed.New("the file could not be read").
			With(fault.StringParam("path", path), fault.StringParam("machine_reason", err.Error())).Wrap(err)
	}
	defer func() { _ = body.Close() }()

	// text/x.gcode and not application/octet-stream. PrusaLink 0.8.1 checks the
	// type of an octet-stream upload with libmagic, which reads a G-code file as
	// text/plain and refuses it. text/x.gcode is taken without that check.
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.base+filesPath(path),
		&countingReader{r: body, step: progressStep, report: report})
	if err != nil {
		return connectorapi.TransferFailed.New("the upload request could not be built").
			With(fault.StringParam("path", path)).Wrap(err)
	}
	req.Header.Set("Content-Type", gcodeType)
	req.ContentLength = total

	uploadResp, err := s.client.Do(req)
	if err != nil {
		return connectorapi.TransferFailed.New("the transfer did not finish").
			With(fault.StringParam("path", path), fault.StringParam("machine_reason", err.Error())).Wrap(err)
	}
	defer func() { _ = uploadResp.Body.Close() }()

	if uploadResp.StatusCode < 200 || uploadResp.StatusCode >= 300 {
		return connectorapi.TransferRefused.New("the printer refused the file").
			With(fault.StringParam("path", path), fault.StringParam("machine_reason", uploadResp.Status))
	}

	report(total)

	placed, err := getJSON[folderResponse](ctx, s.client, s.timeout, s.base+filesPath(path))
	if err != nil {
		return connectorapi.TransferNotOnStorage.New("the file is not on the printer after the transfer").
			With(fault.StringParam("path", path), fault.StringParam("machine_reason", err.Error()))
	}

	if placed.Size != total {
		return connectorapi.TransferNotOnStorage.New("the file on the printer has another length").
			With(fault.StringParam("path", path),
				fault.StringParam("expected_size", strconv.FormatInt(total, 10)),
				fault.StringParam("found", strconv.FormatInt(placed.Size, 10)))
	}

	return nil
}

// startPrint prints a file the printer already holds. 409 means the printer is
// already printing; 404 means the file is gone.
func (s *Session) startPrint(ctx context.Context, path string) (connectorapi.Result, error) {
	if err := connectorapi.RefusePathEscape(path); err != nil {
		return connectorapi.Result{}, err
	}

	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodPost,
		s.base+filesPath(strings.Trim(path, "/")), nil)
	if err != nil {
		return connectorapi.Result{}, fmt.Errorf("prusalink: build start-print request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return connectorapi.Result{}, unreachable(s.base, "start-print request failed").Wrap(err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusConflict, http.StatusNotFound:
		return connectorapi.Result{OK: false, MachineReason: resp.Status}, nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return connectorapi.Result{OK: false, MachineReason: resp.Status}, nil
	}

	return connectorapi.Result{OK: true}, nil
}

// filesPath is the URL path of one storage-prefixed path. Every segment is
// escaped because a file name may hold a space or a hash. The root of a storage
// is a single segment, so a trailing slash is kept to satisfy the API.
func filesPath(path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}

	joined := pathFiles + "/" + strings.Join(segments, "/")
	if len(segments) == 1 {
		joined += "/"
	}

	return joined
}

// countingReader reports how far a body has been read, once per step.
type countingReader struct {
	r      io.Reader
	step   int64
	read   int64
	last   int64
	report func(int64)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += int64(n)

	if c.read-c.last >= c.step {
		c.last = c.read
		c.report(c.read)
	}

	return n, err
}

func metaFloat(meta map[string]any, key string) float64 {
	if v, ok := meta[key].(float64); ok {
		return v
	}
	return 0
}

func metaInt(meta map[string]any, key string) int64 {
	return int64(metaFloat(meta, key))
}

func metaText(meta map[string]any, key string) string {
	if v, ok := meta[key].(string); ok {
		return v
	}
	return ""
}
