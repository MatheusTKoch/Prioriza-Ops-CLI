//go:build !windows

package runner

func relaunchElevated(string, []string) error {
	return nil
}
