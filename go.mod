module github.com/laincat/nekophage

go 1.27.4

toolchain go1.27.5

require (
	github.com/egoist/mygo v1.0.0-beta.14.0.20261222132104-18db850e2fdb
	github.com/laincat/veneracat-core v0.0.0
	golang.org/x/net v0.65.1-0.20261217202011-75aa760ea88c
	modernc.org/sqlite v1.64.1-0.20261219123529-d6c9b7af28f2
)

require (
	github.com/MoeForge/moego v0.1.0-alpha.6 // indirect
	github.com/MoeForge/moejs v0.2.0-alpha.6 // indirect
	github.com/andybalholm/cascadia v1.3.6-0.20261218040855-0ca8264de173 // indirect
	github.com/antchfx/htmlquery v1.4.1-0.20261215161721-0b00e6543281 // indirect
	github.com/antchfx/xpath v1.4.2-0.20261218155018-047e74b975fa // indirect
	github.com/cloudflare/circl v1.6.6-0.20261216164134-db2e483979aa // indirect
	github.com/dustin/go-humanize v1.1.1-0.20261211012931-40bf541cde25 // indirect
	github.com/ebitengine/purego v0.12.0-alpha.2.0.20261218143009-3285936baefd // indirect
	github.com/go-text/typesetting v0.3.6-0.20261216161946-8e486eb17925 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/uuid v1.6.1-0.20241114170450-2d3c2a9cc518 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/crypto v0.62.1-0.20261221220334-4677eb4e1796 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/sys v0.51.1-0.20261221221843-213b6d7f53a3 // indirect
	golang.org/x/text v0.45.0 // indirect
	modernc.org/libc v1.83.4-0.20261221121553-b25e2054047c // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.2 // indirect
)

// The Core checkout scripts/fetch-core.sh clones into build/core (at the
// latest upstream main). Drop the replace once Core is
// tagged and the require names that version.
replace github.com/laincat/veneracat-core => ./build/core
