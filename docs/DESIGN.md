# Ultimate Guild Roster Helper App - Design

Status: draft, 2026-11-20. Stack decided: **Go + Wails v3**.

## What it does

1. The user signs the app in to the Blizzard API with their own client, sets up
   one or more guilds, and picks one or more SavedVariables folders.
2. **Fetch** pulls every guild's roster, then every member's professions.
3. The app writes `Ultimate Guild Roster Helper.lua` into each chosen folder.
   WoW loads it as `UGRHelperDB` on the next launch, and Ultimate Guild Roster
   (and any other addon) reads it from there.

## Screens

The UI follows Calendar Helper: a first-run wizard, then two tabs.

### First-run wizard

Shown when there is no working configuration. Each step can be revisited from
Settings.

1. **Blizzard API client.** Explains that the user needs their own free client,
   with a button that opens `https://develop.battle.net/access/clients`. The
   user pastes the client ID and secret. **Test** fetches a token and reports
   success or the exact error.
2. **Guilds.** Region (US/EU/KR/TW), guild name. **Look Up** turns the name
   into a slug, fetches the roster and shows the member count. More than one
   guild can be added.
3. **SavedVariables folders.** See _Folder discovery_ below.
4. **Finish** saves and offers a first fetch.

### Dashboard tab

- **Fetch now** button, with live progress: guild N of M, member N of M, errors
  so far.
- Per guild: last fetch time, members found, members with profession data,
  members skipped because the API has no data for them, listed by name and
  roster level. The app gives no reason: low level, opted out and other causes
  all look the same (a 404), so it does not guess.
- Per folder: last write time and result.
- A warning banner while WoW is running (see _Writing the file_).

### Settings tab

- Blizzard client (ID, secret, Test).
- Guild list: add, remove, re-check.
- Folder list: add found, browse, remove.
- Options: back up before writing (on by default), turn on the addon's debug
  login report (`UGRHelperDB.debug`).

## Blizzard API

Blizzard documents none of this for Forever. The three calls below were
**verified against the real API** on 2026-11-20 (US, guild Nameless) by
`internal/blizzard/live_test.go`; trimmed copies of the replies are in
`internal/blizzard/testdata/`, and `forever.go` decodes them.

| Need | Endpoint |
| --- | --- |
| Token | `POST https://oauth.battle.net/token` (client credentials) |
| Guild members | `/data/wow/guild/{guild-slug}/roster` |
| Profile | `/profile/wow/character/{slug}` |
| Professions | `/profile/wow/character/{slug}/professions` |

All data calls take `namespace=profile-forever-{region}`.

- Forever has **no realms**. Each roster member carries `name` (first name),
  `surname` and `slug` (`araglas-swiftstrider`); the slug is the character's
  path. `name_search` spells the full name with a space.
- The roster also gives level, class id, race id and guild `rank`.
- The profile gives class and race names in English, `average_item_level` and
  `last_login_timestamp` (milliseconds).
- Professions come as `primaries` and `secondaries`. `profession.id` is the
  skill line id (165 Leatherworking, 185 Cooking...), the same ids as the
  addon's contract. Each has one `tiers` entry with `skill_points`,
  `max_skill_points` and `known_recipes` (the API's recipe ids, not spell ids).
- `/profile/wow/character/{slug}/specializations` (verified the same day)
  answers in the classic shape: one `specialization_groups` entry per talent
  loadout, `is_active` on the one in use, each with talent trees and their
  `spent_points`. The app takes the tree with the most points in each loadout
  as its spec: the active one is `spec.active`, the other `spec.other`.
- Talent trees (live probe `TestLiveTalents`, 2026-11-24, Nameless US, every
  class): a loadout lists **only the trees it has points in**, in the game's
  tree order; a tree with no points is left out (a level 37 warrior listed
  Protection alone). `/data/wow/playable-class/{id}` in the
  `static-forever-{region}` namespace lists all of a class's trees in that
  same order (Holy, Protection, Retribution for a paladin). The app fetches it
  once per class per guild and writes each loadout's points in all three trees,
  0 for the missing ones, as `spec.trees` and `spec.otherTrees`. Without the
  class list it writes the armory's trees as listed.
- Some members' profiles answer 404. The first real fetch (2026-11-21,
  Nameless US) skipped 45 of 280. Why is not known: community reports blame
  low level, but opting out and other causes give the same answer.
- Not verified yet: the EU region.
- Each member costs up to three calls (profile, professions,
  specializations), plus one class-list call per class per guild; the app
  stays at 10 calls a second.
- The live probe `TestLiveLevels` (2026-11-26, Nameless US, 306 members)
  found no profile for any of the 47 below level 10, and profiles for all but
  3 of the 259 at 10 and up. The app still asks for every member by default:
  a member's data may already be in Ultimate Guild Roster from another source,
  and leaving a level out is the user's choice, never the app's (operator,
  2026-11-28). The opt-in setting **Only fetch members in a level range**
  (`level_limit`, `min_level`, `max_level` in config.json; `fetch.Levels`)
  costs no calls for members outside the range and lists them as out of range.
- Profiles only update when the character logs out, so data can be hours old.
- Rate limit: 36,000 calls per hour per developer (API Terms section 2.17).
  Each member costs up to three calls.

### Credentials

API Terms section 2.12 forbids sharing the client secret, so the app cannot
ship one. Each user brings their own client, the same way Calendar Helper users
bring their own Discord bot token. The secret is stored in the OS credential
store (Windows Credential Manager, Linux Secret Service), never in the config
file.

