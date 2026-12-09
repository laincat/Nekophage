class ModA extends ComicSource {
  name = "MOD 甲"
  key = "mod_a"
  version = "1.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
