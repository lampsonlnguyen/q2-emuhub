# Emu Hub

A Q2 Pod card game that gathers the emulator card games in one carousel: Pocket Boy, N64, PICO-8, Atari 2600 and PlayStation 1 (Carbon-66/Q2-PSXEmu). An installed emulator starts from the hub and comes back to it when it ends. A missing one installs from its newest GitHub release. Emu Hub is the only launcher entry for the emulators it manages.

## Controls

| | |
|---|---|
| Wheel, Previous/Next, swipe | Move through the emulators |
| Centre, or tap the card | Play; on one not installed, asks first (wheel or Previous/Next choose Install or Cancel), then installs |
| ••• (top right) | Tap the button or press Play/Pause for the chosen emulator's menu: Update (when a newer release is out), Uninstall, or Install |
| Return | Leave the hub; cancel a question or a download |

The carousel and pop-up menus use Q2 Pod's saved Wheel Sensitivity from System settings → Controls. Reopen Emu Hub after changing it.

Inside an emulator, its own controls apply. An emulator without `gameview=1` ends on Return held, as from the Games page. Return and Centre held together end the hub and the emulator with it.

## Look

The hub is a shelf, after [Slot](https://slot-cfw.fyi)'s cartridge shelf on the RG SP, with consoles instead of cartridges:

- the consoles stand on a plank against a lit wall; the chosen one is full size and lifted forward with its shadow under it, its neighbours smaller at the screen's edges;
- the shelf glides on a critically damped spring, so a fast wheel spin or a run of Previous/Next carries it smoothly, and a finger drags it directly and lets it settle on the nearest console;
- Q2 Pod's status bar runs along the top, as on its own pages: under Modern and Minimal 30 black rows (light in Light Mode) with the clock in the middle and Wi-Fi and the battery at the right; under Classic 26 rows of the theme's gloss with the title in the middle, the clock at the left and the icons at the right. The battery comes from `/sys/class/power_supply/battery`, Wi-Fi from `/proc/net/wireless`; where they can't be read their icons aren't drawn. Q2 Pod doesn't tell apps its 24-hour setting, so the clock is its 12-hour one;
- the name, its state and the page dots sit under the plank;
- selecting an installed emulator starts it directly. The hub releases its artwork and backdrop caches before starting the emulator and reloads them when you return.

It wears the Q2 Pod theme from `Q2_POPUP` (`<style> <box> <frame> <title> <text> <pick> <pick_text>`, and Classic's gradients; see q2-pod `docs/librespot.md`): the wall and plank are made from the theme's box, title and frame, the LED and progress bar are its accent, Classic's bezel is its title-strip gradient, and the install question and messages are Q2 Pod's own pop-up in each style. Text is Liberation Sans Bold, the face of Q2 Pod's game menus (`tools/font.py`; SIL Open Font License 1.1). Without `Q2_POPUP` the hub takes Modern's dark look, and emulators started from the hub get the same variable.

Console art is drawn on a dark backdrop or cut out; a flat near-black backdrop reaching the picture's edges is lifted away when the art loads, so every console stands on the plank. Each is box-filtered once to a few sizes and drawn with integers only, as the hub is built soft-float.

## How it runs

On startup, Emu Hub hides existing installs of the emulators in its list by renaming their firmware manifest to `q2app.emuhub`. New installs and updates use that private manifest too. Each emulator keeps its original card folder, including any ROMs, BIOS files, settings and saves stored there. Reopen the firmware library to refresh its app and game lists.

The firmware sees one game, the hub (`game=1`, `gameview=1`, `audio=2`). It draws on `/dev/fb0` in the 375 × 320 view, turned into the portrait panel, and takes its input from the firmware's datagrams on `/tmp/q2-emuhub.input.sock` (it never reads `/dev/input`). If that socket fails, the hub exits with an error rather than waiting.

While an emulator runs, the hub stands in for the firmware towards it:

- every datagram goes on to `/tmp/q2-<id>.input.sock`;
- an `audio=1` emulator gets the output device as its arguments: the hub asks for the sound in `/tmp/q2-emuhub.audio` and gives it back at the end (firmware with `audio2`);
- the emulator's `.dim`, `.volume`, `.audio` (`audio=2`), `.view` and `.quit` (`gameview=1`) files are mirrored to the hub's, so dimming, the volume, the sound handover and Now Playing work;
- Return held 700 ms TERMs an emulator without `gameview=1`, and KILLs it 3 s later;
- a TERM to the hub ends the emulator first.

An emulator runs with the hub's user. One whose `q2app` says `root=1` (Pocket Boy) runs without root here. Controllers need the Devices app installed and running separately; the hub does not start `needs=` apps.

## Configuration

`/mnt/mmc/q2-emuhub/sources.json` holds each entry's id, name, source (`owner/repo`), icon and order. It is written from the defaults on the first run. A source the card's copy leaves blank is taken from the defaults when they have one.

### Artwork

The console art ships as plain files in the app's folder, `/mnt/mmc/.emuhub/artwork/` (PNGs and animated GIFs, from `assets/sprites/` in this repository), not inside the binary, so it can be looked at and changed. For an entry whose icon is `n64.png` or `n64.gif`, the hub looks for:

1. `/mnt/mmc/q2-emuhub/artwork/n64.gif`, then `n64.png`: your own art. It wins, and it is kept when the hub updates.
2. `/mnt/mmc/.emuhub/artwork/n64.gif`, then `n64.png`: the art the hub shipped with. You can replace these files too, but an update of Emu Hub from the App Store puts its own versions of these file names back (files you add there are left alone).

With neither, the console shows no picture.

- An animated GIF plays on the chosen console while the shelf rests on it, at its own frame delays (40 ms at least; a frame with none shows 100 ms), looping; its neighbours, and the console while the shelf moves or a pop-up is open, show its first frame.
- Its frames are made at the chosen console's size, one each idle tick, and it starts playing once all are made. Only the chosen console keeps its frames: moving on lets them go, and coming back makes them again, so at most one animation is in memory.
- Art is never enlarged: a picture smaller than the chosen console's box (214 × 146) is shown at its own size.
- `sources.json`'s icons name which picture each console starts from; a GIF beside a PNG of the same name is preferred.
- Limits: 512 × 512 px, a 4 MB file, and at most 96 frames and 6 MB of frames at that size; past them it stays on its first frame. A one-frame GIF is a still. A PNG may be up to 512 KB.
- GIF has 256 colours and no partial transparency, so its edges are harder than a PNG's: draw it on transparency, or on flat black, which the hub lifts away as it does for PNGs.
- A GIF costs a redraw each frame while it plays, so a little battery; a PNG costs nothing at rest.

Installs take the newest release with a ZIP that GitHub gives a SHA-256 digest for, named `q2-<id>.zip` or `<id>.zip`, with a version (`q2-boy_v0.4.4.zip`, `q2-atari2600-v0.3.0-beta.zip`) or as a card package (`<id>-card.zip`, PSX Emu's `psxemu-card.zip`), the plain names first. From the ZIP only the app's own `.<id>/` folder is installed; anything beside it (a README, `Source/`) is left out. The folder needs a `q2app` with `game=1` (`takeover=1` is refused; `root=1` is allowed, as the App Store allows it, though started from the hub the game runs as the hub's user) and a `q2-<id>` that is a little-endian MIPS program or a `#!` script starting one; files the ZIP marks executable stay executable. An existing folder is never overwritten. A failed install says why on the screen (no release to install, package not as expected, not a Q2 card game, not built for the Q2, download damaged, can't reach GitHub). Each install records its source, tag and digest, so the update check can tell an up-to-date install from one with a newer release.  PSX Emu's games, BIOS and saves may live inside `.psxemu`; uninstall removes them. Install and start Devices separately for Bluetooth controllers.

## Build

`sh build.sh` builds the static `mipsle` binary and `dist/q2-emuhub.zip`. `go test -race ./...` runs the checks. They include a hub run on the real socket with a fake panel and a fake emulator, covering input passing, sound handover, Return's hold and the end of the hub.

## Update and uninstall

Like Q2 Pod's App Store, from the menu: tap the ••• button at the top right, under the status bar, for the chosen emulator's menu. The wheel or Previous/Next move through it, Centre or a tap picks, Return or a tap outside closes it. Play/Pause opens the same menu.

- **Updates are checked by themselves.** As the hub opens it asks GitHub for the newest release of each emulator with a recorded installation, one after another, in the background. An emulator whose newest release differs from the one the hub installed gets a dot on the menu button and "Update available: <version>" under its name, and its menu leads with "Update to <version>". Emu Hub also recognizes Q2 Pod App Store installs by their release tag. For an install with no version record, **Get latest** downloads the current release on request.
- **Updating** downloads the release, checks its SHA-256 and replaces each of the package's files in the emulator's folder, its program last, so a half-done update never starts a new program among old files. Files the package doesn't have, such as ROMs, saves and settings, stay. Nothing is written through a link or over a folder.
- **Uninstall** asks first ("Delete app and data", Cancel chosen). Like the App Store's remove, it deletes the emulator's whole hidden folder, saves and settings inside it included; data kept elsewhere is untouched. Reopen Games to refresh the firmware's list.
