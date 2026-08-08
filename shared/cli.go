package shared

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

func Confirm(r io.Reader, w io.Writer, prompt string) (bool, error) {
	reader := bufio.NewReader(r)
	for {
		fmt.Fprint(w, prompt)
		line, err := reader.ReadString('\n')
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}
