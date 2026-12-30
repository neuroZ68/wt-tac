module github.com/wttac/wt-tac

go 1.26.0

replace github.com/maxsupermanhd/wrpl-inspector/v3 => ./third_party/wrpl-inspector

require (
	github.com/gorilla/websocket v1.5.3
	github.com/maxsupermanhd/wrpl-inspector/v3 v3.0.0
	golang.org/x/image v0.49.0
)

require (
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808 // indirect
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	github.com/klauspost/compress v1.18.3 // indirect
	github.com/mattn/go-colorable v0.1.13 // indirect
	github.com/mattn/go-isatty v0.0.19 // indirect
	github.com/pierrec/lz4/v4 v4.1.25 // indirect
	github.com/rs/zerolog v1.34.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)
