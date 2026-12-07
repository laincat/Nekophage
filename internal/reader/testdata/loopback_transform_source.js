// The same loopback pages as loopback_source.js, plus Core's pixel path: the
// source asks Core to rotate every page before the reader sees it. Used by
// cmd/runcheck to prove that a source's modifyImage actually runs on this
// machine, not just that an image was downloaded.
class LoopbackTransform extends ComicSource {
  name = "Loopback Transform"
  key = "loopback_transform"
  version = "1.0.0"
  minAppVersion = "1.6.0"

  search = {
    load: async (keyword) => ({
      comics: keyword === "probe"
        ? [{ id: "one", title: "Loopback Comic", cover: "" }]
        : [],
      maxPage: 1,
    }),
  }

  comic = {
    loadInfo: async (id) => ({
      id, title: "Loopback Comic", tags: {},
      chapters: {"1": "Chapter 1"},
    }),
    // The served picture is 320x1200; a rotation makes Core report a 1200x320
    // PNG, which no download-only path can produce.
    onImageLoad: (url) => ({
      url,
      modifyImage: "let modifyImage = (image) => image.copyAndRotate90()",
    }),
    loadEp: async () => ({
      images: ["http://127.0.0.1:18731/1.png"],
    }),
  }
}
