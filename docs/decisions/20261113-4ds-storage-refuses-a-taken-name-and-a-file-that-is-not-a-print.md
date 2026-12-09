---
title: "ADR-20261113-4ds: storage refuses a taken name and a file that is not a print file"
description: "A write or a move to a name that is already used needs replace=true, a print file must look like one, and a replaced file never shows the old file's details."
date: 2026-11-13
status: accepted
supersedes: []
amends: []
tags:
  - adr
---
# ADR-20261113-4ds: storage refuses a taken name and a file that is not a print file

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md)

A person who uploads or renames a file onto a name that is already used gets
asked first. Without the answer "replace", the server refuses with 409 and the
old file stays. A file with a print extension (`.gcode`, `.bgcode`, `.gco`,
`.g`) whose first bytes are not G-code is refused with 400. After a file is
replaced, every screen shows the details of the new file.

This answers a beta tester's report. The tester replaced a G-code file by uploading
a renamed `.exe` under the same name. The server took it without a word, the
print dialog offered it, and the file page showed the old print time and
material.

## rules

1. Refuse a storage write to a path that holds a file unless the request says
   `replace=true`. The answer is 409 with `core.storage/FILE_NAME_TAKEN`. This
   is the same shape as `core.printer/FILE_NAME_TAKEN` and the `replace` flag
   of a send to a printer.
2. Refuse a storage move whose target path holds a file unless the move says
   `replace: true`, with the same 409. A folder is never replaced: a write or a
   move onto a path that holds a folder is refused with 409
   `core.storage/FOLDER_NAME_TAKEN`, with `replace` or without. A folder never
   replaces a file either: a move of a folder onto a path that holds a file is
   refused with the same code. It is a code of its own so that a client does
   not offer a Replace that can only be refused again. A move whose source is not there is 404, whatever the target holds.
   A disk that ignores case (FAT, exFAT, NTFS, APFS) finds the source itself
   at the target of a rename that changes only the case, such as
   `Benchy.gcode` to `benchy.gcode`. That target is free. A stat answers the
   name it was asked and the contract has no identity of an entry, so the core
   reads the folder's listing. A disk that keeps case lists both names, and
   then they are two entries. A disk that ignores case lists one, and then the
   target is the source.
3. Make the check in `internal/app` (`storagePlane.Save` and
   `storagePlane.Move`), not in a provider. The SDK contract stays as it is: a
   provider's `Create` and `Rename` replace. The core decides whether to call
   them. The core holds each name, by storage and path and ignoring case, from
   the check until its write or move is done. A move holds both of its names.
   So of two uploads of one new name at once, the second finds the name taken.
4. A module writing through `storageapi.MethodWrite` keeps the replacing
   behaviour, because the SDK contract says a write replaces. Its write meets
   neither the taken-name check nor the check of rule 5, so a module gains no
   new error and pays no extra stat. A module's `storageapi.MethodMove`, which
   publishes a file of its print folder, replaces the same way, because its
   contract says so too. The camera snapshot history calls
   `stores.Save` directly and does not pass through these checks. A temporary
   copy for a printer always has a fresh folder, so it never meets a taken
   name.
5. Check what a person uploads: `storagePlane.Save` called from the HTTP route,
   and `storagePlane.SaveTemporary`, which sends a file to a printer without
   keeping it. Refuse a write whose path has a print extension when its first 4 KiB are
   neither the binary G-code magic `GCDE` nor G-code text. Text has no NUL
   byte and a line that is a comment or a command to a printer. Such a line
   starts with `;`, or with `G`, `M` or `T` in either case and a digit. Before
   that, it may have spaces or tabs and a line number such as `N1 `, and the
   first line may have a UTF-8 byte order mark. A README, an HTML page, an SVG
   or a CSV file is text with no such line. An empty file has no line at all.
   An EXE and a ZIP carry NUL bytes in their first bytes. All of them are
   refused. The check is loose on purpose: a slicer header may be long
   comments in any language or code page, and a host may number its lines.
   The answer is 400 with `core.storage/NOT_A_PRINT_FILE`. The
   check reads the head of the stream before anything is written, so a
   refused file leaves no trace on disk.
6. Apply rule 5 to a move that gives a file a print extension it did not have.
   The check reads the head of the source file. Apply it as well to a send or
   a print of a stored file to a printer that gives the file a print
   extension. That is a file whose name in the storage has none. A file
   stored under a print name is sent as it is. It was checked on upload, or
   stored before this check, and such a file must keep reaching the printer.
   The refusal comes before the printer is asked anything.
