package frontend

import "embed"

// Dist embeds the compiled offline Svelte + Vite frontend bundle.
//
//go:embed all:dist
var Dist embed.FS
