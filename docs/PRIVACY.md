# Privacy Policy for Ultimate Guild Roster Helper

Last updated: December 7, 2026

This Privacy Policy explains what information Ultimate Guild Roster Helper
("the App", "we", "our" or "us") handles and how. The App is a free Windows
application that downloads World of Warcraft guild data from Blizzard's API and
writes it into a file for the Ultimate Guild Roster Helper addon on your own
computer.

By using the App, you agree to the practices described in this Privacy Policy.

## 1. Information we collect

We collect nothing. The App has no user accounts, no analytics, no advertising
and no crash reporting, and it never sends any information to us.

## 2. Information the App keeps on your computer

To work, the App stores the following on your computer only:

- **Your Blizzard API client.** The Client ID you enter is saved in the App's
  settings file. If you tick **Remember Client ID on this PC**, it is also saved
  in Windows Credential Manager, so it survives a reinstall. The Client Secret is
  saved in Windows Credential Manager and is never shown again after you save it.
- **Your settings.** The guilds and regions you add, the World of Warcraft
  folders you choose, and your options.
- **Guild data.** For each guild member that Blizzard's API returns: character
  name, level, class, race, item level, last login time, professions, known
  recipes and talent specialization, including the points spent in each talent
  tree and the individual talents chosen, and the game's spell for each known
  recipe (from the game data described in section 4). This is written into the addon's
  SavedVariables file (`Ultimate Guild Roster Helper.lua`) in the World of
  Warcraft folders you choose, with a backup copy (`.lua.bak`) of the previous
  file.

- **Game data.** A copy of World of Warcraft's public recipe-to-spell table,
  downloaded from wago.tools (section 4), kept in the App's cache folder so it
  is downloaded only once per game version. It contains no player data.

Characters that have not been refreshed for 30 days are removed from the file
the next time the App writes it.

## 3. How information is used

The App uses this information only to do its job: to request your guild's data
from Blizzard and to write it into the addon's file. We do not track, analyze,
profile, sell or share any of it.

If you turn on **Fetch automatically when WoW closes**, the App, while it is
open, watches the World of Warcraft folders you chose for the game saving its
files, and checks your computer's list of running programs to see when World
of Warcraft has closed. Both happen on your computer only; nothing about them
is recorded or sent anywhere.

## 4. Third-party services

The App connects to three services.

**Blizzard Entertainment's Battle.net API** (`oauth.battle.net` and
`api.blizzard.com`). When you press **Test**, add a
guild or fetch (with **Fetch now**, or automatically when World of Warcraft
closes, if you turned that on), the App sends your Client ID and Client Secret to
Blizzard to sign in, and then requests the guild roster, the character profiles
and each class's list of talent trees (public game data).
The guild data described in section 2 is what Blizzard returns.

Blizzard's handling of these requests is governed by Blizzard's own Privacy
Policy and API terms. We do not control how Blizzard processes data.

**wago.tools** (`wago.tools`), a public site that publishes World of Warcraft's
game data tables. When it fetches, the App asks wago.tools for the
newest WoW Forever game version and, once per version, downloads the table that
gives each recipe's spell, because Blizzard's API does not provide it. The App
sends wago.tools nothing about you, your client or your guild: only these two
public requests, which, like any web request, reveal your IP address to the
site. wago.tools' handling of requests is governed by its own policies; we do
not control it.

**The Microsoft Store**, through Windows. When the version installed from the
Microsoft Store starts, it asks the Store whether an update is available, so it
can tell you. This is Windows' own update check for the App; the App adds
nothing about you to it. Microsoft's handling of it is governed by Microsoft's
own privacy statement; we do not control it. A copy not installed from the
Store does not ask.

The App also contains a link to Blizzard's developer site, where you create
your API client. That page opens in your own web browser.

The App is not made, endorsed or supported by Blizzard Entertainment. World of
Warcraft and Battle.net are trademarks of Blizzard Entertainment, Inc.

## 5. Data storage, security and removal

Everything listed in section 2 stays on your computer. Keeping your computer and
these files secure is your responsibility.

- **Client Secret:** press **Remove** next to the secret in the App's settings
  to delete it from Windows Credential Manager.
- **Remembered Client ID:** untick **Remember Client ID on this PC** to delete
  it from Windows Credential Manager.
- **Settings:** uninstalling the Microsoft Store version deletes them. With the
  setup installer, they are in `%AppData%\UGRHelperApp`.
- **Game data:** uninstalling the Microsoft Store version deletes it. With the
  setup installer, it is in `%LocalAppData%\UGRHelperApp\wago`.
- **Guild data:** delete `Ultimate Guild Roster Helper.lua` and
  `Ultimate Guild Roster Helper.lua.bak` from your World of Warcraft
  SavedVariables folders. Uninstalling the App does not remove these files.

## 6. Children's privacy

The App is not intended for children under the age of 13. We do not knowingly
collect personal data from anyone, including children.

## 7. Changes to this Privacy Policy

We may update this Privacy Policy from time to time. Any update will carry a
new "Last updated" date. Continued use of the App after changes are posted
constitutes acceptance of the revised policy.

## 8. Contact us

If you have any questions about this Privacy Policy or about the App, contact
us at:

- Email: <pmptastydevelopment@gmail.com>
- Developer name: Pmptasty Development
