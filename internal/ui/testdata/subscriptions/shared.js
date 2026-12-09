// The key shared by all three tracks. The main track's document lists it at
// 2.0.0; the extended one lists the same key at 1.0.0, which a merge must not
// choose.
class Shared extends ComicSource {
  name = "共享源（主）"
  key = "shared"
  version = "2.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
