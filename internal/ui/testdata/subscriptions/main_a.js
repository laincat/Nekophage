// A fixture comic source for the three-track subscription test. Each track's
// document points at one of these scripts; none of them has a site behind it,
// because the test is about reading the lists and installing from them, not
// about a search.
class MainA extends ComicSource {
  name = "主订阅甲"
  key = "main_a"
  version = "1.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
