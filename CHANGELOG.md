# Changelog

All notable changes to techo5-netbird. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.4.0] - 2027-01-01

### Added

- `techo5-netbird dns on|off`: names from the mesh, off by default. On, the add-on puts NetBird's
  resolver ahead of the name servers in `/etc/resolv.conf` while it answers, and takes it out when
  NetBird is not connected, does not answer or is stopped; the device's own name servers stay in the
  file for every other name. Names have to be entered in full. The setting is kept in `config.json`
  (`dns`) and does not restart NetBird, whose own handling of the system's DNS stays off. `status`
  shows the setting, and the resolver's address or why it is not in use. What turning it on hands over
  is in the README.

### Changed

- NetBird's client 0.86.1 instead of 0.85.1, pinned by its size and SHA-256 as before. An update
  fetches it and deletes 0.85.1. From 0.86.0 on, packet loss no longer drops control messages on links
  through a relay over QUIC, where the relay has 0.86.0 too.

## [0.3.0] - 2026-12-15

### Added

- `techo5-netbird pq-mlkem off|permissive|strict`: NetBird's post-quantum ML-KEM exchange
  (netbirdio/netbird#7098), off by default. Permissive adds a post-quantum preshared key to links
  with peers that have it on and keeps the others as they were; strict connects only to such peers.
  The mode is kept in `config.json` (`pq_mlkem`), said on `join`, and written into a joined device's
  profile before NetBird starts; a new mode restarts NetBird. `status` shows the mode set, the one
  NetBird runs, and how many connected peers have a quantum-resistant link. Rosenpass stays off. New
  keys a peer starts toward the device need TECHO5's release after v1.6.76, whose firewall lets them
  in on `netbird0` ([HuskerMinion/techo5#1016](https://github.com/HuskerMinion/techo5/issues/1016));
  before it, links keep working and stay quantum-resistant.

### Changed

- NetBird's client 0.85.1 instead of 0.84.0, pinned by its size and SHA-256 as before. An update
  fetches it and deletes 0.84.0. 0.85.0 brought the ML-KEM exchange; with it off, links are as
  before.

- The add-on is built with Go 1.26.11 instead of 1.26.0, with the Go standard library's security
  fixes since 1.26.0. `go.mod` names the toolchain, and the release and CI workflows build with it.

## [0.2.2] - 2026-12-01

### Changed

- NetBird's client 0.84.0 instead of 0.83.2, pinned by its size and SHA-256 as before. An update
  fetches it and deletes 0.83.2. Among NetBird's fixes, on Linux a drop rule in an access policy now
  drops traffic before DNAT, so it can no longer open a published port. The add-on's calls of
  NetBird's command line were checked against 0.84.0's reorganized flags: `up` still takes the setup
  key from `NB_SETUP_KEY`, and the daemon options still go to `service run`.

## [0.2.1] - 2026-11-27

### Changed

- NetBird logs only warnings and errors. At info it wrote a line for every health probe, which the
  add-on's status poll starts every 30 seconds or so, and a stat line per peer: about 7 MB a day on an
  Echo's flash, by hand or on the card.

## [0.2.0] - 2026-11-26

For TECHO5's add-on catalog (TECHO5 v1.6.53 and later,
[HuskerMinion/techo5-addons#3](https://github.com/HuskerMinion/techo5-addons/issues/3)).

### Added

- Installed from TECHO5's **Add-ons** card, the add-on keeps everything in the state folder TECHO5 gives
  it, writes nothing to `rc.local`, and logs to the card. TECHO5 starts it and keeps it running.
- There, NetBird's client archive comes from the catalog, which pins it beside the add-on
  (`addon.json`'s `files`); the add-on checks it against its own pin and never downloads it itself.
- On its first start without a peer, a catalog install takes over an install by hand (out of
  `rc.local`, stopped, its peer and settings moved, `/data/techo5-netbird` deleted), or else the peer
  TECHO5's built-in NetBird left behind.
- An `arm` build beside `arm64`: the catalog gives every device the `arm` one, as TECHO5's own programs
  are 32-bit. It needs a 64-bit kernel for NetBird's `linux_arm64` client, and says so on one without.
- Each release has `addon.json`, `SHA256SUMS` and a build provenance attestation.
- The system's sbin folders are added to `PATH` where missing: TECHO5's add-on manager starts add-ons
  without them, and the firewall check and NetBird's client need `iptables-legacy` and `ip`.

### Changed

- NetBird's client 0.83.2 instead of 0.81.4, pinned by its size and SHA-256 as before. An update
  fetches it and deletes 0.81.4. NetBird's updater stays off on Linux in 0.83.2 as well: it only reports a
  new version and never installs one.
- Release assets are `techo5-netbird-arm` and `techo5-netbird-arm64`, with `SHA256SUMS`, instead of
  `techo5-netbird` and `techo5-netbird.sha256`. `tools/install.py` installs `techo5-netbird-arm64`, and
  still the old names with `--version` for a release before 0.2.0.
- An install by hand stops NetBird when a catalog install is on the device, and `install`,
  `uninstall` and `tools/install.py` point to the card there.

## [0.1.1] - 2026-11-21

For TECHO5 v1.6.47, which took the built-in NetBird out and keeps its peer for `migrate`.

### Changed

- `tools/install.py` asks you to turn TECHO5's NetBird switch off only when it is on, and `migrate`
  advises leaving it off only on TECHO5 up to v1.6.46: from v1.6.47 there is no switch.
- The READMEs say what changes with v1.6.47 and list the TECHO5 releases the add-on was tested on.
- `tools/install.py` shows the status at once on a device with no peer yet, instead of waiting a
  minute for a connection that cannot come.
- The READMEs list the tests since 0.1.0: a fresh join with a new setup key, and a TECHO5 update
  (v1.6.45 to v1.6.46) with the add-on running.

## [0.1.0] - 2026-11-19

The first release: NetBird for TECHO5 devices as an add-on outside TECHO5, as proposed in
[HuskerMinion/techo5#580](https://github.com/HuskerMinion/techo5/issues/580).

### Added

- NetBird's own client 0.81.4 for arm64, downloaded by the device from NetBird's release and checked
  against a pinned size and SHA-256 before it is unpacked.
- `install`: copies the add-on to `/data/techo5-netbird`, adds its marked line to TECHO5's
  `rc.local` and starts it; run again, it is an update.
- A supervisor that keeps NetBird running, restarts it with a backoff, and holds it back while
  TECHO5's firewall rule for `netbird0` is missing, Home Assistant's link has no encryption key, or
  TECHO5's own NetBird or Tailscale is on.
- `migrate`: takes over the peer of TECHO5's built-in NetBird, name, address and management server
  included, with no new setup key.
- `join`: joins with a setup key that the device asks for on the terminal and never keeps.
- `routes`: routes from the mesh, off by default, and then only to the listed IPv4 networks; a route
  to any other network is deselected again within 15 seconds.
- `status`, a rotating log, and `uninstall` (with `--purge` to delete the peer too).
- `tools/install.py`: install and update from your computer in one command, over SSH.
- READMEs in English and German, and [docs/client-binary.md](https://github.com/tioan/techo5-netbird/blob/main/docs/client-binary.md) on why the add-on
  uses NetBird's own binary.

[Unreleased]: https://github.com/tioan/techo5-netbird/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/tioan/techo5-netbird/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/tioan/techo5-netbird/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/tioan/techo5-netbird/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/tioan/techo5-netbird/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/tioan/techo5-netbird/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/tioan/techo5-netbird/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/tioan/techo5-netbird/releases/tag/v0.1.0
