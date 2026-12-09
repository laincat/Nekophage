class MainB extends ComicSource {
  name = "主订阅乙"
  key = "main_b"
  version = "1.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
