// Package sourceapi names the Venera source API level this client implements.
//
// A source declares `minAppVersion`, and the official client compares it with
// its own version, so this number is what every entry point has to report:
// the app itself and every checking tool. When the tools reported an older
// level than the app, a source gated on the newer one installed in the app and
// was refused by the tool, which made the tool's verdict wrong about the
// product.
package sourceapi

// Level is the source API level: what sources see through getAppVersion and
// what their minAppVersion is compared with.
//
// 1.17.0 adds no source interface. The runtime a source runs against —
// Venera-Next's assets/init.js — is byte-identical at v1.16.0 and v1.17.0
// (sha256 39819cff9a145979e1b7213893dbb5b3dec96adf), and the newest API it
// documents is marked @since 1.5.0, so nothing a source can call is new. What
// 1.17.0 does add is the app version a source reads and a written contract the
// reader now relies on: chapter order is reading order, chapter ids stay stable
// across history and downloads, and a gallery without chapters passes a null
// episode id to loadEp. Core keeps all three (see VeneraCat Core,
// docs/SOURCE-API-LEVELS.md), so this client serves the same surface at either
// number.
//
// The claim is only as wide as the evidence: photo_deck_geinou_nude 0.1.4,
// photo_deck_gravia 0.1.4 and photo_deck_idol_area 0.1.3 — the three sources
// that gate on 1.17.0 — were installed from their declared entries and run end
// to end anonymously: search, details, chapters, first image download and
// decode. Everything else 1.16.0 and 1.17.0 cover is not claimed as verified. A
// source that needs an interface this client lacks still fails at the call that
// needs it, which is what its own error says.
//
// Earlier the same way: 1.6.3 was raised after cxc and mangabz, gated on it,
// ran end to end; 1.16.0 after jm 1.9.4 and copy_web_routes 2.3.2 did.
const Level = "1.17.0"
