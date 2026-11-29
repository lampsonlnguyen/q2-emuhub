# iPod Games for Q2 Pod

A curated store for native recreations of iPod Click Wheel games on the Shanling Q2.
Open Library > Apps > iPod Games. Browse a game, then select Download and install.
The firmware's own Q2SPOT/1 list UI supplies theme, status bar, wheel and touch navigation.
Downloads run asynchronously; the list refreshes every two seconds.

| Game | Source | Initial catalog |
|---|---|---|
| Challenger Deep | Carbon-66/Q2-ChallengerDeep | Release 1.0 (asset named 1.1) |
| Mini Golf | lampsonlnguyen/q2-minigolf | In development, no release |
| Peggle (Pego) | lampsonlnguyen/q2-pego | v1.0.0-beta.1 |
| Vortex | Carbon-66/Q2-Vortex | 1.0 |
| Zuma | lampsonlnguyen/q2-zuma | 1.2.0-beta.6; install Devices first |

## Installation

Target Q2 Pod 1.9.6 or newer. Download the CI artifact, extract the inner
q2-ipodgames.zip at the SD card root (including hidden .ipodgames), and
open Library > Apps. After installing a game, supply your own original IPG
in the game's folder as indicated. Open Library > Games to launch it. The
native ports are separate projects; this is not an emulator or a source
of original commercial game files.

## Source list

catalog.json is the curated list embedded at build time. Each published entry
pins the GitHub repository, release tag, exact ZIP filename and SHA-256
reported by GitHub. To add a game or update a version, review the upstream
release, record its digest, confirm the archive folder and executable names,
and rebuild the store. Beta packages are explicitly identified. No automatic
latest-release updates in this first version.

## Safety and limitations

Verified TLS (system and bundled CA roots), HTTPS-only GitHub asset redirects,
SHA-256, compressed/expanded size caps, staged extraction, restricted paths,
regular files only, Q2 manifest and MIPS ELF checks. Never overwrites an
existing game directory or touches saves/IPGs. If a port needs a dependency,
install it first via the firmware App Store. For updates and removal, use
the firmware App Store when supported; otherwise back up saves and update
manually. Firmware may need a return to Library or reboot to rescan Games.

A correct system clock is needed for TLS. The app does not disable certificate
checks. The Go runtime uses softfloat MIPSLE and the NaN2008 ELF flag following
q2-plex's build approach. Host CI is not a physical-device compatibility test.

## Build

Requires Go 1.22+, Python 3, and a CA bundle (Q2_CA_FILE overrides the Linux
default). Run:

    go test -race ./...
    sh build.sh

Package: dist/q2-ipodgames.zip. Includes 52px/40px icons and a 96px shortcut
pane for Q2 Pod 1.9.6. Logs: /tmp/q2-ipodgames.log.

## Hardware smoke test

1. Open catalog online and offline; test wheel, touch, Return and theme.
2. Download Vortex; verify the exact folder, reboot if Games has not refreshed.
3. Test network loss, standby/USB interruption, no-space failure and retry.
4. Verify a second download cannot overwrite an existing game folder.
5. Copy a legitimately acquired IPG and launch the installed port.
6. Verify Zuma dependency handling and beta labels.

No physical hardware results are claimed.

## Game artwork

The native catalog uses Q2 Pod's art capability. Each source repository should provide `icon.png` at its root (fallback: `card/icon.png` on the default branch). PNGs up to 512 × 512 and 512 KiB are accepted, converted to 64 × 64 JPEGs, and cached on the card for offline use. Icons load in the background; missing artwork leaves a text row. Cached artwork is refreshed after 24 hours on app startup. Select a game to open its download page, then confirm installation.
