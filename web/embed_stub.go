//go:build !embed_web

package web

import "io/fs"

// DistFS returns nil when built without -tags embed_web so go test runs without web/dist.
func DistFS() (fs.FS, error) {
	return nil, nil
}
