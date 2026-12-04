---
title: "ADR-20261201-ptp: the app page is sent with a content security policy"
description: "The server sends the app's entry document with a Content-Security-Policy that limits scripts, connections, frames and forms to the page's own origin, and names the import map by its hash."
date: 2026-12-01
status: proposed
supersedes: []
amends: [ADR-20260911-4p6, ADR-20261113-ctk]
tags:
  - adr
  - frontend
  - extensions
  - security
---
# ADR-20261201-ptp: the app page is sent with a content security policy

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20260911-4p6](20260911-4p6-a-module-extends-the-ui-through-one-library-and-four-slots.md) and [ADR-20261113-ctk](20261113-ctk-a-module-tab-may-ask-for-a-cross-origin-isolated-page.md)

A Content-Security-Policy is a response header that tells the browser what a
page may load and where it may send data. Rule 22 of ADR-20260911-4p6 says the
page's policy carries `connect-src 'self'` and allows module scripts from
`'self'` only. ADR-20261113-ctk lists as an open item that the web app sends
no policy. This record sends it.

A module bundle runs in the app's own document. The policy keeps a bundle to
the origin of the server for loading scripts and for the direct ways a page
sends data: a request, a form and a frame. It is defence in depth. A page can
still navigate the window, or open a new one, to an address of another origin,
and that address carries data. No directive covers a WebRTC connection. The
policy also does not stop a bundle from calling `eval`, which rule 4 allows.

## rules

1. The server sends the app's entry document with a `Content-Security-Policy`
   header. Every answer that is the entry document carries it. That means the
   root, `/index.html`, every address the app's router owns, a 304, and HEAD,
   compressed or not, and the page of a tab that asks for isolation.
2. The policy is:
   `default-src 'self'; script-src 'self' 'unsafe-eval' <hashes>; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; worker-src 'none'; form-action 'self'; base-uri 'none'; object-src 'none'`.
   `connect-src` also names the origin of `core.diagnostics.send_url`, to
   which the browser uploads a diagnostics bundle. The portal is named only
   while `core.diagnostics.enabled` is not switched off and the build carries
   the bundle. An install whose first run chose open access offers the bundle
   only with `core.diagnostics.enabled: true`, and still names the portal.
   The server reads that choice while it runs and builds the policy once. A frame, a font, a manifest and a media file fall back to
   `default-src`.
3. `<hashes>` is one `'sha256-...'` source for each inline script of the
   entry document. The build writes one, the import map of rule 27 of
   ADR-20260911-4p6. The server reads the document once and hashes the scripts
   it finds, so a build that writes another inline script is allowed that
   script and no other.
4. `style-src` keeps `'unsafe-inline'`. A module's bundle puts its stylesheet
   in a style element it creates, and the library sets style attributes.
   `script-src` keeps `'unsafe-eval'`. The web view of PrusaSlicer runs each
   call it makes into the page through `eval`, and probes the page with
   `new Function`. Without the keyword it shows a page for an outdated
   browser and none of its calls reach the app. The policy still refuses
   scripts of another origin, inline scripts other than the import map, and
   connections to other origins, which is what it is for. A module bundle
   already runs as a script of this origin, so `eval` gives it nothing new.
   The policy is the same for every client.
5. The policy is the same for every viewer and every address. It is not
   relaxed for a module, and a module's `networkAccess` declaration does not
   widen it.
6. A module's frame of a device's own page (rule 13 of ADR-20261113-ctk) is
   refused, because `frame-src` is `'self'`. The server does not know the
   origin of a device's page. Rule 13 is served when the server derives the
   allowed origins from its device records. Until then a module offers the
   link that opens the device's page in a window of its own.
7. A module's own frame of a page of this origin, such as the reference page
   at `/docs`, works.
8. `core.frontend.content_security_policy` is `enforce` or `report-only`, and
   the default is `enforce`. With `report-only` the same policy is sent in
   `Content-Security-Policy-Report-Only`, and no `Content-Security-Policy`
   header is sent. Any other value is refused at start.
9. The page starts no worker. `worker-src 'none'` refuses a Web Worker, a
   shared worker and a service worker, on every page of the app and for every
   module. A worker runs under the policy of its script's response, and a
   service worker can answer an address with a document that has no policy.
   A worker started from a module's URL is refused on every page, the isolated
   page of ADR-20261113-ctk included.
10. Every answer a handler of the main listener writes that carries neither
    `Content-Security-Policy` nor `Content-Security-Policy-Report-Only` is
    sent with `default-src 'none'; sandbox`. A browser that opens such an
    answer as a document, in a frame, a pop-up or a tab, runs no script in it
    and loads nothing through it. An API answer, a problem document, a file of
    the app other than the entry document and a file of a module's bundle are
    such answers. The rule does not follow
    `core.frontend.content_security_policy`: it is enforced in both modes. The
    device listener and the metrics listener are other origins and are not
    covered. Rule 7 still holds, because the reference page has a policy of
    its own.
