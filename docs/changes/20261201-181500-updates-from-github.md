### Changed
- A server that is not paired with the Beta Portal now takes its online updates from the public GitHub releases of `prusa3d/prusa-connect`. It no longer asks to be paired. A paired server still takes them from the Beta Portal, and `core.upgrade.release_repository` still names a GitHub repository that is read even while paired.
