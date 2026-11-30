# Emu Hub v1.0.0-beta.6

- **Editable artwork.** The console art now ships as plain PNG and GIF files in `.emuhub/artwork/` instead of inside the binary, so it can be looked at and replaced. Your own art in `q2-emuhub/artwork/` on the card takes priority and is kept across updates; an update puts back the shipped file names in `.emuhub/artwork/`. The binary is 2 MB smaller.
- **Faster to open.** The first screen decodes only the consoles on screen, and only a GIF's first frame until its console is chosen; the wall is drawn with integers. On a PC the first frame went from 58 ms to 14 ms, and the Q2, which does floating point in software, gains more.
- **Cleaner launch.** After the launch animation the screen now stays black until the emulator draws, instead of showing the shelf again in between.
- **Quicker emulator start.** The sound for N64 and Atari 2600 is requested as the launch animation begins, so the firmware's answer no longer adds to the wait.
- **Artwork.** Updated N64 and PICO-8 GIFs. Playdate shows as coming soon.

Physical Q2 performance remains unverified.
