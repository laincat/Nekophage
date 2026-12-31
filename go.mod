module github.com/laincat/nekophage

go 1.27.4

toolchain go1.27.5

require (
	github.com/egoist/mygo v1.0.0-beta.19.0.20261231004315-0bab3a4f2d46
	github.com/laincat/veneracat-core v0.0.0
	golang.org/x/net v0.65.1-0.20261229202506-763a1cdc5d04
	modernc.org/sqlite v1.64.1-0.20261230205026-e9e33df6bb5c
)

require (
	github.com/MoeForge/moego v0.1.0-alpha.6 // indirect
	github.com/MoeForge/moejs v0.2.0-alpha.7 // indirect
	github.com/andybalholm/cascadia v1.3.6-0.20261228211116-c2fd786153f9 // indirect
	github.com/antchfx/htmlquery v1.4.1-0.20261215161721-0b00e6543281 // indirect
	github.com/antchfx/xpath v1.4.2-0.20261228095017-b434a4cb8324 // indirect
	github.com/cloudflare/circl v1.6.6-0.20261229203711-4eae25d207a3 // indirect
	github.com/dustin/go-humanize v1.1.1-0.20261211012931-40bf541cde25 // indirect
	github.com/ebitengine/purego v0.12.0-alpha.2.0.20261218143009-3285936baefd // indirect
	github.com/go-text/typesetting v0.3.6-0.20261226135024-3ff6526bb861 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/uuid v1.6.1-0.20241114170450-2d3c2a9cc518 // indirect
	github.com/mattn/go-isatty v0.0.25-0.20261227153144-963af6d050cf // indirect
	github.com/ncruces/go-strftime v1.3.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/crypto v0.62.1-0.20261222204925-9fdfd382df7f // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/sys v0.51.1-0.20261222180422-cbc2f6131de5 // indirect
	golang.org/x/text v0.45.0 // indirect
	modernc.org/libc v1.83.7-0.20261228171512-92092e1be85f // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.2 // indirect
)

// The Core checkout scripts/fetch-core.sh clones into build/core (at the
// latest upstream main). Drop the replace once Core is
// tagged and the require names that version.
replace github.com/laincat/veneracat-core => ./build/core
