---
title: "ADR-20261203-qza: the Extensions screen imports no module bundle"
description: "The sign-in, the Extensions list and the screens of people and their access import no module bundle, and a module's own page imports only that module's bundle."
date: 2026-12-03
status: proposed
supersedes: []
amends: [ADR-20260911-4p6]
tags:
  - adr
  - frontend
  - modules
---
# ADR-20261203-qza: the Extensions screen imports no module bundle

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20260911-4p6](20260911-4p6-a-module-extends-the-ui-through-one-library-and-four-slots.md)

A module bundle is an ES module that runs in the page with the page's own
authority, and the browser cannot unload it. A screen that imports every bundle
therefore runs code of a module the person came there to remove or to judge.

## rules

1. Some screens import no module bundle. These are the sign-in screen, the
   Extensions list and the screens of people and their access.
2. The module loader's reload after a change of modules reads the listing and
   repeats the run it replaces. After a full run it imports every bundle. After
   a named run it imports the bundles named so far, and after neither it
   imports none.
3. The Extensions screen reads the resources listing. That is enough to show a
   refusal the listing decides, such as a library range no release satisfies.
   An import or setup failure shows on the extension's own page.
4. The settings of one module are drawn on the module's own route. The outlet
   there imports that module's bundle and no other, and it imports the bundle
   of the module the address names now when only that name changes.

## enforcement

`frontend/src/lib/screens/extensions.svelte.test.ts` and
`frontend/src/lib/screens/module-free-screens.svelte.test.ts` check that the
screens import no bundle.
`frontend/src/lib/screens/extension-detail.svelte.test.ts` checks that an
extension's page imports the bundle of the extension it shows, also after the
address names another one. `frontend/src/app.svelte.test.ts` checks that the
sign-in reads no module listing.

## rejected

| option | why not |
|---|---|
| keep the Extensions screen loading every bundle | a module could hide its own row there, and the person who removes modules would run them |

## consequences

- A bundle imported earlier in the same document keeps running on the
  Extensions list. The screen imports none itself, and it cannot unload one.
- After a change of modules the loader repeats the run it replaces. It imports
  the newly enabled module too when an earlier screen ran a full or named run.
