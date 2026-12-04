### Security
- The grant routes refuse manager and owner on a device, manager on a resource kind, and any dangerous verb, for a module instance (`sink:<name>` or `history:<name>`), with 422 `MODULE_GRANT_TOO_WIDE`. A sink without `manager` cannot read command audit records, and a `manager` grant written earlier stays until withdrawn.

### Changed
- [sdk] A module can no longer be granted `admit_device`, so `device.approve` with no principal answers `ErrDenied`, and the module receives no registration frames as itself. An approval for a person the module is serving is not changed. A `configure` verb sent as the module itself is refused for the same reason.
