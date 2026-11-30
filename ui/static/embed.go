package staticassets

import (
	"embed"
	"io/fs"
)

//go:embed dist/*
var embeddedDist embed.FS

// DistFS returns the compiled static asset filesystem rooted at dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
