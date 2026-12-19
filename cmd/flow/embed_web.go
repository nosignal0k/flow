//go:build embed_web

package main

import (
	"io/fs"

	"github.com/nosignal0k/flow/web"
)

func loadEmbeddedWebFS() (fs.FS, error) {
	return web.DistFS()
}
