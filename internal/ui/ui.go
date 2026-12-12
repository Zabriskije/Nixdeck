// Package ui carries the built web front end inside the binary.
package ui

import (
	"embed"
	"io/fs"
)

// dist is filled by the web build (web/, `just build`). The .gitkeep it ships with keeps the
// pattern matching on a fresh checkout, so the Go side builds and tests without the front end.
//
//go:embed all:dist
var dist embed.FS

// Files returns the front end's files, rooted at the folder index.html sits in.
func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a constant valid path: Sub cannot refuse it.
	}
	return files
}
