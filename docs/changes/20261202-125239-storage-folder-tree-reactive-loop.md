### Added
- The Docker image now includes the PrusaLink adapter. Printers running PrusaLink firmware (Prusa MK3S, MK3S+, and MK2.5S) can be added to a self-hosted instance without building a custom image.

### Fixed
- The Storage page showed a "Something broke" error on every visit. The folder tree was triggering an infinite reactive loop on mount, sending hundreds of concurrent API requests before Svelte 5 caught the depth overflow.
