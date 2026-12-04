### Fixed
- A print start on a Buddy printer no longer ends as unanswered when the printer takes more than 60 seconds to begin the print. The start now waits up to `start_print_deadline`, two minutes by default, and the connection stays open, though `POST /api/v1/devices/{device_id}/commands` still answers at `core.api.request_timeout`.
