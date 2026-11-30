# Emu Hub v1.0.1

Easier installation: emulators install from their releases as they are actually packaged.

- **More release names.** A release ZIP may carry a version in its name (`q2-boy_v0.4.4.zip`, `q2-atari2600-v0.3.0-beta.zip`) or be a card package (`psxemu-card.zip`), as well as the plain `q2-<id>.zip` or `<id>.zip`.
- **Only the app's folder is installed.** A README, `Source/` or anything else beside the app's `.<id>/` folder is left out instead of failing the install.
- **Launcher scripts.** An app whose `q2-<id>` is a script starting its program (N64's) installs, and files the package marks executable stay executable.
- **`root=1` apps install,** as the App Store allows them (Pocket Boy). Started from the hub they run as the hub's user.
- **Clear reasons.** A failed install says why: no release to install, package not as expected, not a Q2 card game, not built for the Q2, download damaged, or can't reach GitHub.

Pocket Boy and N64 now install from the hub, alongside PICO-8 and PlayStation 1. Atari 2600's current release is packed inside an extra folder as `.atari/q2-atari`, so it needs repacking as `.atari2600/q2-atari2600` before it installs.
