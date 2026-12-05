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

## Next agent priorities

1. Inspect current branches and commits before duplicating work. Prioritize Gambatte DMG gameplay freeze (q2-boy), stable console selection and child-process wheel isolation (EmuHub).
2. Preserve Carbon-66's EmuHub 2.0 architecture, shared ROM paths, copy-first non-overwriting migration, persistent data and uninstall safety. Leave PS1 unchanged and Playdate Coming Soon.
3. Follow README validation checklist, especially live installs/updates, actual gameplay, audible audio, Bluetooth, interrupted migrations and physical Q2 testing. Record commit/tag and PASS/FAIL/BLOCKED for each test; do not mark untested behavior as passed.
4. Use development branches and CI artifacts for corrective work, and coordinate further official releases after validation. Update the README handoff with commit/PR links and evidence as work lands.

Do not rewrite existing architecture or erase legacy user data to simplify testing. Use disposable test card data and retain backups.
