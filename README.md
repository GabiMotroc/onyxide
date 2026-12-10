# onyxide

CLI tool built with Cobra.

## Usage

Windows
```bash
go run main.go app add rider  "C:\Work\Ebsco\MM.Tools.DeviceTools\MM.Tools.DeviceTools.sln""
```

```bash
go run main.go app add rider  "/path/to/project.sln"
```

```bash
go run main.go app clear
```

```bash
go run main.go app list
```

```bash
go install ./cmd/o
```

## Deck

`onyxide deck` shows your projects and custom buttons on a Cheap Yellow Display
(ESP32-2432S028) over USB. The firmware is kept separately from this repo.

```bash
onyxide deck init            # create deck.json
onyxide deck                 # run it (--debug also logs every touch)
onyxide deck status          # is it running, connected, locked?
onyxide deck stop            # stop the running deck
onyxide deck check           # validate deck.json and show what it will display
onyxide deck icons           # list the icons
onyxide deck autostart on    # start at login
onyxide deck doctor          # check this system is set up for the deck
onyxide deck update fw.bin   # install firmware without touching the board's buttons
```

Saving `deck.json` updates the screen. While the PC is locked the deck ignores
taps and hides its buttons, showing only the time and CPU and memory load.

A button can differ between systems, so one `deck.json` works on all your machines.
A button with no action on a system is hidden there:

```json
{ "label": "Terminal", "run": "pwsh", "terminal": true, "linux": { "run": "bash" } }
{ "label": "Herdr", "windows": { "run": "herdr-app.exe" } }
```

The overrides are `windows`, `linux` and `macos`, and each can set any button field.

The panel on USB-C boards shows colours inverted, so `deck.json` has `"invert": true`.
If the background is white rather than black, flip that setting.

### Linux

Linux support is written for KDE on Kubuntu and has not been tried on a real desktop
yet, so expect some rough edges. Start with `onyxide deck doctor`, which prints the
commands for anything missing. It needs access to the serial port and `/dev/uinput`.

- Shortcut buttons use a virtual keyboard, which works on both Wayland and X11.
- `"terminal": true` opens `$TERMINAL`, or the first terminal found, starting with Konsole.
- `deck autostart on` installs a systemd user service.
- Locking is detected through systemd-logind, so the screen locker must report to it:
  check the deck shows its lock screen when you lock. Other systems cannot detect
  locking, and the deck stays active.
- Firmware updates use `flash.sh` from the firmware repo.
