//go:build !windows

package deck

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// writeRecorderScript makes an "app" that writes its first argument to marker.
func writeRecorderScript(t *testing.T, dir, marker string) string {
	t.Helper()
	script := filepath.Join(dir, "app.sh")
	body := "#!/bin/sh\nprintf '%s\\n' \"$1\" > " + strconv.Quote(marker) + "\n"
	if err := os.WriteFile(script, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	return script
}

func writeExecutable(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
}
