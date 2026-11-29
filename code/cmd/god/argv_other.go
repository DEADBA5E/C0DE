//go:build !darwin && !linux

package main

func processArgs(int) []string { return nil }
