# Warmyay

Run `warmyay` to update Arch with yay. Two optional systemd timers prepare updates every four hours. Pacman downloads repository packages. Your user account builds updates for installed AUR packages. You choose when to install them.

Warmyay uses the yay executable on your PATH and its existing build directory. Standard commands such as `warmyay -Syu`, `warmyay -S ripgrep`, and `warmyay -Rns ripgrep` work as in yay.

## Install on Arch Linux

Install Go 1.23 or later, base-devel, Git, and yay. The integration test uses yay 13.1.1 at `/usr/bin/yay`. Run the build as your regular user.

```sh
make build
make test
sudo make install
sudo systemctl daemon-reload
systemctl --user daemon-reload
sudo systemctl enable --now warmyay-repo.timer
```

**Review the AUR risk before enabling unattended builds.** Updated PKGBUILDs can run arbitrary commands with your account's permissions before you review them. The timer covers all installed AUR packages that yay reports as upgradable. It can advance the Git checkouts you normally review in yay. Leave this timer disabled if you want to review every change first.

```sh
systemctl --user enable --now warmyay-aur.timer
```

The user timer runs while your systemd user manager is active. Both timers allow up to ten minutes of random delay. Missed calendar runs can start when the timer becomes active again.

## Prepare updates now

```sh
sudo systemctl start warmyay-repo.service
systemctl --user start warmyay-aur.service
warmyay -Syu
```

To see the last run, use `journalctl -u warmyay-repo.service` and `journalctl --user -u warmyay-aur.service`. Check the next runs with `systemctl list-timers warmyay-repo.timer` and `systemctl --user list-timers warmyay-aur.timer`.

## Change battery behavior

Both services check external power before starting and every five seconds during a run. Unplugging stops the current job. The next scheduled run retries. Manual updates work on battery.

To allow both jobs on battery, add this line to `/etc/warmyay.conf` with `sudoedit /etc/warmyay.conf`.

```ini
WARMYAY_ON_BATTERY=1
```

Use `0` to restore the default. To override only AUR builds, set the value in `~/.config/warmyay.conf`. The services read these files at startup. For a single manual run, use `WARMYAY_ON_BATTERY=1 warmyay preload aur`.

## What gets reused

- The repository service runs pacman in download-only mode with a separate sync database in `/var/lib/warmyay`. It reads installed package records and fills pacman's configured cache. Your live sync databases stay unchanged.
- The AUR service checks published versions, groups split packages by base, and fast-forwards clean checkouts. It stages builds in a temporary directory and links finished archives into makepkg's destination. It never requests sudo or installs missing dependencies.
- Yay still refreshes metadata, checks sources, and prompts for installation. Newer versions, missing dependencies or keys, dynamic versions, clean builds, and forced rebuilds can require more work. Background builds use standard makepkg and honor yay's makepkg configuration file. Custom build flags and custom makepkg binaries are outside the tested setup.
- Warmyay uses a lock to keep interactive commands out of an active AUR build. Run `systemctl --user stop warmyay-aur.service` to interrupt one. Direct calls to yay bypass this lock.

## Test with local packages

Run `make integration` as a regular user on Arch. The script simulates AUR discovery, builds two versions with makepkg, checks that yay skips both builds, and exercises pacman against a temporary local repository under fakeroot.

## Uninstall

```sh
systemctl --user disable --now warmyay-aur.timer
systemctl --user stop warmyay-aur.service
sudo systemctl disable --now warmyay-repo.timer
sudo systemctl stop warmyay-repo.service
sudo make uninstall
sudo systemctl daemon-reload
systemctl --user daemon-reload
```

This leaves your caches, the private sync database, and configuration files in place.
