---
title: "ADR-20261201-cxy: the module install endpoint installs what this server's catalogue names"
description: "POST /api/v1/modules takes a release's address and digest from the local index, core.modules_local or the marketplace, and refuses an older release unless the request allows it."
date: 2026-12-01
status: accepted
supersedes: []
amends: [ADR-20261005-64j, ADR-20261019-h76]
tags:
  - adr
  - modules
  - security
---
# ADR-20261201-cxy: the module install endpoint installs what this server's catalogue names

- status: accepted
- date: 2026-12-01

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends: [ADR-20261005-64j](20261005-64j-a-deployment-may-read-a-module-catalogue-from-a-marketplace.md) rules 4 and 9, [ADR-20261019-h76](20261019-h76-an-operator-may-switch-installed-modules-off.md)

A release is somebody else's bytes. The install endpoint used to take the
address and the digest from the request, so a caller of the API could name any
release. The endpoint now decides what to install from the catalogue this
server reads, and the request only chooses a module and a version in it.

## rules

1. `POST /api/v1/modules` takes the release's address and digest from this
   server's own catalogue, by module path and version. It reads a row of
   `index.json` in the modules directory or of `core.modules_local` first.
   Then it reads the marketplace row for exactly that version. A row of the
   index that states a version matches it exactly, as the marketplace does. A
   range in `version` applies only to a row that states none. A request never
   supplies either value.
2. `from` and `sha256` stay in the body as optional claims. A value that
   differs from the catalogue's row is refused with
   `core.validation/MODULE_SOURCE_NOT_LISTED` before anything is read or
   downloaded. A row that lists no digest leaves nothing to
   compare, so the `sha256` in the request is not used. A module or version no catalogue
   offers is refused with `core.validation/MODULE_NOT_OFFERED`.
3. A row of `index.json` that names a URL carries `sha256`. A row that names a
   local `.tar.gz` may carry one, and the archive is then checked against it
   with `core.resource/MODULE_DIGEST_MISMATCH`. A row that names a directory
   carries none. `checksums.txt` inside a release is optional and is verified
   when it is there.
4. A local index that lists the requested module and version more than once
   with different `source` or `sha256` is refused with
   `core.resource/MODULE_SOURCE_AMBIGUOUS`. Rows with the same `source` and
   `sha256` are one row.
5. An `index.json` that cannot be read fails the install as it fails the
   listing, and no catalogue after it is asked. A row this server cannot
   install from is refused with `core.validation/MODULE_NOT_OFFERED`. The log
   names the catalogue, the module, the version and the reason. Such a row
   is a URL that is not https, or is http to a host that is not loopback. It
   is also a URL with credentials or with no digest, another scheme, or a
   directory with a digest.
6. `POST /api/v1/modules` refuses a release older than the installed one with
   `core.resource/MODULE_DOWNGRADE_REFUSED`, unless the body carries
   `allow_downgrade: true`. The same version again and a newer one are not
   refused. A version that does not parse is not ordered and is not refused.
   The refusal comes after the access check and before the dependencies and
   every write, so a refused downgrade changes nothing.
7. `prusa-connect module add -from <path|url>` is unchanged. An operator at the
   file names the release they want, and the command refuses no downgrade.
8. Rules 4 and 9 of ADR-20261005-64j no longer apply to the endpoint: no
   request names a release by address, and a digest is always the catalogue's.
   The passage of ADR-20261019-h76 that says `POST /api/v1/modules` with
   `from` still installs a module when `core.marketplace.enabled` is false no
   longer holds. With the marketplace off the endpoint installs only a release
   the local index or `core.modules_local` lists.
9. A disk storage (`filesystem`, `local` and `temporary`) is refused when its
   directory is a place this server owns, holds one, is inside one, or holds a
   file this server owns. Owned directories are `core.modules`, `module-data`
   beside it, each `core.modules_local` directory, each directory a row of
   `index.json` names as `source`, and `upgrade`, `printer-thumbnails` and
   `certs` in the server's own folders. Owned files are the configuration file,
   `core.overlay` and the files beside it, `core.authz.database`,
   `core.auth.accounts`, the API certificate and key, and the running binary.
   The check runs on the configured path before anything is created. The
   resource API answers `core.validation/REQUEST_INVALID` and writes nothing. A
   row already in the file or the overlay is not built and stays `failed`. A
   folder directly beside the overlay is allowed. A `source` row added after a
   storage was built is checked when that storage is next built.

## enforcement

`internal/app/modulesource_test.go` holds rules 1 to 6, rule 3 through
`TestAnIndexRowNamingALocalArchiveIsCheckedAgainstItsDigest`, rule 4 through
the `MODULE_SOURCE_AMBIGUOUS` cases, rule 5 through
`TestAnIndexThatCannotBeReadFailsTheInstallAsItFailsTheListing` and
`TestAnIndexRowThisServerCannotInstallFromIsNotOffered`, and rule 6 through
`TestARefusedDowngradeInstallsNoDependency`. The answer of rule 6 is held by
`TestInstallAnswers409WhenTheInstallerRefusesADowngrade` and
`TestInstallPassesAllowDowngradeToTheInstaller` in
`internal/transport/http/httpapi/moduleinstall_test.go`. The end-to-end suites
`make module-database-e2e` and `make upgrade-process-e2e` install over HTTP
from an index file. `internal/app/storageguard_test.go` holds rule 9.

## rejected

| option | why not |
|---|---|
| keep `from` and check it against an allowlist of hosts | an allowlist is a second catalogue to keep, and a host can serve any release |
| remove `from` and `sha256` from the schema | a breaking change for a client that already sends the listed values |
