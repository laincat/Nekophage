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
// It is raised to what the two sources that declared it needed, and the claim
// is only as wide as the evidence: JM Comic (jm 1.9.4) and Copy Manga
// (copy_web_routes 2.3.2) were installed from a fixed subscription index and run
// end to end anonymously — search, details, chapters, first image download and
// decode — at 1.16.0 before it was raised. Everything else 1.16.0 adds is
// unverified, so this is not a claim of complete 1.16.0 compatibility. A source
// that needs an interface this client lacks still fails at the call that needs
// it, which is what its own error says.
//
// Earlier the same way: 1.6.3 was raised after cxc and mangabz, gated on it,
// ran end to end.
const Level = "1.16.0"
