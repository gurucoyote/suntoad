module suntoad

go 1.27.4

require (
	github.com/gdamore/tcell/v2 v2.9.0
	github.com/giraffesyo/ingot v0.1.1
	github.com/go-opentype/fonts v0.14.0
	github.com/go-opentype/opentype v0.22.0
	github.com/go-pdfkit/pdfkit v0.26.0
	github.com/go-pdfkit/reader v0.20.0
	github.com/go-pdfkit/render v0.70.0
	github.com/go-webengine/engine v0.0.0
	github.com/mattn/go-runewidth v0.0.16
	github.com/yuin/goldmark v1.8.7
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
)

require (
	codeberg.org/readeck/go-readability/v2 v2.1.1 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/andybalholm/cascadia v1.3.3 // indirect
	github.com/araddon/dateparse v0.0.0-20210429162001-6b43995a97de // indirect
	github.com/breml/rootcerts v0.3.7 // indirect
	github.com/dlclark/regexp2/v2 v2.11.0 // indirect
	github.com/dop251/goja v0.0.0-20261121162556-79d6ad37b976 // indirect
	github.com/dsnet/compress v0.0.2-0.20230904184137-39efe44ab707 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/evanw/esbuild v0.28.2 // indirect
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/go-browserhttp/browserhttp v0.2.0 // indirect
	github.com/go-gfx/gfx v0.41.0 // indirect
	github.com/go-gfx/oksvg v0.4.0 // indirect
	github.com/go-gfx/wgsl v0.4.0 // indirect
	github.com/go-images/gif v0.2.0 // indirect
	github.com/go-images/images v0.3.0 // indirect
	github.com/go-images/jpeg v0.3.0 // indirect
	github.com/go-images/jpeg2000 v0.14.0 // indirect
	github.com/go-images/png v0.2.0 // indirect
	github.com/go-macos/metal v0.8.0 // indirect
	github.com/go-macos/objc v0.12.0 // indirect
	github.com/go-pdfkit/pdffont v0.4.0 // indirect
	github.com/go-shiori/dom v0.0.0-20230515143342-73569d674e1c // indirect
	github.com/go-simd/highway v0.0.14 // indirect
	github.com/go-sourcemap/sourcemap v2.1.4+incompatible // indirect
	github.com/go-webengine/esbuildsandbox v0.1.0 // indirect
	github.com/go-widgets/painter v0.17.1 // indirect
	github.com/gogs/chardet v0.0.0-20211120154057-b7413eaefb8f // indirect
	github.com/google/pprof v0.0.0-20240727154555-813a5fbdbec8 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/lucasb-eyer/go-colorful v1.2.0 // indirect
	github.com/refraction-networking/utls v1.8.2 // indirect
	github.com/rivo/uniseg v0.4.3 // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/tannevaled/gobig2 v0.2.0 // indirect
	github.com/tetratelabs/wazero v1.12.0 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/image v0.47.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

// The layout engine is a foreign repository, pinned by path, not by version:
// it changes under us and is not ours to fork. Risk and the reason are in
// AGENTS.md, "Abhängigkeiten".
replace github.com/go-webengine/engine => ../3rd/engine
