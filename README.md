# Ultimate Guild Roster Helper App

A desktop app for Windows (Microsoft Store) and Linux. It downloads profession
data for every member of your WoW Forever guilds from Blizzard's API and
writes it into the SavedVariables file of the **Ultimate Guild Roster Helper**
addon. Ultimate Guild Roster and other addons then read it in game.

Status: preparing the first release, 0.1.0. Setup, fetching and writing the
file are built and tested against a fake server, and a real run into the game
was confirmed on 2026-11-24: a fetch of Nameless (US) showed up in Ultimate
Guild Roster's roster. The design is in
[docs/DESIGN.md](docs/DESIGN.md).

## What works today

- **Setup wizard** on first run, in four steps: Blizzard API client, guilds,
  SavedVariables folders, finish.
- **Blizzard API client**: you paste your own Client ID and Client Secret from
  <https://develop.battle.net/access/clients>. The Client ID is saved in the
  settings file; the secret goes into the OS credential store (Windows
  Credential Manager, or the Secret Service on Linux) and is never shown again.
  Ticking **Remember Client ID on this PC** keeps the Client ID in the
  credential store too, so it is filled in again after a reinstall or a lost
  settings file.
  **Test** asks Blizzard whether it accepts them.
- **Guilds**: add guilds by region and name. Adding one looks it up on WoW
  Forever first and reports how many members it has, so a misspelt name is
  caught straight away.
- **Folder search**: finds every account SavedVariables folder under the WoW
  install, shows which game it belongs to and whether the addon is installed
  there, and ticks Forever accounts with the addon by default. You can also
  add a WoW install folder (needed on Linux, inside the Wine/Proton prefix) or
  a SavedVariables folder by hand.
- **Settings tab**: change any of the above, plus two options: back up the
  file before writing, and turn on the addon's login report. Its **About**
  panel shows the app's version; in the installed MSIX package it also has
  **Check for updates**, which opens the app's Microsoft Store page, where the
  Store offers an update when there is one. An unpackaged copy says it is not
  updated automatically.
- **Update notice**: at start-up the installed package asks the Microsoft
  Store whether it has an update; if it does, a notice at the top of the
  window offers **Update** (the Store page) or **Later**.
