### Changed
- [sdk] A host opens no print from a new `/job/id` while `/state` is `IDLE` or `READY`. Before, such a reading opened a print and ended it at once. A driver reports a new id with a state that says the print is on the bed or has ended.
- [sdk] `connectorapitest` fails a driver that reports a new `/job/id` only while `/state` is `IDLE` or `READY`.

### Fixed
- A print started on a Buddy printer that was idle after a print no longer adds a second job under the number of the print before. That job ended at once with the outcome `unknown`, so Jobs showed one row too many and the job events told "started", "ended" and "started" again for one print.
