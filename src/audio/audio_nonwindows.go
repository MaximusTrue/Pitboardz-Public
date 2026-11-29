//go:build !windows

package audio

func StartDeviceWatch() bool { return false }
func PollDeviceWatch() int   { return 0 }
func StopDeviceWatch()       {}
