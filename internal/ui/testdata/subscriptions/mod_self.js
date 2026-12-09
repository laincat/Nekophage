// The address in this entry is one example instance: the list marks it
// selfHosted, so the manager must not preselect it and must not batch-install
// it. Installing it by hand is what the entry is for.
class ModSelf extends ComicSource {
  name = "MOD 自托管"
  key = "mod_self"
  version = "1.0.0"
  minAppVersion = "1.6.0"
  search = {load: async () => ({comics: [], maxPage: 1})}
}