11. The reference page at `/docs` allows a worker from a `blob:` address
    only: `worker-src blob:`, for the core's page and for a module's page. Its
    renderer builds the worker it starts from a blob. A page of this origin
    can reach the reference page's window through a frame or a pop-up and
    register a file of the server as a service worker there. That worker
    would answer an address with a document that has no policy. With `blob:`
    alone no file of this origin is a worker script on that page.

## enforcement

| rule | gate |
|---|---|
| 1, 2 | `TestTheAppDocumentIsSentWithAContentSecurityPolicy` in `internal/transport/http/httpapi` |
| 1 | `TestTheAppPolicyHoldsOnEveryFormOfTheDocument` in `internal/transport/http/httpapi` |
| 1 | `TestThePolicyIsSentWithAGzipAnswerToo` in `internal/transport/http/httpapi` |
| 1, 8 | `TestAChangeOfPolicyIsNotAnsweredWithA304` in `internal/transport/http/httpapi` |
| 1, 8 | `TestTheEntityTagMovesWithThePolicy` in `internal/transport/http/httpapi` |
| 2 | `TestTheOriginsTheServerSendsToAreNamedInConnectSrc` in `internal/transport/http/httpapi` |
| 2 | `TestNoSendOriginIsListedWhileDiagnosticsAreOff` in `internal/app/config` |
| 2 | `TestASendAddressTheBrowserCannotPostToIsRefused` in `internal/app/config` |
| 2 | `TestAnUppercaseSendHostIsKeptInTheSendOriginsInLowercase` in `internal/app/config` |
| 3 | `TestTheAppPolicyNamesEveryInlineScriptByItsHash` in `internal/transport/http/httpapi` |
| 3 | `TestTheAppPolicyIsReadFromAnEntryDocumentStoredOnlyAsGzip` in `internal/transport/http/httpapi` |
| 4 | `TestTheScriptPolicyAllowsEvalForThePrusaSlicerWebView` in `internal/transport/http/httpapi` |
| 5 | none |
| 6 | none |
| 7 | none |
| 8 | `TestAReportOnlyPolicyIsSentInItsOwnHeaderAlone` in `internal/transport/http/httpapi` |
| 8 | `TestTheAppPolicySwitchReachesTheMount` in `internal/app` |
| 8 | `TestTheAppPolicyIsEnforcedUnlessTheOperatorAsksToOnlyReportIt` in `internal/app/config` |
| 9 | `TestTheAppDocumentIsSentWithAContentSecurityPolicy` in `internal/transport/http/httpapi` |
| 10 | `TestAnAnswerWithNoPolicyOfItsOwnIsSentInert` in `internal/transport/http/httpapi` |
| 10 | `TestAPreflightAndARefusedMethodAreSentInertToo` in `internal/transport/http/httpapi` |
| 10 | `TestEveryOtherFileOfTheAppIsSentInert` in `internal/transport/http/httpapi` |
| 10 | `TestAPolicyOfItsOwnIsKept` in `internal/transport/http/httpapi` |
| 10 | `TestTheDefaultPolicyWriterForwardsHijackFlushAndUnwrap` in `internal/transport/http/httpapi` |
| 10 | `TestTheDefaultPolicyWaitsForTheFinalStatus` in `internal/transport/http/httpapi` |
| 10 | `TestAnAnswerOf304IsFilledLikeAnyOther` in `internal/transport/http/httpapi` |
| 10 | `TestAReportOnlyPolicyIsSentInItsOwnHeaderAlone` in `internal/transport/http/httpapi` |
| 11 | `TestTheReferencePageStartsAWorkerFromABlobOnly` in `internal/transport/http/httpapi` |

## rejected

| option | why not |
|---|---|
| `Content-Security-Policy-Report-Only` only | the policy is meant to refuse, so it is enforced by default. Report-only stays as a value of the key in rule 8 |
| `'unsafe-inline'` in `script-src` for the import map | it allows every inline script. A hash allows the one |
| a nonce for the import map | the document is one stored file for every viewer, so a nonce needs a rewrite and a new entity tag for each answer |
| `frame-src 'self' http: https:` | a bundle could then send data to any origin through the address of a frame |
| `frame-src 'none'` on the page in place of rule 10 | a pop-up of a same-origin answer still gets no policy, and a module's frame of `/docs` (rule 7) stops working |
| `frame-ancestors 'none'` in the fallback of rule 10 | `default-src 'none'` already stops what a framing page does through the frame, so it adds a second string for no gain |
| a second policy on script answers that lets a module's worker reach this origin | no code of the app or of a shipped extension starts a worker, and a service worker would still need its own refusal |

## open items

- `style-src 'unsafe-inline'` goes when the loader attaches a module's CSS
  without an inline style element.
- A `frame-ancestors` directive, with a configured list of ancestors of its
  own. The policy sends none, so any page may frame the app, which the Home
  Assistant panel relies on.
- The origins for `frame-src`, derived from the device records, as rule 6
  says.
- An answer the HTTP library writes itself, for a request it cannot parse,
  carries no policy.
