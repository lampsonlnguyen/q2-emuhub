# Emu Hub v1.0.0-beta.4

A new look, after Slot's cartridge shelf on the RG SP, with consoles instead of cartridges.

- **Console shelf.** The consoles stand on a shelf against a lit wall. The chosen one is full size and lifted forward with its shadow, and its neighbours sit smaller at the screen's edges. The name, its state and page dots are under the shelf.
- **Motion.** The shelf glides on a spring, so a fast wheel spin or a run of Previous/Next carries it smoothly. A finger drags it directly and it settles on the nearest console.
- **Launch.** The console rises, the rest step aside, and the screen switches over like an old CRT, squeezing to a line and then a dot before the emulator starts. Coming back opens the screen the same way.
- **Q2 Pod's status bar** runs along the top as on Q2 Pod's own pages: the clock, Wi-Fi and battery under Modern and Minimal, and the theme's gloss with the title under Classic. The battery shows its level, green while charging and red when low.
- **Theme.** The wall, shelf, dots and pop-ups follow the Q2 Pod theme (`Q2_POPUP`), Light Mode included.
- **Artwork.** Console art painted on a black backdrop (PlayStation 1, Atari 2600) has the backdrop lifted away so it stands on the shelf.
- **Speed.** Per-frame drawing uses integers only, and the panel gets a direct path for its 32-bit format.

Known limits: the clock is 12-hour, as Q2 Pod doesn't tell apps its 24-hour setting, and the bar has no play/pause icon. Physical-device performance remains unverified.