## Folder discovery

The addon file lives at
`<WoW>\<game folder>\WTF\Account\<ACCOUNT>\SavedVariables\`.

- **WoW roots searched:** the default install folder, plus any root the user
  browses to. On Linux, the user browses into their Wine/Lutris/Proton prefix.
- **Under each root:** every `_<name>_` game folder, every account under
  `WTF\Account`, skipping the `SavedVariables` folder that sits beside the
  account folders.
- **Shown per folder:** game folder, account, and whether the addon is
  installed in that game folder (`Interface\AddOns\Ultimate Guild Roster
  Helper`). Forever folders that have the addon are ticked by default. Others
  are listed unticked, because the data only comes from Forever.

## Writing the file

- **WoW must be closed.** WoW reads SavedVariables only at launch and overwrites
  the file on logout or `/reload`, so a write made while the game runs is lost.
  The app checks for a running WoW process before writing and refuses with a
  clear message.
- **Read back first** by parsing the file (gopher-lua's parser), never running
  it: only assignments of literal values and tables are accepted, so a damaged
  or hostile file cannot loop or call anything, and no time limit is needed.
  WoW's own logout layout (comments, `[1] =` keys) reads back too. Characters
  the app does not refresh this run are kept. If the existing file can't be
  read, nothing is written and the app says so (Calendar Helper's rule).
- **Stop** ends a fetch and writes nothing, so a half-fetched guild never
  replaces good data.
- **Back up**, then write to a temporary file and rename it over the original,
  so a crash never leaves half a file.
- **30-day limit:** API Terms section 2.18 caps stored data at 30 days. Entries
  older than that are dropped on each write.

## Data format

**The addon owns the format.** The app writes exactly what the addon's
contract says: `docs/DATA_CONTRACT.md` in the Ultimate Guild Roster Helper
addon (schema 1, pinned by its `Tests/api_spec.lua`). UGR reads the data
through the addon's `UGRHelper.API`, never `UGRHelperDB` directly. In short:

- `metadata`: `source`, `schema` (1), `exported_at` (unix seconds), `region`.
- `characters`: one entry per character, with `name`, `level`, `class`
  (upper-case English token), `race`, `itemLevel`, `lastLogin` (seconds),
  `updated_at`, `professions` (rows of `profId`, `name`, `skillRank`,
  `skillMax`) and `spec`. Every field is optional.
- `spec.trees` and `spec.otherTrees` (requested by Ultimate Guild Roster on
  inbox thread `3c36c252`, 2026-11-24, for showing talents as 09/37/05): the
  active and second loadout's trees in game order, each `{ name, points }`,
  with `points` written even when 0. Left out when unknown. The addon's
  contract gets the same fields through its own request from UGR.
- `spec.talents` and `spec.otherTalents` (requested by Dibs on inbox thread
  `f8e3031f`, 2026-11-30, to draw a member's build on the talent tree): each
  talent with points in it, as `{ spellId, talentId, rank }`. The armory gives
  one spell id per talent, the same at every rank (Careful Aim is 1223984 at
  rank 2 and at rank 5 in the live probe), and lists no talent at rank 0.
  The character's `updated_at` is the fetch time Dibs uses; a refreshed
  character's whole record is replaced, so it always dates these talents.
  Classic Era is not covered: the app fetches WoW Forever only.

Agreed with the addon on inbox thread `2d37367f` (2026-11-20), pending its
answer:

- **Forever key has no realm.** The contract's key is `Name-NormalizedRealm`,
  but Forever has no realms. UGR identifies members through LibGuildRoster,
  whose Forever key is first name + `lib:SurnameSeparator()` + surname
  (`GuildRoster/LibGuildRoster-1.0.lua:1549-1573`). So the app writes
  `"Psyence Spiritbound"` and leaves `realm` out.
- **The separator is unverified.** `SurnameSeparator()` reads the game's
  `Constants.CharacterNameSeparatorConsts.CHARACTERNAME_SURNAME_SEPARATOR` and
  falls back to `" "`. The game sets that value itself, outside the Lua source.
  `/dump Constants.CharacterNameSeparatorConsts` in game on Forever settles it.
- **Recipes** (proposed): an optional `recipes` array of recipe ids on each
  profession row, if the API returns them.

Still unverified: how the roster and profile APIs spell the name on Forever,
and whether the profile summary and specializations endpoints work there. The
API probe answers both.

## Go packages

Library first: each choice is checked for maintenance and licence when that
part is built, and recorded here.

| Job | Candidate |
| --- | --- |
| UI | Wails v3, pinned to one tag |
| OAuth token | `golang.org/x/oauth2/clientcredentials` |
| Rate limit | `golang.org/x/time/rate` |
| Lua read-back | `github.com/yuin/gopher-lua` |
| Lua write | to check: a maintained Lua-table serializer |
| Secret storage | `github.com/zalando/go-keyring` |
| WoW process check | `github.com/shirou/gopsutil` |
| Atomic write | to check (Windows rename semantics) |
| Logging | `log/slog` (standard library) |

## Packaging

- Windows: `wails3 package GOOS=windows FORMAT=msix`, submitted to the
  Microsoft Store (the Store re-signs it). The manifest declares
  `runFullTrust` so the app can write into the WoW folder.
- Linux: Wails' Linux packages (needs GTK4 and WebKitGTK 6.0).

## Not in the first version

- Scheduled fetches in the background. Fetch is manual.
- Characters outside a configured guild.
- Other game versions: only Forever has the profession endpoint.
