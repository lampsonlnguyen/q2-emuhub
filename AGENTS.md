# EmuHub agent handoff

Before changing code, read [README.md — Maintainer / agent handoff](README.md#maintainer--agent-handoff--2026-12-04). That section is the canonical integration backlog and validation checklist.

## December 4, 2026: landed changes on main

- `e3e2d8371610`: merged PR #3, shared ROM library integration and Pocket Boy fork selection.
- `51608e5df4b4`: protect legacy saves and ROMs during update/uninstall.
- `aa39072ca58d`: update host integration scenarios for shared SD layout and Playdate catalogue.
- `dae39650e851`, `25107e013c57`: show Playdate as Coming Soon and disable downloads pending hardware validation.
- `8f3ce7243442`: v2.1 release commit.
- `30a8982e1910`: detailed integration assessment and handoff in README.

These are verified commit-history entries, not evidence that every scenario passes on the released build. The earlier assessment reported 68/68 migration checks and successful Atari uninstall/reinstall on beta builds. Retest v2.1; do not assume the reported P2/P3 issues have been fixed.

## December 5, 2026: everything inside .emuhub

- The shared ROM library is `.emuhub/ROMs/<system>`; each emulator's own data is `.emuhub/q2-boy`, `q2-pico8`, `q2-n64`, `atari2600`.
- N64, Pocket Boy and the Atari 2600 have card paths built in: `card: hub` rewrites `/mnt/mmc/...` in their programs to `/tmp/eh/...` (a link to `.emuhub`) after each install. PICO-8 uses `Q2_PICO8_DATA`, `Q2_PICO8_LIBRARY`, `Q2_PICO8_ROMS`.
- Root folders from the earlier shared layout are merged into `.emuhub` at start (`move:`); nothing is overwritten.
- PICO-8 and the Atari 2600 are never installed at the card's root (`root: no`, `card: hub`).
- Verified on the host test rig only; needs a check on a real Q2 that each emulator finds its games and saves.

## December 18, 2026: Neo Geo Pocket available (Experimental)

- `catalog.txt`: lampsonlnguyen/q2-neogeopocket (RACE) for the `neogeopocket` console, Experimental. Its program
  names `/mnt/mmc/.emuhub/q2-neogeopocket` and `/mnt/mmc/.emuhub/ROMs/ngp` itself, so no `card: hub` or `env:`.
- `ngp` added to the shared library's systems (`.emuhub/ROMs/ngp` made at start; the card root's `ROMs/ngp` moved in).
- Downloads: an Experimental badge that doesn't fit beside a long name leads the status line instead.
- Host test: GET, install path, ROM move, launch and exit (102 checks pass). The emulator itself passes its own
  smoke and panel checks under QEMU; not yet run on a physical Q2.

## December 24, 2026: iPod Games available (Experimental)

- `catalog.txt`: lampsonlnguyen/q2-ipg-emu for the new `ipod` console (`12-ipod.q2m`), Experimental, `root: no`. Its
  program uses `.emuhub/q2-ipg-emu` and `.emuhub/ROMs/ipod` itself, so no `card: hub` or `env:`. Its id is `ipg-emu`.
- `ipod` added to the shared library's systems.
- It plays decrypted games only. Never add games, keys or decryption to this repository, its tests or its CI.
- Host test: GET from a prerelease that also has a loose `.ipg`, install path, launch and exit, with a stand-in
  program. Not yet run on a physical Q2.
- Released as v2.7 at the owner's request (2026-12-24), before physical Q2 validation.

## December 24, 2026: safer downloads (v2.8)

- `4713a34`: `src/net.c` checks ZIP bounds without 32-bit overflow, stops at the end of cut-off JSON, limits JSON
  nesting to 64, and keeps downloads and redirects on HTTPS with TLS 1.2 or newer.
- PASS: `test/run.sh`, the MIPS build, damaged ZIP and JSON cases under AddressSanitizer (not in the test suite), and
  a host libcurl fetch of the v2.7 ZIP from GitHub with the same options.
- Released as v2.8 at the owner's request (2026-12-24). Not yet run on a physical Q2.

## December 24, 2026: languages (v2.9)

- The menus follow Q2 Pod's language (`LANG` under `[Q2POD]` in `/mnt/data/config.ini`) in 33 languages. EmuHub carries its
  own translations: `lang/<code>.tsv`, compiled by `tools/langpack.py build` into the `lang/<code>.q2l` that is packaged.
  After changing a text in the code, change it in `lang/` too; CI runs `tools/langpack.py check` and `test/lang_check.c`.
- The consoles' histories, download error details and `emuhub.log` stay in English.
- PASS: `test/run.sh` in English and Vietnamese, `test/drive.py` also in Arabic, German and Hungarian (106 checks each),
  damaged language files under AddressSanitizer.
- BLOCKED: not run on a physical Q2; the translations have not been checked by native speakers.
- Released as v2.9 at the owner's request (2026-12-24).

## Next agent priorities

1. Inspect current branches and commits before duplicating work. Prioritize Gambatte DMG gameplay freeze (q2-boy), stable console selection and child-process wheel isolation (EmuHub).
2. Preserve Carbon-66's EmuHub 2.0 architecture, the shared ROM library and persistent data **inside `.emuhub`** (owner's decision, 2026-12-05: nothing at the card's root; `catalog.txt`'s `card: hub`, `move:` and `env:` keep N64, Pocket Boy, the Atari 2600 and PICO-8 there), non-overwriting migration and uninstall safety. Leave PS1 unchanged. Playdate is enabled at the owner's request (2026-12-07); retain its shared library and persistent data inside .emuhub, and validate real hardware separately.
3. Follow README validation checklist, especially live installs/updates, actual gameplay, audible audio, Bluetooth, interrupted migrations and physical Q2 testing. Record commit/tag and PASS/FAIL/BLOCKED for each test; do not mark untested behavior as passed.
4. Use development branches and CI artifacts for corrective work, and coordinate further official releases after validation. Update the README handoff with commit/PR links and evidence as work lands.

Do not rewrite existing architecture or erase legacy user data to simplify testing. Use disposable test card data and retain backups.
