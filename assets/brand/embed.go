package brand

import _ "embed"

// IconPNG is the 1024x1024 transparent PNG application icon generated from icon.svg.
//
//go:embed icon.png
var IconPNG []byte

// Icon256PNG is the 256x256 transparent PNG application icon used for desktop icon themes.
//
//go:embed icon-256.png
var Icon256PNG []byte

// Icon512PNG is the 512x512 transparent PNG application icon used for desktop icon themes.
//
//go:embed icon-512.png
var Icon512PNG []byte

// IconSVG is the scalable vector master icon used for Linux hicolor scalable desktop entries.
//
//go:embed icon.svg
var IconSVG []byte
