---
title: "ADR-20261201-rag: sign-out starts a new page"
description: "Sign-out, an expired session and a switch of the signed-in person load a new document, and a first sign-in after another person clears the storage the app does not keep."
date: 2026-12-01
status: proposed
supersedes: []
amends: [ADR-20260911-4p6]
tags:
  - adr
  - frontend
  - modules
---
# ADR-20261201-rag: sign-out starts a new page

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20260911-4p6](20260911-4p6-a-module-extends-the-ui-through-one-library-and-four-slots.md)

A module bundle is an ES module that runs in the page with the page's own
authority. The browser cannot unload it. Its code, the variables it holds and
anything it changed in the page, such as `fetch` or a prototype, stay for as
long as the document stays. A page that only resets its stores on sign-out
therefore runs the first person's module code for the next person.

## rules

1. When the person signed in leaves, the session expires, or another person
   signs in without a sign-out between, the app loads a new document. It uses
   `location.replace`, so the old page is not in the history. The old document
   draws nothing from the moment the person leaves. A logout that PrusaSlicer
   or another app sends runs the same sign-out as the page's own button.
2. Before that load the app resets its stores and the module loader, and clears
   the storage in rule 4. The new document starts at the sign-in address. When
   the core ended the session, the address carries the page the person had
   open, and the new document shows that the session ended.
3. When a person signs in and this browser last held another person, or no
   person is recorded, the app clears as in rule 4 before any signed-in screen
   draws. It loads no new document, because no module has run in that document
   yet: the screens before a sign-in import no bundle
   ([ADR-20261203-qza](20261203-qza-the-extensions-screen-imports-no-module-bundle.md)). This covers a password, the callback of an identity provider that
   lands on a document already signed in, and a session the slicer opens. The
   id of the last person is kept in `localStorage` under `pcl.person.last`. A
   change of person inside one document records the new person before the
   load, so the next document does not clear again.
4. The app removes every key from `localStorage` and `sessionStorage` of its
   origin except an explicit allow-list. The list is what `@prusa/connect-ui`
   exports as `CORE_STORAGE_KEYS` and `CORE_STORAGE_PREFIXES`, the core's own
   preferences, plus `pcl.person.last` and the language. A key a
   module wrote outside these names is removed. The same clearing runs on every
   case in rule 1 that ends a person's page. The app also deletes every
   IndexedDB database and every Cache API cache of its origin, and unregisters
   every service worker. It registers no service worker and keeps nothing in
   these stores itself. Each step is guarded, so a missing or refused API is
   skipped. The new document loads when the steps end or after two seconds,
   whichever is first.
   A module can still write storage after that clear, from a timer or a
   `pagehide` handler. The app therefore leaves a note in `sessionStorage` when
   a person leaves, and the new document clears the storage once more, before
   it mounts, when it finds the note. That clear keeps the note that the
   session ended.
5. A module keeps its records in `host.store`, which the server holds for each
   person, and not in raw `localStorage`.
6. Inside PrusaSlicer or another app that shows the page
   ([ADR-20261125-x5c](20261125-x5c-an-app-that-shows-the-page-drives-it-as-prusaslicer-does.md)),
   the new document asks the app for its configuration as every page does.
   A logout the app sends runs the page's sign-out, and the page sends no
   `LOGOUT` back for it. When the person signs out on the page, the page still
   sends `LOGOUT` to an app other than PrusaSlicer before it loads the new
   document. The app opens no page session until the person signs in again in
   the app. A session that expired inside an app stays marked as refused across
   the load. The page then says to sign in again from the app.

## enforcement

`frontend/src/lib/stores/person-stores.svelte.test.ts` signs a person out and
in, and checks the page load and the keys that remain.
`frontend/src/lib/stores/browser-state.svelte.test.ts` checks the deletion of
databases, caches and service workers with the APIs present, missing and
refused, the wait limit, and the record of the last person.
`frontend/src/app.svelte.test.ts` checks four things. A sign-in after another
person, or after nobody, clears before any screen draws and loads no document.
The same person's sign-in clears nothing. A return address from an identity
provider survives the clearing. The old document draws nothing while a leave
waits, including a leave that begins during the clearing.
`frontend/src/app-slicer.svelte.test.ts` and
`frontend/src/lib/slicer/bridge.svelte.test.ts` check that a logout from the
app runs the page's sign-out and sends no `LOGOUT` back.

## rejected

| option | why not |
|---|---|
| unload the module's code on sign-out | an ES module cannot be unloaded, and what it patched stays |
| clear only the keys that start with `module:` | a module that keeps its own keys keeps them for the next person |

## consequences

- A module's `beforeunload` handler can make the browser ask before the load.
  If the person stays, the old document stays and draws nothing.
- Cookies a module sets through `document.cookie` are not removed.
- A module can remove the app's note in `sessionStorage`. The second clear
  therefore protects against a careless module, not a hostile one.
- A module can create an IndexedDB database again while the app waits for the
  deletion.
- Another tab learns of the sign-out only from the event stream or its next
  request.
- A module can write `pcl.person.last`, so a hostile module can make the next
  sign-in look like the same person.
- When the browser blocks storage, the app cannot tell that the person
  changed, and it clears at every first sign-in of a document.
