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
onyxide deck                 # run it
onyxide deck check           # validate deck.json and show what it will display
onyxide deck icons           # list the icons
onyxide deck autostart on    # start at login (Windows)
onyxide deck update fw.bin   # install firmware without touching the board's buttons
```

Saving `deck.json` updates the screen. While the PC is locked the deck ignores
taps and hides its buttons, showing only the time and CPU and memory load.

Windows detects locking directly. Linux asks systemd-logind, so it needs a screen
locker that reports to logind: check the deck hides itself when you lock. Other
systems cannot detect locking, and the deck stays active.
