class FixtureBadBytes extends VideoSource {
  name = "Fixture bad bytes"; key = "fixture_bad_bytes"; version = "1.0.0"
  search = {load: async () => ({videos: [], maxPage: 1})}
  video = {loadPlay: async () => ({url: "https://fixture.invalid/clip.mp4", format: "mp4"})}
}
