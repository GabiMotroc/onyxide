//go:build linux

package deck

import (
	"fmt"
	"os"
	"strings"
)

// processIsDeck checks the program too, since PIDs get reused and stopping a
// stranger's process would be much worse than failing to stop the deck.
func processIsDeck(pid int) bool {
	path, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	return err == nil && isDeckImage(path)
}

func isDeckImage(path string) bool {
	return strings.HasPrefix(path[strings.LastIndex(path, "/")+1:], "onyxide")
}
