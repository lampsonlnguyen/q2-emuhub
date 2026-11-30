# Emu Hub

A Q2 Pod card game that gathers the emulator card games in one carousel: Pocket Boy, N64, PICO-8, Atari 2600 and PlayStation 1 (Carbon-66/Q2-PSXEmu). An installed emulator starts from the hub and comes back to it when it ends. A missing one installs from its newest GitHub release.

## Controls

| | |
|---|---|
| Wheel, Previous/Next, swipe | Move through the emulators |
| Centre, or tap the card | Play; on one not installed, asks first (wheel or Previous/Next choose Install or Cancel), then installs |
| Play/Pause | Check the selected emulator for a newer release |
| Return | Leave the hub; cancel a question or a download |

Inside an emulator, its own controls apply. An emulator without `gameview=1` ends on Return held, as from the Games page. Return and Centre held together end the hub and the emulator with it.

## Look

The hub wears the Q2 Pod theme. Q2 Pod hands every card game its pop-up look in `Q2_POPUP` (`<style> <box> <frame> <title> <text> <pick> <pick_text>`, and for Classic the title strip's and the chosen row's gradients; see q2-pod `docs/librespot.md`), already resolved for Light Mode. The hub uses it for the whole screen:

- the background is the theme's box and the title bar's line its frame; under Classic the bar is the theme's title-strip gradient;
- names are in the title colour, states and hints in the text colour, the selected dot and a download's progress in the accent (`pick`);
- the install question and messages are Q2 Pod's own pop-up, drawn as the firmware and Buddy draw it: Classic's rounded panel with its strip and band, Modern's rounded box with the chosen row on the accent bar, Minimal's dark box with a dot and its rows in tracked capitals;
- text is Liberation Sans Bold, the face of Q2 Pod's game menus (`tools/font.py` makes `assets/font/`; the font is under the SIL Open Font License 1.1).

Without `Q2_POPUP` (firmware before it) the hub takes Modern's dark look. Emulators started from the hub get the same `Q2_POPUP`, so their own menus match.

## How it runs

The firmware sees one game, the hub (`game=1`, `gameview=1`, `audio=2`). It draws on `/dev/fb0` in the 375 × 320 view, turned into the portrait panel, and takes its input from the firmware's datagrams on `/tmp/q2-emuhub.input.sock` (it never reads `/dev/input`). If that socket fails, the hub exits with an error rather than waiting.

While an emulator runs, the hub stands in for the firmware towards it:

- every datagram goes on to `/tmp/q2-<id>.input.sock`;
- an `audio=1` emulator gets the output device as its arguments: the hub asks for the sound in `/tmp/q2-emuhub.audio` and gives it back at the end (firmware with `audio2`);
- the emulator's `.dim`, `.volume`, `.audio` (`audio=2`), `.view` and `.quit` (`gameview=1`) files are mirrored to the hub's, so dimming, the volume, the sound handover and Now Playing work;
- Return held 700 ms TERMs an emulator without `gameview=1`, and KILLs it 3 s later;
- a TERM to the hub ends the emulator first.

An emulator runs with the hub's user. One whose `q2app` says `root=1` (Pocket Boy) runs without root here. Controllers need the Devices app installed and running separately; the hub does not start `needs=` apps.

## Configuration

`/mnt/mmc/q2-emuhub/sources.json` holds each entry's id, name, source (`owner/repo`), icon and order. It is written from the defaults on the first run. A source the card's copy leaves blank is taken from the defaults when they have one. PNG artwork in `q2-emuhub/artwork/` replaces the built-in sprites.

PSX Emu uses its native .psxemu folder and psxemu-card.zip release asset. Install and start Devices separately for Bluetooth controllers. Games, BIOS and saves may live inside .psxemu; uninstall removes them.

Other installs need a release ZIP named `q2-<id>.zip` or `<id>.zip` with a GitHub SHA-256 digest, holding `.<id>/q2app` (`game=1`) and a MIPS `.<id>/q2-<id>`. An existing folder is never overwritten. Each install records its source, tag and digest, so the update check can tell an up-to-date install from one with a newer release. Updates are reported but not applied, so ROMs and saves are never touched.

## Build

`sh build.sh` builds the static `mipsle` binary and `dist/q2-emuhub.zip`. `go test -race ./...` runs the checks. They include a hub run on the real socket with a fake panel and a fake emulator, covering input passing, sound handover, Return's hold and the end of the hub.

## Uninstall
Hold Play/Pause for at least 700 ms on an installed emulator and confirm Uninstall. Like the native App Store, this permanently removes the entire hidden app folder, including any saves or settings stored inside it. External data folders are untouched. Cancel is selected by default. Native shelf file-list metadata and firmware refresh are not managed by the hub; reopen Games to refresh.
