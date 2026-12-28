package ichor

import (
	"embed"
	"strings"
)

//go:embed std/*.ichor
var StdFS embed.FS

//go:embed runtime/ichor_rt.h runtime/ichor_rt.c
var RuntimeFS embed.FS

// LookupStdlib resolves an embedded `std.<name>` module source.
func LookupStdlib(modKey string) (string, bool) {
	if !strings.HasPrefix(modKey, "std.") {
		return "", false
	}
	name := strings.TrimPrefix(modKey, "std.")
	data, err := StdFS.ReadFile("std/" + name + ".ichor")
	if err != nil {
		return "", false
	}
	return string(data), true
}

// RuntimeSources returns the embedded C runtime header and implementation.
func RuntimeSources() (header []byte, source []byte) {
	header, _ = RuntimeFS.ReadFile("runtime/ichor_rt.h")
	source, _ = RuntimeFS.ReadFile("runtime/ichor_rt.c")
	return header, source
}
