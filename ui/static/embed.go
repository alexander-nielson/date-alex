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
	stylesURL     = assetURL("styles.css")
	mainJSURL     = assetURL("main.js")
	datastarURL   = assetURL("datastar.js")
	faviconSVGURL = assetURL("favicon.svg")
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

// FaviconSVGURL returns the cache-busted URL for the Blood Moon & Raven SVG favicon.
func FaviconSVGURL() string { return faviconSVGURL }

// FaviconICO returns the embedded multi-size favicon.ico bytes.
func FaviconICO() []byte {
	data, err := embeddedDist.ReadFile("dist/favicon.ico")
	if err != nil {
		return nil
	}
	return data
}

// AppleTouchIconPNG returns the embedded 180x180 apple-touch-icon.png bytes.
func AppleTouchIconPNG() []byte {
	data, err := embeddedDist.ReadFile("dist/apple-touch-icon.png")
	if err != nil {
		return nil
	}
	return data
}

// DistFS returns the compiled static asset filesystem rooted at dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