- **Dashboard tab**: **Fetch now** refuses while WoW is running, then fetches
  every guild member's profile and professions (with live progress and a
  **Stop** button) and writes `Ultimate Guild Roster Helper.lua` into every
  chosen folder, including each character's points in every talent tree
  (09/37/05, 0 for an empty tree) for the active and second spec, their
  individual talents, and each known recipe's spell id (`spells`, looked up in
  the game's recipe table from wago.tools, downloaded once per WoW Forever
  build and cached; if it cannot be had, the file is written without spells
  and the summary says why). It keeps
  characters already in the file that were fetched in
  the last 30 days, drops older ones (Blizzard's API terms), backs the old file
  up as `.lua.bak`, and leaves a file it cannot read untouched. A file holding
  only `UGRHelperDB = nil` (what WoW writes before the addon has stored
  anything) counts as empty and is written. A summary shows members fetched,
  skipped (Blizzard's data isn't available for them; a table of name and
  level), failed (a table of name and reason), each file written, and a
  green line telling you to log in to WoW. **Only fetch members in a level
  range** (Settings, off by default) fetches only the levels you type in;
  the rest are listed as not fetched, and their saved data is kept.
  Switching to Settings during a
  fetch keeps the progress and the summary; they are there when you switch
  back. Every fetch looks for a running WoW client again just before writing,
  and writes nothing if one has started since the fetch began.
- **Fetch automatically when WoW closes** (Settings, off by default, Windows
  only): while the app is open it watches the chosen SavedVariables folders;
  when the game saves its files on logout, the app waits for every WoW client
  to exit and then fetches, and the Dashboard shows it as an automatic fetch.
  Nothing polls: the folder watch is fsnotify and the exit is Windows
  signalling the game's process handle.

Settings are saved to `UGRHelperApp\config.json` in your user config folder
(`%AppData%` on Windows, `~/.config` on Linux). The installed MSIX app gets its
own private copy of that folder from Windows, so it does not share settings
with an unpackaged `bin\ugrhelperapp.exe`. Uninstalling the package deletes
them; an update keeps them.

## Building

Needs Go 1.26+, Node.js, and the Wails CLI pinned to v3.1.0:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 dev      # run with hot reload
wails3 build    # production build into bin/
```

### MSIX package

`wails3 task package GOOS=windows FORMAT=msix` builds an unsigned
`bin/ugrhelperapp-amd64.msix` from `build/windows/msix/app_manifest.xml`
(the identity the Store needs lives there). That file is the Store upload.
The package is packed by `tools/msixpack`, not `wails3 tool msix`: it draws
every logo at scales 100 to 400 and the taskbar's `Square44x44Logo` target
sizes (plated and unplated), indexes them into one `resources.pri` with
MakePri and packs with MakeAppx, so both need the Windows SDK. Without those
sizes a pinned taskbar button showed a blank tile after a reboot.
To install on this PC for testing, run `build/windows/msix/install-test.ps1`
(or `wails3 task windows:install:msix:test`). It builds its own
`bin/ugrhelperapp-amd64-test.msix`, signs it with a self-signed test
certificate and installs it as an update, raising the test revision each
time, so saved settings survive just as they do through a Store update.
The first run must be from an elevated PowerShell, to trust the
certificate. `-Uninstall` (elevated) removes the app, its settings and the
certificate. The log is `bin/install-test.log`.

### Setup installer

`wails3 task package GOOS=windows` builds an ordinary setup program,
`bin/UGRHelperApp-amd64-installer.exe`, for sharing outside the Store. It
needs NSIS (`winget install NSIS.NSIS`). It is unsigned, so Windows
SmartScreen warns on first run.

After changing a method on `AppService`, regenerate the TypeScript bindings
with `wails3 generate bindings -clean=true -ts -i`. Keep the `-i`: the
production build generates the models as interfaces, so the UI must use them
as types only, and Go's empty lists arrive as `null`.

## Tests

- Go: `go test ./...` (settings file, folder search, guild names, setup
  checks, and the Blizzard client against a fake server and saved replies).
- Live Blizzard API: `go test -tags live -run TestLive -v ./internal/blizzard`.
  With the app set up it needs nothing else: it uses the client, region and
  first guild the app saved. The environment variables at the top of
  `internal/blizzard/live_test.go` override them. `TestLiveTalents` logs every
  class's talent trees as the armory reports them; `TestLiveRecipes` shows
  what Blizzard's recipe data holds (no spell id). Not part of
  `go test ./...`.
- Live wago.tools: `go test -tags live -count=1 -run TestLiveWago -v
  ./internal/wago` fetches the newest WoW Forever recipe table into a
  temporary folder and checks three known recipe-to-spell pairs.
- Frontend: `npm run check` in `frontend/` (svelte-check).

The Go tests need `frontend/dist` to exist, because the app embeds it; run
`npm run build` in `frontend/` once first.

## Layout

| Path | What it is |
| --- | --- |
| `main.go` | Starts the app and its window |
| `appservice.go` | Everything the UI calls |
| `secrets.go` | The client secret in the OS credential store |
| `internal/config` | The settings file |
| `internal/wowpaths` | Finding SavedVariables folders; finding running WoW clients and waiting for them to exit |
| `internal/appicon` | Draws the app icon at any size (used by `tools/storeart` and `tools/msixpack`) |
| `autofetch.go` | Fetch automatically when WoW closes |
| `internal/blizzard` | The Battle.net API for WoW Forever: token, guild roster, character profile, professions |
| `internal/fetch` | One guild's fetch, mapped to the addon's data format |
| `internal/savedvars` | The addon's file: writing it, reading it back, merging |
| `internal/wago` | Recipe id to spell id, from the game's SkillLineAbility table on wago.tools, cached per build |
| `fetchnow.go` | Fetch now and Stop, as the Dashboard calls them |
| `frontend/` | The Svelte + TypeScript UI |
| `build/` | Wails build and packaging config (MSIX for the Store) |
| `tools/storeart` | Draws the app icon (`build/appicon.png`) and the Store logos (`docs/store/`): `go run ./tools/storeart` |
| `tools/msixpack` | Builds the MSIX: logo assets, `resources.pri`, MakeAppx (run by the MSIX package task) |
| `docs/DESIGN.md` | The design |
