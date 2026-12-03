### Added
- The Status tab of a printing printer that prints more than one object draws them on a plan of the bed, zoomed to the objects, and lists them. A person who may operate the printer can cancel one from either. It needs a printer that reports cancellable objects, such as Buddy firmware, and a file sliced with labelled objects.
- `GET /api/v1/devices/{device_id}/files` answers `objects` with the outline of each labelled object, when it is asked about one print file.
- [sdk] `connectorapi.File` has `ObjectsInfo`, the slicer's `objects_info` value as the device sent it. A driver fills it on the one file a listing is about.
