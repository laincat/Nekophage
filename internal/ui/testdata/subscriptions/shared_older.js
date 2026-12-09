// What the extended track would install for the key the main track also lists.
// Only an install that bypassed the merge could reach it.
class SharedOlder extends ComicSource {
  name = "共享源（扩展）"
  key = "shared"
  version = "1.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
