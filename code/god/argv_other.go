//go:build !darwin && !linux

package god

func processArgs(int) []string { return nil }
