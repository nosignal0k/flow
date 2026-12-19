//go:build !embed_web

package main

import "io/fs"

func loadEmbeddedWebFS() (fs.FS, error) {
	return nil, nil
}
