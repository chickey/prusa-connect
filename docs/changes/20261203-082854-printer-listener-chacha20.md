### Fixed
- A printer whose firmware offers only `TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256` can connect to the printers' own TLS listener. The listener now accepts that suite beside `TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256`, and its startup log line names both under `cipher_suites`, which replaces `cipher_suite`.
