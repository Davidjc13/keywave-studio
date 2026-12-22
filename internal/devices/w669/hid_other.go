//go:build !windows && !linux

package w669

func openPlatformW669() (hidDevice, bool, string, string) {
	return nil, false, "", ""
}
