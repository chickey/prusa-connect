### Fixed
- The PrusaLink driver no longer records spurious failed or stopped prints when the MK3S is power-cycled while PrusaLink is running. Job data is now only forwarded to the host once the printer reports elapsed print time, which filters out the transient job state the firmware emits during power-on and power-off.
