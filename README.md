# Factorio Server Manager (fork)

Web UI for running several Factorio servers on one machine: Linux (Docker) or Windows (native exe, or Docker Desktop).

Fork of [OpenFactorioServerManager/factorio-server-manager](https://github.com/OpenFactorioServerManager/factorio-server-manager), reworked into a multi-server manager with a mod library, backups and a Windows build. History: [CHANGELOG.md](CHANGELOG.md) and [ROADMAP.md](ROADMAP.md). The original changelog is kept in [CHANGELOG-upstream.md](CHANGELOG-upstream.md).

![Servers](screenshots/01-servers.png)

## Features
* Multiple servers, each with its own saves, mods, config and logs
* Mod library with a per-server manifest, Apply preview and Sync from a save (Match save / Add from save)
* Scheduled save backups: retention, pin, rename, restore into any server
* Factorio versions are pinned per server; stab/exp channels change only when you ask
* Watchdog, RCON status, logs, inline server settings
* Help tab with a quick start and a danger zone (wipe or delete a server)
* Languages: EN, RU

![Mod library](screenshots/02-mod-library.png)
![Backups](screenshots/03-backups.png)

| Help tab: quick start and how-to | Russian interface |
|---|---|
| ![Help](screenshots/04-help.png) | ![Russian UI](screenshots/06-ru.png) |

## Quick start: Linux (Docker)

```bash
docker run -it --rm --network host \
  -v /opt/fsm-data:/opt/fsm-data \
  ghcr.io/joey00797-cell/fsm:latest
```

`--network host` lets the wizard detect your IP and gateway. It asks about macvlan first (own LAN IP for the container, host IP + 1), then ports, and writes a start script:

```bash
bash /opt/fsm-data/fsm-start.sh
```

The URL and the initial admin password are printed on start. Change the password after the first login.

![Linux banner](screenshots/05-linux-banner.png)

## Quick start: Linux without Docker

One line installs the latest release (and updates it later: run it again and it offers the update):

```bash
curl -fsSL https://raw.githubusercontent.com/joey00797-cell/factorio-server-manager/master/install.sh | bash
cd /opt/fsm && ./start.sh
```

To read the script first: `curl -fsSL <url> -o install.sh && less install.sh && bash install.sh`.

The installer needs `curl` and `unzip` (or `python3`). It installs into `/opt/fsm` for root and `~/fsm` otherwise (change with `FSM_DIR=/path`). `start.sh` checks `xz`, `tar` and CA certificates, asks for the web port and display IP on the first launch, and keeps everything (database, backups, servers) next to the script. Updates replace only the binary, `app/` and `start.sh`.

## Quick start: Windows without Docker

1. Download `fsm-windows-*.zip` from [Releases](https://github.com/joey00797-cell/factorio-server-manager/releases) and extract it to a folder you own.
2. Run `start.bat`. On the first launch it prepares Factorio and asks for the web port and display IP.
3. Open the printed URL, log in as `admin` with the printed password, create a server, upload a save.

Preparing Factorio needs the game: the Steam client, a client zip next to `start.bat`, or a folder path you type in. The script takes only `factorio.exe` from it and downloads the matching headless data. Stop all servers before preparing another version. Allow the server UDP port in Windows Firewall.

## Quick start: Windows with Docker Desktop

Run the wizard with your folder mounted (`-v C:\fsm-data:/opt/fsm-data`, without `--network host`), then `docker compose up -d` in that folder. macvlan does not work on Docker Desktop.

## Login through Cloudflare Access

If FSM runs behind a `cloudflared` tunnel with a Cloudflare Access application in front, admins who have passed Access are logged in without the FSM login form. Set these environment variables for the FSM process:

| Variable | Value |
|---|---|
| `FSM_CF_ACCESS_TEAM_DOMAIN` | Your team domain, e.g. `myteam.cloudflareaccess.com` |
| `FSM_CF_ACCESS_AUD` | The Application Audience (AUD) tag of the Access application (Zero Trust > Access controls > Applications > your app) |
| `FSM_CF_ACCESS_ADMINS` | Comma separated emails to log in as admin, or `*` for everyone the Access policy lets through |

* Docker: add them as `-e NAME=value` lines to the `docker run` command in `/opt/fsm-data/fsm-start.sh`, or under `environment:` in `docker-compose.yml`. Running the setup wizard again rewrites those files.
* Linux and Windows without Docker: set them in the environment `start.sh` or `start.bat` runs in, or use `cf_access_team_domain`, `cf_access_aud` and `cf_access_admins` in `conf.json`.

FSM checks the signature, issuer, audience and expiry of the token on every request, so it needs outbound HTTPS to your team domain. Everyone else, and requests that do not come through Access, still get the login form. Logging out also ends the Access session. Access admins have no FSM password and are not listed under Users.

## Building from source
See [DEVELOPMENT.md](DEVELOPMENT.md).

## Contributing
1. Fork it, use `develop` as the base branch
2. Create a feature branch, commit, push
3. Add a line to CHANGELOG.md and ROADMAP.md
4. Open a pull request against `develop`

## Credits
* Original project: **Mitch Roote**, [knoxfighter](https://github.com/knoxfighter), [Jannaahs](https://github.com/jannaahs) and [all contributors](https://github.com/OpenFactorioServerManager/factorio-server-manager/graphs/contributors)
* Multi-server work: thanks to @TheCoolestPaul
* **mickael9** for reverse engineering the Factorio save format: https://forums.factorio.com/viewtopic.php?f=5&t=8568

Not affiliated with Factorio or Wube Software.

## License
MIT, see [LICENSE.md](LICENSE.md).
