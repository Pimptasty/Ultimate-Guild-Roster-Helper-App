# Changelog

## [Unreleased]

## [0.1.9] - 2026-12-10

Package version 0.1.9.0, built for the Microsoft Store on 2026-12-10.

### Security

- Built with Go 1.27.5 (`toolchain go1.27.5` in `go.mod`; the `go` line stays
  1.26.0). govulncheck found 15 advisories in the Go 1.26.7 standard library,
  12 of them in code the app calls (`net/http`, `crypto/tls`, `crypto/x509`,
  `net/textproto`), among them GO-2026-6859 and GO-2026-6809. 1.26.11 closed
  those, then the new build gate found four more fixed in 1.26.12
  (GO-2026-7037, -7049, -7051, -7052) and GO-2026-7038 in `encoding/json/v2`,
  fixed only in 1.27.5. No third-party dependency was affected.
- Every Windows build is now gated on vulnerability scans
  (`build/windows/Taskfile.yml`, operator 2026-12-10: "you scan for code vulns
  beofre the build and package vulns afterwards"). Before compiling,
  `vuln:code` runs govulncheck over the source, failing on any vulnerable
  function the code calls. After compiling, `vuln:packages` runs govulncheck
  in binary mode over the built exe and `npm audit` over the frontend, failing
  on any vulnerable package shipped. govulncheck is pinned at v1.11.0 and run
  with `go run`, so it is compiled by the project's own toolchain: a copy
  installed with an older Go cannot load a newer standard library and fails.
  The Store package, the NSIS installer and the test install all go through
  this build. Dependabot was considered and not used (operator: "i don't need
  dependabot, it's just me and you").

### Fixes from the 0.1.8 self-audit

- The update re-check on window focus no longer starts a second Store query
  while one is still running, so quick alt-tabbing asks once.
- The wait for WoW to exit checks that the process it opened is a WoW client
  before waiting on it. Before, a client that exited between being listed and
  being opened could leave its process id reused by another program, and
  auto-fetch would wait on that program instead.
- When automatic fetch cannot wait for WoW to close (Windows refuses access to
  the game's process, for example when the game runs as administrator), the
  Dashboard now says so and points to **Fetch now**. Before, it gave up
  silently every session (Peer Review, 2026-12-09). Whether Windows refuses in
  that case is not verified. `TestFetchAfterGameExitsReportsAFailedWait`.
- `TestReloadWaitsForTheGameToExit`: a save while the game keeps running (a
  `/reload`, or logging out to character select) waits for the game to exit
  and never fetches mid-session.
- Prose comments removed from the code written in 0.1.6 to 0.1.8, under the
  standing no-comments rule; the reasoning they held is in this changelog.
- `TestVersionStampsAgree` fails when the version in any of the nine files that
  carry it differs from `build/config.yml`; they are still bumped by hand.

## [0.1.8] - 2026-12-09

Package version 0.1.8.0, built for the Microsoft Store on 2026-12-09.

### Updates

- The update notice now also checks the Microsoft Store whenever the app's
  window regains focus, not only at start-up, so an app left open for days
  still learns of a new version (Discord, Vishiswaz, 2026-12-09). The trigger
  is the window's focus event, not a timer. Pressing **Later** stops it
  checking again until the app is next started, so the notice does not come
  back each time the window is clicked.

## [0.1.7] - 2026-12-07

Package version 0.1.7.0, built for the Microsoft Store on 2026-12-07. Also in
this release: the Store description (`docs/STORE_DESCRIPTION.txt`) and the
privacy policy (`docs/PRIVACY.md`) now name wago.tools, the Microsoft Store
update check and automatic fetching, which they had left out since 0.1.3, 0.1.5
and 0.1.6; and `tools/Store-Status.ps1` reports what the Store is serving.

### Fetch

- **Fetch automatically when WoW closes fetched over and over** after the game
  closed, one fetch straight after another, and **Stop** only ended the
  current one (Discord bug report, Vishiswaz, 2026-12-07, with the option on,
  on 0.1.6). My design treated any game-saved file seen while the game was
  closed as a reason to fetch. A logout saves one file per addon, and fsnotify
  delivers those writes one at a time, so most of them arrived after the game
  had exited and each started its own fetch. The queue clearing after a fetch
  could not stop it, because the rest were not queued yet. Now a write counts
  only if a WoW client is running at the moment it arrives, so one game
  session is one fetch, and a write by anything else while the game is closed
  (a backup or sync program) never fetches. Pinned by `TestOneLogoutIsOneFetch`
  and `TestWriteWithGameClosedDoesNotFetch`. Not yet tried against a real game
  session. If the game's last save lands only after its process has gone, that
  session is not fetched automatically; I have not seen that happen.

## [0.1.6] - 2026-12-06

Package version 0.1.6.0, built for the Microsoft Store on 2026-12-06.

### Fetch

- **Fetch automatically when WoW closes**, a new option in Settings (off by
  default). While the app is open it watches the chosen SavedVariables folders;
  when the game saves its files on logout, the app waits for every WoW client
  to exit, then fetches and writes with nothing pressed. The Dashboard shows the
  progress and the result as for **Fetch now**, marked as automatic. Requested
  on Discord (Vishiswaz, 2026-12-06), forwarded by the Helper addon too. Nothing
  polls: the folder watch is `fsnotify` (now a direct dependency, v1.9.0) and
  the exit is Windows signalling the game's process handle
  (`WaitForSingleObject`). The request asked to wait a minute after the game
  closes and check again; there is no such wait, because the operator's rule is
  no timers, and the check below covers a game started in that time. Other
  systems than Windows never fetch automatically. Not yet tried against a real
  game session.
- Every fetch now looks for a running WoW client again just before it writes,
  and writes nothing if one has started since the fetch began (asked for by the
  Helper addon). Before, a game launched during a long fetch could load the file
  mid-write or overwrite it on logout.

### Package

- The app's taskbar button, when pinned, showed a blank tile after a reboot
  until the app was started (Discord bug report, Vishiswaz, 2026-12-06, with a
  screenshot). The package was built by `wails3 tool msix`, which ships one
  44x44 `Square44x44Logo.png` and no resource index, so the shell had nothing at
  the sizes it asks for until the running window lent it the program's icon.
  The package is now built by `tools/msixpack`: every logo at scales 100 to
  400, `Square44x44Logo` at 14 target sizes from 16 to 256 in plated, unplated
  and light-unplated forms, all indexed into one `resources.pri` by MakePri
  (the per-scale split MakePri does by default is turned off, as its
  `resources.scale-N.pri` files are read only from bundles), then packed by
  MakeAppx. The icon is drawn at each size from the shared `internal/appicon`
  (moved out of `tools/storeart`), so the small sizes are not shrunk from the
  1024 px image. Packing was run and MakePri indexed all 69 variants; the
  pinned icon after a reboot has not yet been seen fixed, which needs the
  package installed.

## [0.1.5] - 2026-12-02

Package version 0.1.5.0, released on the Microsoft Store on 2026-12-02. It
carries the 0.1.4 changes below as well.

### Updates

- The app asks the Microsoft Store at start-up whether it has an update, and
  when it does, a notice at the top of the window says a new version is
  available, with **Update** (opens the app's Store page) and **Later**.
  Requested on Discord. The check is the Store's own,
  `StoreContext.GetAppAndOptionalStorePackageUpdatesAsync`, called through
  WinRT with go-ole: no Go library generates the Store's interfaces
  (saltosystems/winrt-go's output does not compile for them; zandercodes/gowinrt
  is GPL-3.0), so the interface IDs and method positions come from the Windows
  SDK 10.0.26100.0 headers. The app waits for the Store's completion callback
  rather than polling. Only the Store-installed package asks; any other copy,
  or a check that fails, shows no notice. Not yet seen to show the notice: that
  needs a Store install with a newer version published.

## [0.1.4] - 2026-12-02

Package version 0.1.4.0, built and tested on 2026-12-02; these changes reached
the Store in 0.1.5.

### Settings

- An **About** panel shows the app's version, read from the version the build
  stamps into the program file. A copy installed from the Microsoft Store gets
  a **Check for updates** button that opens the app's Store page
  (`ms-windows-store://pdp/?ProductId=9P66Q2WN643C`), where the Store offers
  the update; whether this is the Store package is asked of Windows
  (`GetCurrentPackageFullName`). Any other copy says it is not updated
  automatically. Requested on Discord. A notice that pops up by itself when an
  update is out is not in this version.

## [0.1.3] - 2026-12-01

Package version 0.1.3.0, released on the Microsoft Store on 2026-12-01.

### Fetch

- Each known recipe's spell id (`spells`, beside `recipes` in every profession
  row), so an addon can match recipes without translating ids. Blizzard's API
  never gives one: its recipe data has only the name, crafted item and
  reagents (live probe of 38 recipes, 2026-12-01). The app looks the recipe up
  in the game's own SkillLineAbility table, downloaded from wago.tools for WoW
  Forever's newest build once per build and kept in the user's cache folder; a
  recipe the table does not know is left out. If wago.tools cannot be reached,
  the last downloaded table is used, and with none the file is written without
  spells and the summary says why. Requested by Ultimate Profession Master.

### Privacy

- The privacy policy names wago.tools as a second service the app contacts,
  and the cached game data table it keeps.

## [0.1.2] - 2026-12-01

Package version 0.1.2.0, released on the Microsoft Store on 2026-12-01. The
0.1.1.0 Store package was built on 2026-11-28 at 18:21, before the two changes
below, so neither is in 0.1.1. The frontend's 7-day package release-age guard
now uses npm's own `min-release-age` key.

### Fetch

- Individual talents (`spec.talents` and `spec.otherTalents`) for the active
  and second spec: each talent with points in it, as `{ spellId, talentId,
  rank }`. The armory gives one spell id per talent, the same at every rank.
  The character's `updated_at` is when they were fetched. Requested by Dibs, to
  draw a guild member's build on the talent tree.
- Switching between the Dashboard and Settings no longer shifts the page
  sideways: room for the scrollbar is always kept, so a tab tall enough to
  scroll does not narrow the page. Reported on Discord.

## [0.1.1] - 2026-11-28

Package version 0.1.1.0, uploaded to the Store on 2026-11-28. The first Store
submission (2026-11-22) was package 0.1.0.0, and the Store refuses a second
package with the same version, so everything since then shipped as 0.1.1.

The first release: a Windows app that downloads a WoW Forever guild's profession
and spec data from Blizzard's API and writes it into the Ultimate Guild Roster
Helper addon's SavedVariables file.

### Setup

- Setup wizard on first run: Blizzard API client, guilds, SavedVariables
  folders, finish.
- Blizzard API client: the user's own Client ID and Client Secret. The secret
  goes into Windows Credential Manager; **Remember Client ID on this PC** keeps
  the Client ID there too, so it survives a reinstall. **Test** asks Blizzard
  whether it accepts them.
- Guilds are looked up on WoW Forever as they are added, with their member
  count, so a misspelt name is caught at once.
- Folder search finds every account SavedVariables folder under the WoW
  install, shows which game it belongs to and whether the addon is installed,
  and ticks Forever folders with the addon by default.
- Settings tab: change any of the above, plus backup and the addon's login
  report.

### Fetch

- **Fetch now** refuses while WoW is running, then fetches every member's
  profile, professions with known recipes, and spec, at 10 calls a second.
- Talent points per tree (`spec.trees` and `spec.otherTrees`) for the active
  and second spec, in game tree order, with 0 for an empty tree. Forever's
  armory lists only trees with points in them, so the class's tree list is
  fetched once per class per guild to fill in the rest. Requested by Ultimate
  Guild Roster to show talents as 09/37/05.
- Live progress and a **Stop** button. A stopped fetch writes nothing.
- Progress and the summary stay on the Dashboard while the Settings tab is open
  (the Dashboard used to be unmounted, which dropped both mid-fetch).
- Members Blizzard has no data for are listed as skipped, without guessing why,
  in a table of character and level. Failed members get a table of character
  and reason. Requested on Discord.
- **Only fetch members in a level range** (Settings, Options): off by default,
  and both levels are typed in by the user, with no preset numbers. Members
  outside the range are not asked for, and the Dashboard lists them as "not
  fetched: outside your level range", apart from those Blizzard had no data
  for. Data already saved for them is kept. Requested on Discord; it replaces
  a fixed "skip below level 10" rule that dropped low-level members for
  everyone. A Stop is checked before every member, so skipping members cannot
  carry a stopped fetch on to writing the file.
- The skipped list's summary line is clickable-looking (pointer cursor), and
  the "Files written" and "failed" headings have space above them instead of
  sitting flush against the line before.

### Writing the file

- `Ultimate Guild Roster Helper.lua` is written into every chosen folder, in
  the addon's schema 1 contract. The existing file is parsed (never run) and
  characters fetched in the last 30 days are kept; older ones are dropped, as
  Blizzard's API terms require.
- The old file is backed up as `.lua.bak`, the new one is written through a
  temporary file and a rename, and a file that cannot be read is left
  untouched.

### Packaging

- MSIX package for the Microsoft Store, a local test install script that
  installs as an update so settings survive, and an NSIS setup installer.
