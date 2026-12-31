package staticassets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
)

//go:embed dist/*
var embeddedDist embed.FS

var (
	stylesURL   = assetURL("styles.css")
	mainJSURL   = assetURL("main.js")
	datastarURL = assetURL("datastar.js")
)

func assetURL(name string) string {
	data, err := embeddedDist.ReadFile("dist/" + name)
	if err != nil || len(data) == 0 {
		return "/static/" + name
	}
	sum := sha256.Sum256(data)
	return "/static/" + name + "?v=" + hex.EncodeToString(sum[:4])
}

// StylesURL returns the cache-busted URL for the compiled Tailwind stylesheet.
func StylesURL() string { return stylesURL }

// MainJSURL returns the cache-busted URL for the bundled main.js script.
func MainJSURL() string { return mainJSURL }

// DatastarURL returns the cache-busted URL for the vendored Datastar runtime.
func DatastarURL() string { return datastarURL }

// DistFS returns the compiled static asset filesystem rooted at dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
