### Security
- The web app's page is sent with a Content-Security-Policy that limits a module's scripts, images, fonts, frames and requests to the server's own origin. The policy is defence in depth, because a module can still send data by opening another site in the window. `core.frontend.content_security_policy: report-only` reports what the policy would block without blocking it.
- The API reference page at `/docs` no longer lets a file of the server run as a worker or a service worker. Its renderer still starts the worker it builds in the page.

### Changed
- The server refuses to start when `core.diagnostics.send_url` has a host with a character other than letters, digits, hyphens and dots, such as an IPv6 address in brackets or an underscore. Use a DNS name instead, in punycode when it is not ASCII.
- A module's code in the web app can no longer start a Web Worker, a shared worker or a service worker, because the page's policy carries `worker-src 'none'`.
- Every answer the server's handlers send without a Content-Security-Policy of their own now carries `default-src 'none'; sandbox`. An API answer, a web app file or a module file opened in a frame, a pop-up or a tab runs no script and loads nothing. A module's own HTML file no longer works as a framed page.
