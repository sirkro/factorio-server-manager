# Changelog

Changes of this fork. History of the original project: [CHANGELOG-upstream.md](CHANGELOG-upstream.md). Detailed items: [ROADMAP.md](ROADMAP.md).

## [6.12.0] - 2026-12-29
### Added
- Discord: every server can post players logging in and out, chat, and start and stop to a channel, and show chat from Discord in the game. Choose what to share on the new Discord page of the server. Deaths, research, rockets and events from other mods need the mod `open-discord-bridge`, but not its separate bridge program. Set the bot token in `FSM_DISCORD_BOT_TOKEN`, see [docs/discord.md](docs/discord.md)

## [6.10.1] - 2026-12-26
### Fixed
- Docker: Factorio servers save and stop before the container does. Until now every update or restart of the container killed them, and what happened since the last autosave was lost. Set `stop_grace_period: 2m` for an existing container, or Docker still kills them after 10 seconds
### Security
- Docker: Debian 13 instead of 12, and the image is rebuilt every week with current packages
- New versions of the Go and frontend packages with known vulnerabilities
### Changed
- Building from source needs Go 1.26 or newer
### Removed
- `docker/Dockerfile` and its compose files, which installed version 0.10.1 of the original project

## [6.10.0] - 2026-12-22
### Added
- `GET /health` for monitoring, without login: answers `200` when FSM works and shows how many servers are running, e.g. `"servers":"1/2"`. Stopped servers do not make FSM unhealthy

## [6.9.3] - 2026-12-22
### Fixed
- "Restart pending" stayed on a server after it was restarted, and also after FSM itself was restarted

## [6.9.2] - 2026-12-22
### Changed
- Docker: the setup wizard, the update check and the update steps use this fork (`ghcr.io/sirkro/factorio-server-manager`) instead of `joey00797-cell`. Installs without Docker still get their updates from upstream

## [6.9.1] - 2026-12-22
### Security
- Changes requested by other websites are rejected, and the UI cannot be shown inside another page. Deleting and creating saves, stop, kill and both logouts are now `POST` instead of `GET`
- The initial admin password, the RCON password, `password`, `game_password` and `token` from the server settings, and the mod portal token no longer end up in the log. The initial admin password is in `admin-credentials.txt` in the data folder, which is removed when the password is changed
- Mod downloads only go to mods.factorio.com, so the mod portal token cannot be sent elsewhere
- Names of backups, mod files and mod packs cannot point outside their folder
- The user list no longer contains password hashes
- At most 10 failed logins per minute and address, and a limit on the size of requests
- Session cookie: `HttpOnly`, `SameSite=Lax`, and `Secure` when opened over HTTPS
- axios 1.22.0

### Fixed
- An unexpected websocket message, or a console command without RCON, crashed FSM

## [6.9.0] - 2026-12-22
### Changed
- Login through Cloudflare Access: the email from Access is matched with the email of an FSM user. Without a match an "Access denied" page is shown. `FSM_CF_ACCESS_ADMINS` from 6.8.0 is gone

### Added
- Users: the email of an existing user can be changed. An email can only belong to one user

## [6.8.0] - 2026-12-22
### Added
- Login through Cloudflare Access: admins behind a `cloudflared` tunnel skip the FSM login form (`FSM_CF_ACCESS_TEAM_DOMAIN`, `FSM_CF_ACCESS_AUD`, `FSM_CF_ACCESS_ADMINS`, see README)
- Docker image on ghcr.io: pushing a version tag (`v6.8.0`) builds and publishes it

## [6.7.4] - 2026-11-06
### Added
- Version indicator in the header: installed version, "Update available" badge, release notes and update steps for Docker, Linux and Windows installs (`FSM_UPDATE_CHECK=false` turns the check off)
- Releases: `tools/release.sh` builds the archives and publishes a GitHub release with `SHA256SUMS`
- `install.sh` verifies the archive checksum, supports `FSM_DIR`, `FSM_VERSION` and `FSM_YES`, and keeps the installed version in `.fsm-version`

### Fixed
- Several FSM instances on one host (different ports) no longer log each other out: the session cookie name now includes the port (port 80 keeps the old name)

## [6.7.3] - 2026-11-05
### Fixed
- Dark theme contrast: server header badges, server card labels, disabled role field; empty email shows "—" (#15)
- Interface strings that ignored the language files (#13): server settings labels and comments, mod-settings note, Factorio version badge, Sign In, Sync menu, bulk mod buttons, presets and saves, dialogs
- Apply preview warnings and sync errors are now built from codes, so they follow the selected language

### Added
- `tools/check-i18n.py`: compares locale keys, finds keys missing in locales and hard-coded English text
- Missing Russian strings filled in (Sign In, language name, visibility, presets)

## [6.7.2] - 2026-10-30
### Added
- Mods: Enable all / Disable all / Remove all (from server or from library)
- Progress bars for portal downloads and dependency sync
- Version dialog: Esc closes it, shows why a version is incompatible
- Chinese translation

### Fixed
- Mod dependency parsing: `!`, `?`, `(?)`, `~`, `+` and `base >= x`; mods are chosen by the server's Factorio version
- Duplicate mod versions left in the manifest after a version switch
- Server crash on a broken mod zip (`log.Fatal` replaced by a skip and a log line)
- Blank page when deleting a Factorio version that is in use
- Docker: the container exits with the real FSM exit code

## [6.7.1] - 2026-10-28
### Added
- Native Linux install without Docker: one-line installer/updater (`install.sh`) and `start.sh` (dependency check, first-run setup, port check, update hint)

## [6.7.0] - 2026-10-27
First master release of the fork.

### Added
- Windows build without Docker: `start.bat` / `start.ps1`, `prepare-factorio` (Steam client, client zip or manual path), ready banner with the initial admin password
- Docker setup helper: macvlan question first, host IP/interface/gateway autodetection (`--network host`), docker-compose for Docker Desktop
- Server Factorio version is pinned; stab/exp resolve only on an explicit change
- Help tab: quick start, how-to, danger zone (wipe / delete server, optional backups wipe)
- Sync modes Match save / Add from save
- Translations EN/RU for saves, mods, presets, servers

### Fixed
- Duplicate mod versions in mod-list.json and the permanent Apply diff
- Web port other than 80 in the Docker helper
- F5 white page on nested routes
- "broken pipe" and "record not found" noise in logs

### Changed
- Removed unreachable legacy code

## [6.3 - 6.6]
Multi-server, mod library, save backups, watchdog, version management. See [ROADMAP.md](ROADMAP.md).