7. Keep the test of what a print file looks like in `internal/printfile`,
   beside `sniff`, and use the same magic constants.
8. Key the server's preview and analysis caches by the file's SHA-256 when the
   storage knows it. Fall back to size and modification time when it does not.
   The old print details the tester saw came from the web app (rule 9). This rule
   closes the smaller case of a replace with the same size in the same second.
9. In the web app, drop the stored file description (`#described` in
   `packages/svelte/src/data/storage.svelte.ts`) for every path that an
   upload, move or delete changes. These are the uploaded path, both ends of a
   move and the deleted path. A description read that started before the change must
   not record its answer after it.
10. In the web app, an upload without `replace` first looks up what the path
    holds and sends no bytes onto a taken name. An upload into the folder on
    screen reads the folder's listing the page already holds. An upload into
    any other folder asks the server (`stat-storage-entry`). The question
    only saves sending a large file for nothing. The server's own check is
    what decides. After a taken name or a file that is not a print, and after
    no other error, it reads the rest of the upload's body. It reads up to the
    upload bound and for at most 10 seconds, and closes the connection after
    its answer. The 10 seconds are one deadline for the whole read, so a
    client that sends a byte at a time cannot hold the server. A refused
    upload still on its way after them is reset. A browser sends the whole
    body before it reads the answer. A server that closed while bytes
    were still arriving would reset the connection, and the browser would
    lose the refusal. Show a name a file holds as its own row state,
    "name taken", with a Replace button. This applies when the page asked or
    the server answered 409 `core.storage/FILE_NAME_TAKEN`. Replace sends that one file again
    with `replace=true`. Show a name a folder holds as the row state "a folder of that
    name is already there", with no Replace. This applies when the page asked
    or the server answered 409 `core.storage/FOLDER_NAME_TAKEN`. The other files of the batch go
    on uploading, and no dialog stops them.
11. In the web app, a move of several entries runs every move it can, then
    asks one question about all moves refused with 409
    `core.storage/FILE_NAME_TAKEN`. The question lists the names and has the
    buttons "Replace all" and "Skip". "Replace all" sends those moves again with `replace: true`.
    A rename asks the same question about its one name, with the buttons
    "Replace" and "Skip". A move refused with `core.storage/FOLDER_NAME_TAKEN`
    is reported as refused and is not asked about.

12. In the web app, a file dropped on a printer's page with "Save to
    storage" on is uploaded without `replace`. When a file holds its name in
    the chosen folder, the page asks the same question it asks about a name
    the printer holds, naming the storage. Replace uploads it again with
    `replace=true` and goes on with the send or the print. Cancel sends
    nothing, and the storage's file stays. When a folder holds the name, the
    send ends and a message says why.

## rejected

| option | why not |
|---|---|
| keep the previous version (trash or `.bak`) | needs a disk budget and a cleanup policy. A separate feature, can come on top of rule 1 later |
| rename the new file to `name (1).gcode` | the person may print the wrong copy, and no common file API does it by default |
| `If-None-Match: *` and `If-Match` headers instead of `replace` | closer to HTTP, but the printer send already uses `replace`. See the note under this table |
| the `Overwrite` header of PrusaLink | this API is not the PrusaLink API, and no other route in it has that header |
| check the taken name inside each provider | every module provider would have to change, and the SDK contract says a write replaces |
| accept any bytes and hide the Print button when the server read no slicer details | G-code from another slicer can have no details we read, and it must stay printable. A ZIP would still use the disk |
| check the whole file as G-code | slow on a 200 MB upload, and a text file that is not G-code is not dangerous to keep |

The printer send already uses `replace`, so one shape in one API is easier to
learn. `If-Match` against a digest can come later if two uploads at once
become a problem.

## open items

- The taken-name check and the write are two steps, held together by a lock
  in the server's memory (rule 3). A second process that writes the same
  storage, or a person who changes the folder directly, does not take that
  lock. A create-only write in the provider, such as `RENAME_NOREPLACE`,
  would close it if several processes ever write one storage. The lock is
  held for the whole upload, so a second upload of the same name waits for
  the first to finish before it gets 409. Creating a folder and deleting take
  no lock, so a folder made at a name while a file is being uploaded there
  is not serialised with that upload.
- The web app decides "printable" with three different patterns
  (`domain/print-file.ts`, `shell/storage/presentation.ts`,
  `file-detail-screen.svelte`). Only one of them accepts `.3mf`. This is not
  part of that report.
- The storage page has no live event for a file that changes on the server.
  A change made from another tab, the API or a module is not seen until the
  page reads the folder again. `prusa-connect.file.changed` is documented
  in the event reference but has no publisher.
