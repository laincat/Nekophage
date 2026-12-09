class ExtA extends ComicSource {
  name = "扩展甲"
  key = "ext_a"
  version = "1.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
