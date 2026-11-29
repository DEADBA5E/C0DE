package main

import (
	"bytes"
	"encoding/binary"

	"golang.org/x/sys/unix"
)

func processArgs(pid int) []string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return nil
	}
	argc := int(binary.LittleEndian.Uint32(raw[:4]))
	rest := raw[4:]
	if i := bytes.IndexByte(rest, 0); i >= 0 {
		rest = rest[i:]
	}
	rest = bytes.TrimLeft(rest, "\x00")
	fields := bytes.Split(rest, []byte{0})
	if len(fields) < argc {
		return nil
	}
	args := make([]string, argc)
	for i := range args {
		args[i] = string(fields[i])
	}
	return args
}
