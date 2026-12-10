//go:build linux

package deck

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"strconv"
)

const uinputSetupCommands = `sudo modprobe uinput
    echo uinput | sudo tee /etc/modules-load.d/onyxide-deck.conf
    echo 'KERNEL=="uinput", SUBSYSTEM=="misc", TAG+="uaccess", OPTIONS+="static_node=uinput"' | sudo tee /etc/udev/rules.d/99-onyxide-deck.rules
    sudo udevadm control --reload-rules && sudo udevadm trigger /dev/uinput
    Then log out and back in. This lets programs you run type on your keyboard.`

// runDoctor checks what the deck needs from a Linux system. It only reports, and
// prints the commands to run, because they need sudo.
func runDoctor(out io.Writer) {
	report(out, "USB serial access", inGroup("dialout"),
		"sudo usermod -aG dialout $USER\n    Then log out and back in.")
	_, brlttyErr := exec.LookPath("brltty")
	report(out, "brltty is not taking the board's USB chip", brlttyErr != nil,
		"sudo apt remove brltty\n    Ubuntu's braille service claims CH340 chips, so the board disappears. Skip this if you use a braille display.")
	report(out, "Shortcut buttons can use "+uinputPath, uinputWritable(), uinputSetupCommands)
	_, loginctlErr := exec.LookPath("loginctl")
	report(out, "Lock detection (loginctl)", loginctlErr == nil,
		"Without systemd the deck cannot see a locked screen, and stays active when locked.")
	if loginctlErr == nil {
		locked := sessionLocked()
		report(out, "Session reads as unlocked", !locked,
			"The deck will stay on its lock screen. Run it from inside your desktop session, not over SSH.")
	}
	report(out, "A terminal program for \"terminal\": true buttons", terminalWindow("true") != nil,
		"sudo apt install konsole")
	fmt.Fprintln(out, "\nAlso lock the screen once and check the deck shows its lock screen: not every screen locker reports to logind.")
}

func report(out io.Writer, name string, ok bool, fix string) {
	if ok {
		fmt.Fprintf(out, "ok    %s\n", name)
		return
	}
	fmt.Fprintf(out, "FIX   %s\n    %s\n", name, fix)
}

func inGroup(name string) bool {
	group, err := user.LookupGroup(name)
	if err != nil {
		return true // Some distributions have no such group and use another rule.
	}
	groups, err := os.Getgroups()
	if err != nil {
		return false
	}
	for _, id := range groups {
		if strconv.Itoa(id) == group.Gid {
			return true
		}
	}
	return false
}

func uinputWritable() bool {
	file, err := os.OpenFile(uinputPath, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}
