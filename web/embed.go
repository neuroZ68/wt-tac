package web

import "embed"

// Dist embeds the compiled Vite + React tactical UI bundle from web/dist.
//
//go:embed dist/* dist/assets/*
var Dist embed.FS
