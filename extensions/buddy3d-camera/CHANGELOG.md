# Changelog

What changed in this module, newest first. The top heading is the version
`module.yaml` declares and the version this process reports to the host, and
`changelog_test.go` fails when the three differ.

## 0.11.0 - 2026-12-10

### Added

- **Turn the picture by 90°** is the button with a round arrow over a camera's picture, beside the movement controls. Each press turns the picture a quarter further clockwise, and the fourth press turns it back. The core keeps the turn as the camera's own setting and turns the picture and the live view, so the button takes a person who may change the camera. The turn pad then turns the camera the way the picture shows, so Turn up moves the picture up. This release needs server 0.1.0-beta.4 or later.

## 0.10.5 - 2026-12-09

### Changed

- Built with Go 1.27.5.

## 0.10.4 - 2026-12-04

### Added

- The How to tab opens with a setup check: the data directory, the address cameras connect to, the camera port allowed and the port open, each marked done or not. A step not done says what to do and on which tab. Every step is shown, so a second missing grant no longer appears only after the first is fixed. An address found automatically says so. The Buddy3D cameras tab says when setup is not finished. `GET /status` answers `data_granted`, `port_granted` and `address_guessed`.

### Fixed

- The camera's setup says why Download local_cfg.tar is greyed out when the module cannot give a camera its address yet. That happens when no port or data directory was granted or the machine has no IPv4 address. Before, the button was greyed out with no reason beside it, and the reason was only on the extension's page.

## 0.10.3 - 2026-12-03

### Fixed

- Each download of `local_cfg.tar` makes a new token, so the camera has 15 minutes from the download. Before, the file carried the token made when the camera was first paired. A token whose time had run out, or one kept from a camera removed under the same name, could not pair the camera. The only way out was a name never used before.
- The extension's page marks a pairing whose camera was removed from its printer, and a person who may add cameras can forget it there. The core does not tell the module when it removes a camera, so the pairing stayed listed as assigned with no way to remove it.

## 0.10.2 - 2026-12-03

### Added

- The camera overlay, the How to and Buddy3D cameras pages and the names of the two settings show in Czech when the page is in Czech. The tab names, the setting descriptions and the camera type come from `module.yaml` and stay in English.

## 0.10.1 - 2026-12-02

### Fixed

- The speaker volume slider is blue in the speaker button's popover and in the Device tab of the settings. The Device tab drew it orange.
- Take a picture says that the picture was asked for. The new picture comes a moment later, and before nothing showed that the click was taken.
- Restart says that the camera is restarting, shows Restarting until it is connected again, and then says that it is back. If it is not back within three minutes, it says to check the camera's power and Wi-Fi.
- A camera that is not paired yet says so over its picture, with a button that pairs it and opens its setup. A paired camera that has not connected yet says to put local_cfg.tar on its microSD card. Before, nothing over an empty picture led to the pairing.

## 0.10.0 - 2026-12-02

### Added

- A How to tab on the extension's page under Settings, Extensions. It lists what a camera needs, shows the address and port the camera connects to, and walks through each step from adding the camera to its first picture. It also says what to check when a camera does not connect.
- The Settings tab names the two settings Camera connection address and Picture interval, and says plainly what each does. On a core that supports it, the address field shows the address cameras connect to now.

## 0.9.0 - 2026-11-26

### Added

- The camera's readings and controls are drawn over its picture, in the core's `camera-overlay` slot. That is on a printer's Cameras and Now tabs, in the camera wall on the Printers page and on a dashboard's camera card. Over a small picture only a running timelapse shows, with how long it has run. Opened in full, the picture also shows the Wi-Fi, the snapshot interval and the SD card. It also has a snapshot button, the speaker volume, the movement controls and a button that opens the settings.
- The settings open in a panel over the picture, in three tabs: Image, Storage and Device. Pairing a camera is in the same panel.
- The camera tells the core what is wrong with it, such as being offline or having a full SD card, and the core marks the picture with it.
- The SD card warns when at most 15% of it is free.
- A camera's status carries `timelapse_since`, the time the module first read its timelapse as running, so every browser counts the timelapse from the same start. A restart of the module starts the count again at the next status.
- The Buddy3D cameras page shows the cameras as cards, with filters and a picture of the product, and renames a camera that supports it. A connected camera on a printer links to that printer's Cameras tab.

### Changed

- Nothing is drawn under a camera in a printer's Cameras tab any more. What the section there held is over the picture.
- The module needs a server release 0.1.0-beta.3 or later, the first that draws the `camera-overlay` slot. A catalogue does not offer it to an older server.

## 0.8.1 - 2026-11-26

### Fixed

- Two messages sent to a camera at the same moment, such as new settings while the camera connects, no longer mix their contents. Each one reached the camera split, and the camera could read the settings of one message as part of the other.

## 0.8.0 - 2026-11-16

### Added

