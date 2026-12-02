### Added

- [sdk] A module's bundle can call `host.describeSetting(key, hint)` to give a setting on its Settings tab a title and the value it uses while the field is empty. A core without it leaves `describeSetting` out, so a module checks for it.

### Fixed

- The copy button beside a value to copy, such as an API token, is as tall as the value's field. It was about a quarter shorter.
