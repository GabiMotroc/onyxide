//go:build !linux

package deck

import (
	"fmt"
	"io"
)

func runDoctor(out io.Writer) {
	fmt.Fprintln(out, "No setup checks are needed on this system.")
}