- While a camera is connected, the section under it has three tabs: Control, Settings and Information.
- Control turns the camera by a step you choose, from 1° to 90°, and sets its infrared mode and its video quality: SD, HD or Full HD. The live view asks for that quality.
- Settings chooses the one stream the camera runs: WebRTC, which the live view plays, RTSP for a video player, with its address to copy, or none. It also starts and stops a timelapse on the camera's SD card, sets the timelapse interval and sets the speaker volume. Each shows only on a camera that says it has it.
- Information shows the camera's name, which you can change, and its model, firmware, hardware, uptime and temperature. It also shows its network, with the IPv6 and MAC addresses, and its SD card.
- A camera that can restart is restarted from its section, after you confirm.
- The Wi-Fi is optional when you pair a camera. Under **Set wifi credentials**, `sdcard_cfg.txt` carries the name and password you type. Unchecked, it carries the token alone, and the camera keeps its Wi-Fi.
- Pairing has a **Use a custom time server** checkbox. Checked, it asks for a time server, a host with no port since the camera asks port 123 only, which `srv_cfg.txt` names.

### Changed

- A camera needs firmware 3.1.7 or later, the stable release, in place of 3.1.7-rc8.
- The module lives in the Prusa Connect repository, under `extensions/buddy3d-camera`, and its module path is `github.com/prusa3d/buddy3d-camera`. The namespace becomes `com.github.aux.prusa3d.buddy3d-camera`, and the camera type changes with it. Remove the old module, install this one, then add each camera on its printer and pair it again.

### Removed

- The module's time server on UDP port 12300, the `ntp_server` setting and the check that the time server answers. `srv_cfg.txt` names a time server only when pairing does, so a camera keeps its own.
- The warning that a camera's clock is not set. The flag it read says whether the camera's time zone is set, not its clock.

## 0.7.0

### Added

- The module is the cameras' time server, on UDP port 12300, and `srv_cfg.txt` names it with its port. A camera does not work without the right time, so this works on a network with no internet. The new setting `ntp_server` names another time server instead, on the internet or on your network, with a port or without.
- The module checks every minute that the time server answers. When it does not, the settings page and the camera's setup say so, before anyone sets up a camera. A camera that reports its clock is not set says so too.

### Changed

- A camera is set up from one file, `local_cfg.tar`, on its SD card, and needs firmware 3.1.7-rc8 or later. The archive holds the Wi-Fi and the token as well. Your browser makes it, and the Wi-Fi password does not reach the server. The QR code and the separate `srv_cfg` and `self-signed.pem` downloads are gone.
- A camera sends a picture at most every 10 seconds, as its firmware does. An interval under 10 seconds is refused, and the 5-second choice is gone.

## 0.6.2

### Fixed

- The arrows and the infrared picker under a camera no longer vanish when the module restarts. The module asks a camera what it can do each time it connects, and keeps the answer.

## 0.6.1

### Changed

- Pairing a camera always makes a new token. The field for a token the camera already held is gone; pair the camera again, with the new QR code, to replace it.

## 0.6.0

### Changed

- The module lives at the path of the repository it is released from. Its namespace follows, and so does the camera type it offers. Install it under the new path, and add its cameras again: a camera declared with the old type is no longer one this module offers.

## 0.5.0

### Added

- A camera that can turn is turned with arrows under the camera, one 10° step a press, and its infrared mode is chosen there: automatic, off or on. The camera answers whether it did it, and a refusal shows with the camera's code. It takes a person who may operate the camera, while the camera is connected.

## 0.4.0

### Added

- How often each camera sends a picture can be chosen under the camera, or switched off. A connected camera is told at once, and one that is offline is told when it connects. It takes a person who may operate the camera.

## 0.3.0

### Added

- The live view: play on a Buddy3D camera's picture opens a WebRTC connection straight from the camera to the browser. The module carries the signalling over the camera's session and none of the video.
- The module offers the camera type Buddy3D camera, which a person picks when adding a camera.

### Changed

- A camera is set up on a camera of the Buddy3D camera type, not on a push camera. The core grants the module its cameras, so pairing writes no grant.

## 0.2.0

### Changed

- The camera's status, its setup and the button that asks it for a picture are under the camera in a printer's Cameras tab. They are in the core's `camera-section` slot, in place of a section on the Status tab.
- A camera is set up on a push camera added in the core's Cameras card. The module no longer declares the push camera itself, and forgetting a camera leaves the push camera for that card to remove.

## 0.1.1

### Fixed

- A camera port still held by the process the module replaces is tried again every few seconds, instead of staying closed until the module restarts.

## 0.1.0

### Added

- Takes a Buddy3D camera's pictures over HTTPS and hands each one to a push camera of the core with `camera.accept`.
- Pairs a camera on a printer's page: the push camera, the grant, the token, the QR code, `srv_cfg` and the certificate.
- Sets the camera's snapshot interval over its Socket.IO session, and asks for a picture on demand.
