// A comic source with no site behind it, answering slowly, not at all, or not
// with a failure, so the window's loading, empty and failed screens can be
// photographed instead of described. It is a fixture, not part of the app.
let badAttempts = 0

class StateFixture extends ComicSource {
  name = "状态夹具"
  key = "state_fixture"
  version = "1.0.0"
  minAppVersion = "1.6.0"

  search = {
    load: async (keyword) => {
      if (keyword === "slow") {
        // Long enough to photograph the skeleton, short enough for a tool wait.
        await new Promise((resolve) => setTimeout(resolve, 4000))
        return { comics: [{ id: "one", title: "慢速结果", cover: "" }], maxPage: 1 }
      }
      if (keyword === "fail") {
        throw new Error("the fixture fails on purpose")
      }
      if (keyword === "detailfail") {
        return { comics: [{ id: "bad", title: "打不开的漫画", cover: "" }], maxPage: 1 }
      }
      return { comics: [], maxPage: 1 }
    },
  }

  comic = {
    loadInfo: async (id) => {
      if (id === "bad") {
        // Fails the first time only, so a retry that goes through the same
        // entry can be told from one that does nothing.
        badAttempts += 1
        if (badAttempts === 1) {
          throw new Error("the fixture cannot open this comic")
        }
      }
      return { id, title: "慢速结果", tags: {}, chapters: { "1": "第 1 话" } }
    },
    loadEp: async () => ({ images: [] }),
  }
}
