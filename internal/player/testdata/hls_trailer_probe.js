// The subtitle and audio fixture, with a poster and a trailer declared on the
// item. The trailer is the same clip the episode is cut from: what is being
// checked is that playing it leaves the episode's page, position, audio and
// subtitle track alone, not that the trailer is a different film.
class HLSProbe extends VideoSource {
  name = "Local HLS trailer probe";
  key = "hls_trailer_probe";
  version = "1.0.0";
  search = {
    load: async () => {
      await Network.get("http://127.0.0.1:18732/login", {});
      return {
        videos: [{
          id: "clip", title: "Local HLS clip with a trailer",
          cover: "http://127.0.0.1:18732/cover.png",
          extra: { trailerUrl: "http://127.0.0.1:18732/stream.mp4" },
        }], maxPage: 1,
      };
    },
  };
  video = {
    loadInfo: async () => ({
      id: "clip", title: "Local HLS clip with a trailer",
      lines: [{ id: "local", name: "Local", episodes: [{ id: "ep1", title: "Episode 1" }] }],
    }),
    loadPlay: async () => ({
      url: "http://127.0.0.1:18732/master.m3u8",
      format: "hls",
      headers: { Referer: "https://fixture.invalid/" },
    }),
  };
}
