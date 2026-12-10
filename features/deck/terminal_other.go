//go:build !windows && !linux

package deck

func terminalWindow(_ string) []string {
	return nil
}
