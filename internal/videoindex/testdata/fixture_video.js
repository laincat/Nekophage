class FixtureVideo extends VideoSource {
  name = "Fixture video"; key = "fixture_video"; version = "1.0.0"
  search = {load: async () => ({videos: [{id: "clip", title: "fixture clip"}], maxPage: 1})}
  video = {
    loadInfo: async () => ({title: "Fixture clip", lines: [{name: "line", episodes: [{id: "ep1", title: "1"}]}]}),
    loadPlay: async () => ({url: "https://fixture.invalid/clip.mp4", format: "mp4"}),
  }
}
