---
title: "ADR-20261202-776: a module answer is an inert document"
description: "The core sends nosniff and a policy that runs no script with every module answer, scripts included, and refuses a request for a service worker script at a module address."
date: 2026-12-02
status: proposed
supersedes: []
amends: [ADR-20260911-4p6, ADR-20261118-nnm]
tags:
  - adr
  - modules
  - security
---
# ADR-20261202-776: a module answer is an inert document

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20260911-4p6](20260911-4p6-a-module-extends-the-ui-through-one-library-and-four-slots.md) rule 31 | Amends [ADR-20261118-nnm](20261118-nnm-a-module-asks-the-operator-for-the-request-headers-it-reads.md) rule 6

A module's routes and the files of its bundle are served on the origin of
the core. The app and other programs read them as data. A person does not
open them as pages. The core therefore decides how a browser treats them, and
the module does not.

The policy goes on scripts too. A frame opened on a script answer is a
document of this origin whatever nosniff says, and its window can fetch from
any origin. A worker started from a module's script runs under the policy and
fetches nothing.

## rules

1. The core sends `X-Content-Type-Options: nosniff` with every answer of a
   module route and every file of a module bundle. It sets the value after the
   module's headers are filtered, so a module's own value is replaced.
2. The core sends `Content-Security-Policy: default-src 'none'; sandbox` with
   every such answer, scripts included. It replaces a policy the module wrote.
   A page of the app that loads a module's script with `import` or a script
   element runs it under the page's own policy.
3. A 304 gets nosniff and the policy too. A browser updates the headers of
   the answer it stored from a 304, so an answer it cached without the policy
   takes the policy.
4. The rules cover a module reached at its namespace address and at an
   operator's root mount.
5. The page the core writes at a module address for a browser with no
   credential keeps its own policy, which loads nothing and runs no script.
6. `Service-Worker-Allowed` stays out of every module answer, because the
   response-header allowlist of ADR-20261118-nnm rule 6 does not pass it.
7. A request to a module address that carries the `Service-Worker` request
   header is answered 403 `MODULE_SERVICE_WORKER_REFUSED` before the module
   runs. A browser sends the header when it fetches a service worker script.

## enforcement

| rule | gate |
|---|---|
| 1, 2, 4 | `TestAModuleAnswerThatABrowserCouldRenderAsADocumentIsInert` in `internal/transport/http/httpapi` |
| 2 | `TestAModuleScriptCarriesThePolicyToo` in `internal/transport/http/httpapi` |
| 1, 2, 4 | `TestAModuleBundleFileIsInert` in `internal/transport/http/httpapi` |
| 3 | `TestANotModifiedAnswerCarriesThePolicy` in `internal/transport/http/httpapi` |
| 2 | `TestAnInformationalStatusLeavesTheHeaderOpenForTheFinalAnswer` in `internal/transport/http/httpapi` |
| 1, 2 | `TestTheWrapperKeepsWhatAStagedRouteAndAFlushNeed` in `internal/transport/http/httpapi` |
| 4, 7 | `TestAModuleAddressServesNoServiceWorker` in `internal/transport/http/httpapi` |
| 6 | `TestAModuleCannotSetTheCoresHeaders` in `sdk/routesapi` |
| 1, 2, 4 | `TestAModuleRouteIsMountedUnderItsNamespaceAndAuthorized` in `internal/app` |
| 1, 2, 4 | `TestAModuleMountedAtARootPrefixIsReachedThereOnTheRealSurface` in `internal/app` |

Rule 5 is held by `TestABrowserWithNoCredentialGetsThePageOfTheModulesAddress`.
No gate runs a browser. Four browser checks have no gate. A frame opened on a
module script reaches no other origin. A worker started from a module script
fetches nothing. A document a browser cached without the policy takes it from
the next 304. The app still loads a module's `ui.entry` and its chunks while script
answers carry `default-src 'none'; sandbox`, because a script's own answer policy does
not govern the page that imports it. The browser sends the `Service-Worker` header only with the
script a worker is registered with, and not with a script the worker loads
through `importScripts`. A worker registered from a module address before this
version stays registered, because its update fetch gets the 403 and the
browser keeps the worker it has.

## rejected

| option | why not |
|---|---|
| the policy left off a script | a frame opened on a script answer is a same-origin document that can fetch any origin, with nosniff or without |
| the policy only on types known to render as a document | a type missing from the list, or a second Content-Type value, would be served without it |
| refusing `Service-Worker-Allowed` only | a script could still register a worker at its own scope, and the worker outlives the module |
