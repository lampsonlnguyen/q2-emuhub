# Emu-Hub

An emulator launcher for the Shanling Q2 running [Q2 Pod](https://github.com/DiamondBond/q2-pod). Your consoles
sit in a row of spinning 3D models drawn as ASCII art; pick one and press Centre to play. Emu-Hub gets each
emulator for you from its GitHub releases, keeps it up to date, starts it, and takes you back to the row when
you're done. Everything lives in one folder, `.emuhub`: the emulators, the shared ROM library and every
emulator's saves and settings. Nothing is written to the card's root.

<!-- q2-readme-screenshots -->
## Screenshots

Actual host-rendered Q2 interface from the December 9 test build.

<p align="center">
  <img src="docs/screenshots/consoles.png" width="240" alt="Console browser">
  <img src="docs/screenshots/downloads.png" width="240" alt="Emulator downloads">
  <img src="docs/screenshots/settings.png" width="240" alt="Emu-Hub settings">
</p>

<!-- /q2-readme-screenshots -->

## Consoles

| Console | Emulator | Put your games in |
| --- | --- | --- |
| PlayStation | [PSX Emu](https://github.com/Carbon-66/Q2-PSXEmu) | `.emuhub/emus/psxemu/games` (or `/PS1`); a BIOS in `.emuhub/emus/psxemu/bios` (optional) |
| Nintendo 64 | [N64](https://github.com/lampsonlnguyen/q2-n64) | `.emuhub/ROMs/n64` |
| Game Boy, NES | [Pocket Boy](https://github.com/lampsonlnguyen/q2-boy) | `.emuhub/ROMs/<system>`: `gb`, `gbc`, `gba`, `nes`, `snes` (it also plays Game Boy Color, Game Boy Advance and Super NES) |
| PICO-8 | [PICO-8](https://github.com/lampsonlnguyen/q2-pico8) | `.emuhub/ROMs/pico8`, or its own **Get Games** |
| Atari 2600 | [Atari 2600](https://github.com/lampsonlnguyen/q2-atari2600) | `.emuhub/ROMs/atari2600` |
| Playdate (Experimental) | [Playdate](https://github.com/lampsonlnguyen/q2-playdate) | `.emuhub/ROMs/playdate/<game>.pdx/` or **Get Games**; saves in `.emuhub/q2-playdate/saves/` |
| Arduboy (Experimental) | [Arduboy](https://github.com/lampsonlnguyen/q2-arduboy) | `.emuhub/ROMs/arduboy` (.hex or .arduboy); saves/settings in `.emuhub/q2-arduboy` |
| Pokémon mini | [PokeMini](https://github.com/lampsonlnguyen/q2-pokemini) | ROMs in `.emuhub/ROMs/pokemini`; saves, settings and an optional `bios.min` in `.emuhub/q2-pokemini` |
| Neo Geo Pocket (Experimental) | [Neo Geo Pocket](https://github.com/lampsonlnguyen/q2-neogeopocket) (RACE) | `.emuhub/ROMs/ngp` (.ngp, .ngc, .ngpc, .npc; covers beside them); saves, states and settings in `.emuhub/q2-neogeopocket`; no BIOS needed |
| iPod Games (Experimental) | [iPod Games](https://github.com/lampsonlnguyen/q2-ipg-emu) | `.emuhub/ROMs/ipod` (decrypted click-wheel games: .ipg files or unpacked game folders; an image of the same name beside a game is its cover); saves, settings and log in `.emuhub/q2-ipg-emu` |
| J2ME (Java phones) | none yet | coming soon |

No commercial games or BIOS files come with Emu-Hub: bring your own.

These are the shared-library emulator releases (N64 0.4.8, Pocket Boy 0.5.0, PICO-8 1.0.9, Atari 2600 0.4.1
or later). PS1 is unchanged.

## What you need
- Q2 Pod 1.9.0 or later (for the sound handover between Emu-Hub and the emulators)
- Wi-Fi, to download and update emulators (installed ones start without it)
- Q2 Pod's **Devices** app, if you want to use a Bluetooth controller (some emulators ask for it)

## Install
Copy the `.emuhub` folder from `emuhub-card.zip` to the root of the Q2's card (turn on hidden files if your
computer hides it). Open **Library → Games → Emu-Hub**.

**Updating:** copy the new `.emuhub` over the old one and merge the folders. Don't replace the folder:
`.emuhub/emus` holds your emulators and the games inside them.

**Already have an emulator on the card?** One installed at the card's root (`.psxemu`, `.n64`, `.pico8`,
`.atari2600`, from Q2 Pod's App Store or copied by hand) is moved into `.emuhub/emus` when Emu-Hub starts,
with your games, BIOS and saves, so it isn't downloaded again. So are the shared layout's folders at the root
from Emu-Hub 2.1 or the emulators on their own (`ROMs/<system>`, `q2-boy`, `q2-pico8`, `q2-n64`, `atari2600`):
merged into `.emuhub`, nothing overwritten (a file in both places stays at the root, for you to compare).
Older ASCII Turn installations are imported too. Back up the card first.

**Note:** `.emuhub` is also the folder of [lampsonlnguyen's Emu Hub](https://github.com/lampsonlnguyen/q2-emuhub)
on Q2 Pod's App Store. Only one of the two can be on the card, and the App Store sees this one as that one.

## Card layout

```text
.emuhub/
  ROMs/            the shared library: gb/ gbc/ gba/ nes/ snes/ n64/ pico8/ atari2600/ playdate/ pokemini/ arduboy/ ngp/ ipod/
  q2-boy/          Pocket Boy's saves and settings
  q2-pico8/        PICO-8's covers, cdata and settings
  q2-n64/          N64's saves, states, covers and settings
  atari2600/       the Atari 2600's covers and thumbnail cache
  q2-playdate/     Playdate's saves and settings
  q2-neogeopocket/ the Neo Geo Pocket's saves, states, settings and log
  q2-ipg-emu/      iPod Games' saves, covers, unpacked games, settings and log
  emus/<id>/       the emulators themselves
```

PS1 keeps its existing locations (`.emuhub/emus/psxemu/games`, or `/PS1`). Uninstalling an emulator never
removes the shared library or its saves.

The emulators were written for this layout at the card's root, and N64, Pocket Boy and the Atari 2600 have
those root paths built in. Emu-Hub keeps them inside `.emuhub` (see
[Adding an emulator](#adding-an-emulator), `card: hub`); PICO-8 is pointed there by its own settings.

## Getting started
1. Turn the wheel to a console and press **Centre**.
2. Its emulator isn't installed yet, so **Downloads** opens at it. Press **Centre** on **GET**.
3. Copy your games to the folder in the table above (or use Pocket Boy, PICO-8 or Playdate's Get Games).
4. Back in the row, press **Centre** on the console to play. Leave the emulator from its own menu, or hold
   **Return** (see [Playing](#playing)), and you're back in the row.

## Controls

**The row of consoles**
| | |
| --- | --- |
| Wheel, or swipe sideways | next / previous console (the row loops) |
| Centre, or tap the console | play it (opens Downloads if its emulator isn't installed) |
| **. . .** (top left) | Downloads |
| Magnifying glass (top right) | inspect the console |
| Play/Pause | pause the spin |
| Return | quit Emu-Hub |

**Downloads** asks GitHub for each emulator's latest release when it opens (at most every 5 minutes).
| | |
| --- | --- |
| Wheel | choose an emulator |
| Centre, or tap its row | **GET** or **UPDATE** downloads it; on an installed one, a menu: **Play / Update / Uninstall / Cancel** |
| Gear (top left) | Settings |
| Cross, or Return | back to the row (a download carries on) |

Uninstall asks first and keeps your own files (games, BIOS, saves, settings), so GET puts the emulator back
ready to play.

**Settings**
- **Hide uninstalled emulators**: the row shows only the consoles you can play (all of them while none is installed).
- **Background**: Sand (the default) or Slate.

**Inspecting** a console fills the screen with it.
| | |
| --- | --- |
| Drag | turn it and tilt it (the spin waits 3 seconds after you let go) |
| Wheel | zoom |
| Centre | pause the spin |
| **?** (top left) | the console's history; the wheel or a drag scrolls it, **?** or Return closes it |
| Cross, or Return | back to the row |

## Playing
Emu-Hub starts the emulator full screen and passes every button, wheel turn and touch straight to it.

- **Sound:** your music keeps playing while you browse the row. When a game starts, the emulator takes the
  sound from Q2 Pod as it would if you'd started it from the Games list. Pocket Boy and PICO-8 can hand the
  sound back to your music and open Now Playing from their own menus, as they do on their own.
- **Leaving:** use the emulator's own menu. PSX Emu, N64 and the Atari 2600 also end when you hold
  **Return**. Holding **Return** and **Centre** together force-closes everything, Emu-Hub included.
- **Idle:** as with any Q2 Pod game, Emu-Hub closes after 2 minutes without input while it isn't playing sound.

## Troubleshooting
- **"Coming soon"**: that console (J2ME for now) has no emulator in Emu-Hub's catalogue yet; it's in the row
  as a preview, and Centre opens nothing. "Hide uninstalled emulators" hides it.
- **A download fails**: check the Q2's Wi-Fi. The error shows at the bottom of Downloads.
- **Something else**: `.emuhub/emuhub.log` records downloads, installs, each emulator's start and end, and
  every 5 seconds the frame rate. It's rewritten each time Emu-Hub starts.

## The folder
```text
.emuhub/
  q2-emuhub, q2app     the program
  catalog.txt          which emulator each console starts
  assets/              the console models (.q2m), their histories (.txt), the look, certificates
  emus/<id>/           each installed emulator
  ROMs/<system>/       your games (the shared library)
  q2-boy/, q2-pico8/,  each emulator's saves, covers and settings
  q2-n64/, atari2600/
  emuhub.sav           installed versions and plays
  settings.cfg         your settings
  emuhub.log           what happened last time
```

---

## For developers

### Maintainer / agent handoff — 2026-12-04

Read this before changing EmuHub 2.0 or its emulator integrations. This is a handoff from the preceding integration assessment, not a claim that the remaining fixes have shipped. Official releases were published after the beta builds used for that assessment; record exact commits/tags and retest current builds before declaring a regression fixed.

**Preserve the existing architecture:** keep Carbon-66's EmuHub 2.0 implementation and the shared ROM/data layout intact, **inside `.emuhub`** (`.emuhub/ROMs/<system>`, `.emuhub/q2-boy` and so on): the owner's decision of 2026-12-05 is that nothing is written to the card's root, so don't move these folders back there. PS1 is unchanged (report any upstream version discrepancy, do not modify Carbon-66's PS1 repository as part of this work). Playdate is enabled for GET, UPDATE, Play and Uninstall at the owner's request (2026-12-07), with an Experimental label because bugs and game compatibility issues remain possible. Its published v0.1.0 legacy paths are relocated by EmuHub; physical Q2 gameplay and live Get Games still require validation. Keep copy-first, non-overwriting migration and retain originals until verified. Avoid automatic repeated legacy imports that resurrect deleted ROMs or saves.

#### Baseline reported by the integration assessment

- Shared ROM architecture working; migration integrity: 68/68 passed.
- Atari uninstall/reinstall passed.
- No P0/P1 findings; three P2 functional findings and 18 P3 findings reported.
- These results apply to the tested beta builds, not automatically to the current official releases.
- No corrective code changes were made as part of that assessment. Check current branches for subsequent fixes before duplicating work.

#### Open work, in priority order

| ID | Owner/repository | Action and acceptance criteria |
| --- | --- | --- |
| P2-1, P3-16 | [q2-boy](https://github.com/lampsonlnguyen/q2-boy) | Investigate Gambatte DMG boot freeze; use another known-good DMG ROM and valid fixtures; verify actual gameplay beyond the logo. Root cause not established. |
| P2-2 | EmuHub | Persist selected console by stable identifier, not carousel index; test hide-uninstalled, install/uninstall and reordered catalog across restarts. |
| P2-3 | EmuHub | Investigate wheel-event leakage; isolate child-process input and test launch/exit transitions and rapid wheel turns. |
| P3-17 | q2-boy | Verify discovery of uniquely named .smc ROMs. |
| P3-4, P3-9 | q2-boy | Route misplaced legacy ROMs by extension; prevent deleted saves resurfacing via legacy fallback. |
| P3-5, P3-6 | [q2-atari2600](https://github.com/lampsonlnguyen/q2-atari2600), [q2-n64](https://github.com/lampsonlnguyen/q2-n64) | Recursive Atari migration; document one-time migration and explicit safe reimport for Atari/N64. |
| P3-10, P3-11 | q2-boy, [q2-pico8](https://github.com/lampsonlnguyen/q2-pico8) | Prevent concurrent downloads overwriting files; track completion per isolated PICO-8 library. |
| P3-1, P3-2 | EmuHub | Prefer correct install ZIP when multiple assets exist; add Pocket Boy uninstall confirmation subtitle. |
| P3-3, P3-8 | q2-boy | Generate version banners from VERSION; document Get Games system limitations. |
| P3-7 | q2-pico8 | Improve UTF-8 filenames and sorting. |
| P3-14, P3-18 | Atari, N64 | Standardize Atari graceful exit codes; investigate scan limits, duplicates and filename truncation. |

Build work: pin N64 toolchain assertion settings; investigate Atari binary reproducibility; reproduce FAKE-08 build once access is available. Add gameplay and migration regression tests. The preceding summary did not enumerate P3-12, P3-13 or P3-15 individually; consult the full assessment if available rather than guessing their scope.

#### Validation checklist (not yet verified unless noted above)

- [ ] Live GitHub fresh installation and emulator updates, including correct ZIP selection.
- [ ] Live itch.io downloads (previously blocked).
- [ ] Audible audio and Q2 Pod music handover/resume.
- [ ] Bluetooth controllers and clickwheel isolation.
- [ ] Interrupted migration, insufficient disk space, retry safety, duplicate names and no overwrite; verify saves/ROMs survive uninstall/reinstall.
- [ ] Known-good DMG and GBA gameplay, and SNES .smc discovery.
- [ ] Current release versions, clean/repeated builds and CI regression tests.
- [ ] Physical Shanling Q2 hardware validation; distinguish host simulation from device results.

Use development branches and CI artifacts for corrective work; hold further official releases until validation is reviewed. Run the existing launcher tests below with the required font. For each item, record repository, commit/tag, test method, expected versus actual result, and PASS/FAIL/BLOCKED (with reason). Do not treat a build, boot logo, or simulated audio handshake as proof of real gameplay or audible audio. Update this handoff as fixes land and link commits/PRs and test evidence; keep outstanding items visible.

### Adding an emulator
Add a block to `catalog.txt` (a blank line between blocks):

```text
repo: lampsonlnguyen/q2-atari2600
console: atari2600
name: Atari 2600
needs: ROMs in .emuhub/ROMs/atari2600
keep: ROMs Covers .cover-cache
card: hub
move: {card}/atari2600>{hub}/atari2600 {hub}/atari2600/ROMs>{hub}/ROMs/atari2600
```

- `repo`: GitHub repository. The latest release's card zip is what GET and UPDATE install. The folder holding
  `q2app` inside the zip is the emulator's folder, wherever it sits. It's installed to `emus/<id>`, where `<id>`
  is the repository's name less `q2-`, in lower case, as Q2 Pod's App Store names it.
- `console`: the models it plays (a model's file name less `NN-` and `.q2m`), several separated by spaces.
- `name`, `needs`: what Downloads shows.
- `experimental: yes`: show an Experimental warning on the console, Downloads row and Play menu; all normal actions remain enabled.
- `keep`: files and folders Uninstall leaves (the player's own).
- `env`: variables set when it starts, `NAME=value` separated by spaces; `{dir}` is its folder, `{hub}`
  `.emuhub`, `{card}` the card's root. PICO-8's settings point its data and carts into `.emuhub` this way.
- `card: hub`: for an emulator with card paths built in (`/mnt/mmc/q2-n64`, `/mnt/mmc/ROMs/n64`). After each
  install, every such path in its program becomes `/tmp/eh/...` (the same length), and `/tmp/eh` is a link
  Emu-Hub keeps pointing at `.emuhub`, so its files land there. Two kinds of path are left alone: `/mnt/mmc/`
  itself, which programs test their own location against, and paths into hidden folders
  (`/mnt/mmc/.emuhub/...`, `/mnt/mmc/.atari2600/...`), which are installs Emu-Hub handles itself. Checked
  against the released programs: N64 0.4.8, Pocket Boy 0.5.0 and Atari 2600 0.4.1 keep every such path as a
  plain string, so each one is rewritten. The emulator then never imports from a path at the card's root
  (the Atari checks that a source begins `/mnt/mmc/`), so `move:` brings those folders in instead.
- `move: SRC>DST`: folders merged when Emu-Hub starts and before each launch, several separated by spaces.
  What DST lacks moves in, nothing is overwritten, and a file in both stays at SRC. The shared library's
  system folders at the card's root (`ROMs/<system>`) always move into `.emuhub/ROMs`.
- `root: no`: never install at the card's root, even when its program names its root folder (PICO-8's does,
  only for a startup log). Otherwise that's taken as a sign the emulator only works from there.
- `data`: a folder of its own at the card's root, moved into its folder when Emu-Hub starts (older form of
  `move:`).
- `folders`: made in its folder once it's installed, for the player's files.
- `folder`: a card folder not named after the repository. `root: yes`: install at the card's root instead.
- A `source:` line (a raw URL of `catalog.txt`) makes Emu-Hub read the catalogue from there at each check, so
  new emulators need no new build.

An emulator is started as Q2 Pod starts a card game: `q2-<id>` from its folder, the input datagrams forwarded
from Emu-Hub's socket to `/tmp/q2-<id>.input.sock`. The emulator's own `q2app` decides the rest:
- `audio=1`: Emu-Hub takes the sound from Q2 Pod first, through `/tmp/q2-emuhub.audio`, and passes the
  output and volume as its arguments.
- `audio=2`: the emulator asks for the sound itself.
- The emulator's `.audio`, `.view`, `.dim`, `.volume` and `.quit` files are mirrored to Emu-Hub's own, and Q2
  Pod's answers mirrored back, because Q2 Pod only reads those of the game it started.
- Without `gameview=1`, a held Return ends the emulator, as Q2 Pod would.

### Adding a console
    python3 tools/glb2q2m.py console.glb .emuhub/assets/08-name.q2m --label "Name" --font "Ronaldo Regular.ttf"

Consoles show in file-name order. Put the history beside the model as `08-name.txt`: a heading line such as
`Game Boy (Nintendo, 1989)`, then paragraphs. The name under the console is drawn into the model; to change it
later without converting again: `python3 tools/relabel.py .emuhub/assets/08-name.q2m "New name" --font ...`.
Ronaldo isn't included (it came with no licence): point `--font` at your own copy.

Options (needs numpy and Pillow):
- `--tris 4000` (default): the mesh is simplified to about this many triangles. The cell grid can't show more;
  fewer than about 2,000 makes small parts run together.
- `--tex 128`: textures are cut to this size and stored as 256-colour palettes.
- `--only a,b`: keep only these parts (glTF node names) and what is under them, for files that bring
  controllers, cables or cartridges along.
- `--rotate-x 90`, `--rotate-z 90`: for models that load on their side.
- `--brighten`, `--saturate`: for dark consoles whose details get lost.
- `--label-px 28`: the name's size, the same for every console so they line up.

| Model | Options used |
| --- | --- |
| Nintendo 64 | `--only N64 --brighten 2.5 --saturate 1.8` |
| Atari 2600 | `--only Object_18,Object_19,Object_21 --brighten 2.2` (the console out of a 64,000-triangle scene) |
| Pokémon mini | none: there was no model, so `tools/pokemonmini-glb.py` builds one (outline traced from a turntable reference, painted faces), then `glb2q2m.py` converts it |
| J2ME | none: `tools/j2me-glb.py` builds a candybar Java phone from a turntable reference (navy and silver, colour screen, keypad, camera back), then `--brighten 1.8 --saturate 1.4` |
| iPod Games | none: `tools/ipod-glb.py` builds an original click-wheel player (not a copy of an Apple product, no logos), then `--brighten 1.3`; label in Poppins Medium 35 px |

Vertex colours and the older `KHR_materials_pbrSpecularGlossiness` materials are read. Draco- or
meshopt-compressed GLBs must be re-exported uncompressed (`npx gltf-transform copy in.glb out.glb`).

Each console is scaled so its outline over a whole turn fits 90% of the screen's width and 58% of its height,
centred 42% down (`FIT_W`, `FIT_H`, `FIT_CY` in `src/app.c`). Its soft shadow is sized from the same outline.

### Changing the look
The look (characters, cell size, shading, colour, camera, light, spin) comes from Q2 ASCII Lab: **Export look
for the Q2**, then `python3 tools/look2q2l.py q2-ascii-look.json .emuhub/assets/look.q2l`. The Background
setting replaces the look's background colour. `src/live.c` follows the Lab's renderer step by step (camera,
fit, three.js lighting, sRGB render target, cell sampling); against a Lab bake, 95–97% of characters match.

### Build
    AT_FONT="Ronaldo Regular.ttf" ./build.sh

This makes `dist/.emuhub/`. It needs clang, ld.lld and python3 with Pillow and certifi, but no MIPS
sysroot:
- `sysroot/include` declares what Emu-Hub uses.
- `sysroot/stubs/gen.py` makes stub libraries with glibc 2.28's sonames, so on the Q2 the firmware's own libc,
  libpthread and libdl run (MIPS32r2 little-endian, o32, FR=1, NaN2008).
- libcurl is opened at run time. OpenSSL's functions for leaving certificate dates unchecked (a Q2 whose clock
  isn't set) are looked up through libcurl's own handle, so they come from the OpenSSL libcurl loaded. Q2 Pod 2.0
  rebuilt its libraries: opening `libssl.so.1.1` by name could find a different version from libcurl's, which
  crashed iPod Classic: Collection and Wordle on their first request. The log records libcurl's version line,
  and a crash writes `crash: signal N` (with `while fetching <address>` during a download) before Emu-Hub quits
  and hands the screen back (`test/crash.sh`).
- `AT_FONT` is baked into the Downloads and Settings type.

| Source | What it does |
| --- | --- |
| `src/app.c` | the row, inspecting, histories, shadows |
| `src/downloads.c` | Downloads and Settings |
| `src/net.c` | the catalogue, GitHub, installs and uninstalls |
| `src/q2.c` | the screen, input, the second core, starting emulators and the Q2 Pod bridge |
| `src/live.c` | the ASCII renderer |
| `src/gfx.c` | drawing and type |

The renderer draws on both cores and copies only what changed to the screen. A frame where nothing would
change isn't drawn at all.

### Tests
- `AT_FONT=... test/run.sh` runs the whole launcher on a fake framebuffer (`test/fbshim.c`), against a GitHub
  made of files, with a fake Q2 Pod answering the sound requests and `test/fakegame.c` standing in for each
  emulator. It covers moving root installs in, GET, Play, the sound handover for `audio=1` and `audio=2`
  emulators, Return held, Uninstall keeping the player's files, settings, inspect, histories, and every frame on
  screen checked against a whole frame. Frames land in `test/out` as PNGs.
- `gcc -O2 -o test/host_live test/host_live.c src/live.c -lm`, then
  `test/host_live look.q2l model.q2m yaw out.ppm`, renders one frame of one model.

Arduboy's carousel model is generated from original procedural geometry by `tools/arduboy-model.py` during build. GET/UPDATE use the q2-arduboy repository's card ZIP; an experimental label remains until real-device testing. No BIOS is required. All user data remains inside `.emuhub`.

### Arduboy launch recovery
Use Arduboy alpha2 or newer with EmuHub v2.5-beta.2 or newer. Arduboy acknowledges the first framebuffer frame; EmuHub aborts a child that does not acknowledge startup within eight seconds and restores audio and navigation. If an old alpha1 is installed, update it from Downloads before trying Play. Startup diagnostics: `.emuhub/emuhub.log` and `.emuhub/q2-arduboy/q2-arduboy.log`.

### Release selection correction (v2.5-beta.3)
GitHub can return an older stable release before a newer prerelease. Select by UTC `published_at`, not list order, and show the installed version on Experimental action sheets. The regression fixture lists Arduboy alpha1 before alpha2 and asserts alpha2 is installed. This corrects delivery of the launch fixes; it does not establish physical Q2 startup success.

## Languages

The menus show the language Q2 Pod is set to, in 33 languages. The translations are part of the app; see
[lang/README.md](lang/README.md) to correct one.
