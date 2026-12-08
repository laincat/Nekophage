// A comic source with no site behind it: the chapter's pages live on
// 127.0.0.1:18731, which `cmd/readercheck -serve` fills with one tall PNG per
// path. Two pages in the first chapter, because the double-page layout cannot be
// measured on a one-page chapter — `-layout` used to need a real source for that
// reason — and a second chapter so a check can tell which chapter a reader came
// back to.
class LoopbackPages extends ComicSource {
  name = "Loopback Pages"
  key = "loopback_pages"
  version = "1.0.0"
  minAppVersion = "1.6.0"

  search = {
    load: async (keyword) => ({
      comics: keyword === "probe"
        ? [{ id: "one", title: "Loopback Comic", cover: "http://127.0.0.1:18731/cover.png" }]
        : [],
      maxPage: 1,
    }),
  }

  comic = {
    // Chapters are a map of id to title, and a chapter's pages come back from
    // loadEp: that is the shape Core reads for v2 sources. Two chapters, because
    // "the reader came back to the chapter it was left in" cannot be told from
    // "the reader opened the first chapter again" on a comic that has one.
    loadInfo: async (id) => ({
      id, title: "Loopback Comic", tags: {},
      chapters: {"1": "Chapter 1", "2": "Chapter 2"},
    }),
    // The second chapter has three pages and the first two, so the place says
    // which chapter it belongs to as well as where in it.
    loadEp: async (comicID, chapterID) => ({
      images: chapterID === "2"
        ? ["http://127.0.0.1:18731/1.png", "http://127.0.0.1:18731/2.png", "http://127.0.0.1:18731/3.png"]
        : ["http://127.0.0.1:18731/1.png", "http://127.0.0.1:18731/2.png"],
    }),
    // A thread and a favourites list, so the probes that need one are not
    // forced to borrow a script from another repository. Both answer from the
    // fixture itself: no site, no login.
    loadComments: async () => ({
      comments: [{
        id: "c1",
        userName: "Fixture Reader",
        content: "a comment from the fixture",
        time: "2026-01-01",
      }],
      maxPage: 1,
    }),
  }

  // A category page: one part with two values, answered by categoryComics.load.
  // Without it the category check has nowhere to run offline.
  category = {
    title: "Loopback Category",
    parts: [
      { name: "类型", type: "fixed", itemType: "category", categories: ["连载", "完结"], params: [] },
    ],
  }

  categoryComics = {
    load: async (category, param, options, page) => ({
      comics: [{ id: "one", title: "Loopback Comic", cover: "" }],
      maxPage: 1,
    }),
  }

  // Two browses, because a single section is drawn without the chip row: the
  // chips check cannot see whether a source's declaration reached the interface
  // unless there is more than one.
  explore = [
    {
      title: "Recent",
      type: "multiPageComicList",
      load: async () => ({ comics: [{ id: "one", title: "Loopback Comic", cover: "" }], maxPage: 1 }),
    },
    {
      title: "All",
      type: "multiPageComicList",
      load: async () => ({ comics: [{ id: "one", title: "Loopback Comic", cover: "" }], maxPage: 1 }),
    },
  ]

  favorites = {
    multiFolder: false,
    addOrDelFavorite: async () => true,
    loadFolders: async () => ({ folders: { f1: "收藏" }, favorited: [] }),
    loadComics: async () => ({
      comics: [{ id: "one", title: "Loopback Comic", cover: "" }],
      maxPage: 1,
    }),
  }
}
