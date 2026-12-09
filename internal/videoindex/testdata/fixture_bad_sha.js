class FixtureBadSHA extends VideoSource {
  name = "Fixture bad sha"; key = "fixture_bad_sha"; version = "1.0.0"
  search = {load: async () => ({videos: [], maxPage: 1})}
  video = {loadPlay: async () => ({url: "https://fixture.invalid/clip.mp4", format: "mp4"})}
}
