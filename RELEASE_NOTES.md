# Emu Hub v1.0.0

The first official release of Emu Hub: one place on Q2 Pod for the emulator card games — Pocket Boy, N64, PICO-8, PlayStation 1, Atari 2600 and, when it is out, Playdate.

- **Console shelf.** The consoles stand on a shelf; the chosen one is lifted forward with its animated artwork playing. The shelf glides with the wheel, Previous/Next or a finger.
- **Launch.** Centre starts the emulator with a CRT-style switch-over; the screen stays black until the emulator draws, and returns to the shelf when it ends. Emulators get their input, sound, dimming and Now Playing through the hub.
- **Install and update.** A missing emulator installs from its GitHub release (checked by SHA-256); Play/Pause checks for an update; holding Play/Pause uninstalls.
- **Q2 Pod's look.** The status bar, colours, pop-ups and Light Mode follow your Q2 Pod theme.
- **Your own artwork.** The console art ships as PNG and GIF files in `.emuhub/artwork/`. Put your own in `q2-emuhub/artwork/` on the card: it takes priority and is kept across updates. Animated GIFs play on the chosen console.
- **Since v1.0.0-beta.5:** artwork as editable files (the binary is 2 MB smaller), a faster start, no flash of the shelf between the launch animation and the emulator, the sound asked for during the launch, and updated N64 and PICO-8 artwork.

Requires Q2 Pod with card games; sound handover needs `audio2` in the firmware's capabilities.
