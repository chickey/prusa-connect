### Security
- Answers from a module's routes and files from its bundle are served as inert documents. Each one carries nosniff and a policy that runs no script, whatever the module sent.
- [sdk] An HTML or SVG page a module route answers with no longer runs script, and a worker started from a module's script cannot fetch. Draw the page in the module's `ui.entry` bundle and fetch from there.
- A module address refuses a service worker script: a request with the `Service-Worker` header is answered 403 `MODULE_SERVICE_WORKER_REFUSED`. `Service-Worker-Allowed` stays dropped from every module answer, as before.
