### Security
- POST /api/v1/modules installs only a release this server's catalogue names: a row of `index.json` in the modules directory, `core.modules_local` or the marketplace. A `from` or `sha256` that differs from the row is refused with `MODULE_SOURCE_NOT_LISTED`, so an address or digest no longer comes from the request. To install a release that was installed by address before, list it in `index.json` with its `sha256`, or run `prusa-connect module add -from`, which is unchanged.
- A storage is refused when its directory overlaps a folder this server keeps its own files in, such as `core.modules` or the folder of `core.overlay`. PUT /api/v1/resources/storage/{name} answers `REQUEST_INVALID` and a declared storage stays `failed`; move its files to a folder of its own and set `root` or `path` to it.

### Changed
- POST /api/v1/modules refuses a release older than the installed one with `MODULE_DOWNGRADE_REFUSED` unless the body sets `allow_downgrade`.
- A row of `index.json` must carry `sha256` when it names a URL. A row that names a local `.tar.gz` may carry one and the archive is checked against it, and a row that names a directory may not.
- POST /api/v1/modules now fails while `index.json` in the modules directory cannot be read, as the module index already does. Fix or remove the file.
