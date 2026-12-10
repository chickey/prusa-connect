### Changed
- The history now holds printer measurements for 30 seconds before it writes them, which cut its disk writes to about a quarter with three printers. A power cut loses up to the last 30 seconds of measurements, and a chart opened during a print can show a straight line over those 30 seconds.

### Added
- The setup wizard warns that the history wears out an SD card, and suggests a USB SSD or a high-endurance SD card on a Raspberry Pi
