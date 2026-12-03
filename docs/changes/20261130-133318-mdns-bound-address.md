### Fixed

- A server bound to one address announced every address of the machine over mDNS, on every network. It now announces only the bound address, on the network that holds it, and listens for printers only there
