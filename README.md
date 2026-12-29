# Factorio Server Manager (fork)

Web UI for running several Factorio servers on one machine: Linux (Docker) or Windows (native exe, or Docker Desktop).

Fork of [OpenFactorioServerManager/factorio-server-manager](https://github.com/OpenFactorioServerManager/factorio-server-manager), reworked into a multi-server manager with a mod library, backups and a Windows build. History: [CHANGELOG.md](CHANGELOG.md) and [ROADMAP.md](ROADMAP.md). The original changelog is kept in [CHANGELOG-upstream.md](CHANGELOG-upstream.md).

**Documentation:** [Docker Compose](#docker-compose) · [Configuration, updating and logs](docs/configuration.md) · [Discord](docs/discord.md) · [Cloudflare Access](#login-through-cloudflare-access) · [Health check](#health-check) · [Building from source](DEVELOPMENT.md)

![Servers](screenshots/01-servers.png)

## Features
* Multiple servers, each with its own saves, mods, config and logs
* Mod library with a per-server manifest, Apply preview and Sync from a save (Match save / Add from save)
* Scheduled save backups: retention, pin, rename, restore into any server
* Factorio versions are pinned per server; stab/exp channels change only when you ask
* Watchdog, RCON status, logs, inline server settings
* Health endpoint for monitoring, with the number of running servers
* Discord: logins, chat and other events, chosen per server
* Help tab with a quick start and a danger zone (wipe or delete a server)
* Languages: EN, RU, ZH

![Mod library](screenshots/02-mod-library.png)
![Backups](screenshots/03-backups.png)

| Help tab: quick start and how-to | Russian interface |
|---|---|
| ![Help](screenshots/04-help.png) | ![Russian UI](screenshots/06-ru.png) |

### What this fork adds

It builds on the multi-server version by [joey00797-cell](https://github.com/joey00797-cell/factorio-server-manager), and adds:

* A public Docker image, `ghcr.io/sirkro/factorio-server-manager`, rebuilt every week with security updates
* [Discord](docs/discord.md) without a separate bridge program
* [Login through Cloudflare Access](#login-through-cloudflare-access)
* A [health check](#health-check) for monitoring
* Factorio servers are saved and stopped before the container stops
* Security fixes, see the [changelog](CHANGELOG.md)

## Docker Compose

The shortest way to a setup that is easy to keep and update. You need Docker with Compose on a Linux machine (x86-64).

1. In a new folder, create the data folders and the file that otherwise comes from the setup wizard. FSM does not start without it:

   ```bash
   mkdir -p fsm-data factorio-server
   cat > fsm-data/setup.conf << 'CONF'
   HOST_IP=192.168.1.10
   HTTP_PORT=8080
   UDP_START=34197
   UDP_END=34206
   CONF
   ```

   Use the IP address of your machine. These values are only shown in the startup banner.

2. Create `docker-compose.yml`:

   ```yaml
   services:
     fsm:
       image: ghcr.io/sirkro/factorio-server-manager:6.12.0
       container_name: fsm
       restart: unless-stopped
       stop_grace_period: 2m # time to save and stop the Factorio servers
       environment:
         FSM_SERVER_IP: 192.168.1.10 # the address players connect to
         FSM_GAME_PORT_RANGE: 34197-34206 # the same ports as below
       ports:
         - "8080:80"
         - "34197-34206:34197-34206/udp"
       volumes:
         - ./fsm-data:/opt/fsm-data
         - ./factorio-server:/opt/factorio-server
       healthcheck:
         test: ["CMD", "curl", "-fsS", "http://localhost/health"]
         interval: 30s
         timeout: 5s
         retries: 3
         start_period: 30s
   ```

3. Start it, and read the initial password of the user `admin`:

   ```bash
   docker compose up -d --wait
   sudo cat fsm-data/admin-credentials.txt
   ```

4. Open `http://192.168.1.10:8080`, log in and change the password under Users. This also removes the file.
5. Create a server, choose a Factorio version and start it. Turn on autostart if it should come back after a restart.

Do not publish the web interface to the internet like this. See [security](docs/configuration.md#security), [all settings](docs/configuration.md#environment-variables) and [updating](docs/configuration.md#updating).

## Quick start: Linux (Docker) with the setup wizard

```bash
docker run -it --rm --network host \
  -v /opt/fsm-data:/opt/fsm-data \
  ghcr.io/sirkro/factorio-server-manager:latest
```

`--network host` lets the wizard detect your IP and gateway. It asks about macvlan first (own LAN IP for the container, host IP + 1), then ports, and writes a start script:

```bash
bash /opt/fsm-data/fsm-start.sh
```

The URL is printed on start. The initial password for `admin` is in `/opt/fsm-data/admin-credentials.txt`. Change it after the first login, which also removes the file.

![Linux banner](screenshots/05-linux-banner.png)

## Quick start: Linux without Docker

> The archives without Docker come from the upstream project [joey00797-cell/factorio-server-manager](https://github.com/joey00797-cell/factorio-server-manager). They do not have the Cloudflare Access login and security fixes of this fork.

One line installs the latest release (and updates it later: run it again and it offers the update):

```bash
curl -fsSL https://raw.githubusercontent.com/joey00797-cell/factorio-server-manager/master/install.sh | bash
cd /opt/fsm && ./start.sh
```

To read the script first: `curl -fsSL <url> -o install.sh && less install.sh && bash install.sh`.

The installer needs `curl` and `unzip` (or `python3`). It installs into `/opt/fsm` for root and `~/fsm` otherwise (change with `FSM_DIR=/path`). `start.sh` checks `xz`, `tar` and CA certificates, asks for the web port and display IP on the first launch, and keeps everything (database, backups, servers) next to the script. Updates replace only the binary, `app/` and `start.sh`.

## Quick start: Windows without Docker

> The archives without Docker come from the upstream project [joey00797-cell/factorio-server-manager](https://github.com/joey00797-cell/factorio-server-manager). They do not have the Cloudflare Access login and security fixes of this fork.

1. Download `fsm-windows-*.zip` from [Releases](https://github.com/joey00797-cell/factorio-server-manager/releases) and extract it to a folder you own.
2. Run `start.bat`. On the first launch it prepares Factorio and asks for the web port and display IP.
3. Open the printed URL, log in as `admin` with the printed password, create a server, upload a save.

Preparing Factorio needs the game: the Steam client, a client zip next to `start.bat`, or a folder path you type in. The script takes only `factorio.exe` from it and downloads the matching headless data. Stop all servers before preparing another version. Allow the server UDP port in Windows Firewall.

## Quick start: Windows with Docker Desktop

Run the wizard with your folder mounted (`-v C:\fsm-data:/opt/fsm-data`, without `--network host`), then `docker compose up -d` in that folder. macvlan does not work on Docker Desktop.

## Login through Cloudflare Access

If FSM runs behind a `cloudflared` tunnel with a Cloudflare Access application in front, users who have passed Access are logged in without the FSM login form. Who gets through is configured in the Access policy in the Cloudflare dashboard. FSM then logs them in as the user with the same email. Set these environment variables for the FSM process:

| Variable | Value |
|---|---|
| `FSM_CF_ACCESS_TEAM_DOMAIN` | Your team domain, e.g. `myteam.cloudflareaccess.com` |
| `FSM_CF_ACCESS_AUD` | The Application Audience (AUD) tag of the Access application (Zero Trust > Access controls > Applications > your app) |

* Docker: add them as `-e NAME=value` lines to the `docker run` command in `/opt/fsm-data/fsm-start.sh`, or under `environment:` in `docker-compose.yml`. Running the setup wizard again rewrites those files. For a complete stack, see [below](#docker-compose-stack-with-cloudflared).
* Linux and Windows without Docker: set them in the environment `start.sh` or `start.bat` runs in, or use `cf_access_team_domain` and `cf_access_aud` in `conf.json`.

Register the emails under Users in FSM: the pencil next to the email changes it, and new users get one when they are created. Upper and lower case do not matter, and an email can only belong to one user.

* **First time:** as long as no user has an email, the login form still works behind Access. Log in as `admin`, set your own email, and you are logged in through Access from then on.
* **No match:** someone who has passed Access but has no user with that email gets an "Access denied" page, and cannot use the login form either. An existing login from the form stays valid until it ends.
* **Without Access:** requests that do not come through Access, for example on the local network, still get the login form.
* **Locked out:** remove the two variables and restart FSM to get the login form back.

FSM checks the signature, issuer, audience and expiry of the token on every request, so it needs outbound HTTPS to your team domain. Logging out also ends the Access session. Every FSM user has full access.

### Docker Compose stack with cloudflared

FSM and `cloudflared` run in the same stack. The web UI is only reachable through the tunnel, so it has no published port. The game itself uses UDP, which the tunnel does not carry: players connect directly to your public IP, so forward the UDP ports in your router.

1. In Cloudflare, create a tunnel (Networking > Tunnels) and copy the token from the install command it shows. Under the tunnel's routes, add a published application with your hostname and the service URL `http://fsm:80`.
2. Create an Access application (self-hosted) for the same hostname, with a policy that lists the emails to let in. Copy its AUD tag. In the cookie settings of the application, set SameSite to `Lax` and turn on HTTP Only.
3. In a new folder, create the file that otherwise comes from the setup wizard. FSM does not start without it:

   ```bash
   mkdir -p fsm-data factorio-server
   cat > fsm-data/setup.conf << 'CONF'
   HOST_IP=203.0.113.10
   HTTP_PORT=80
   UDP_START=34197
   UDP_END=34206
   CONF
   ```

   `HOST_IP` is only shown in the startup banner. Keep `HTTP_PORT=80`.

4. Create `.env` next to the compose file and keep it out of git, since the tunnel token is a secret:

   ```bash
   TUNNEL_TOKEN=<tunnel token>
   FSM_SERVER_IP=<public IP or hostname players connect to>
   FSM_CF_ACCESS_TEAM_DOMAIN=myteam.cloudflareaccess.com
   FSM_CF_ACCESS_AUD=<AUD tag>
   ```

5. Create `docker-compose.yml`:

   ```yaml
   services:
     fsm:
       image: ghcr.io/sirkro/factorio-server-manager:6.12.0
       restart: unless-stopped
       stop_grace_period: 2m
       environment:
         FSM_SERVER_IP: ${FSM_SERVER_IP}
         FSM_GAME_PORT_RANGE: 34197-34206
         FSM_CF_ACCESS_TEAM_DOMAIN: ${FSM_CF_ACCESS_TEAM_DOMAIN}
         FSM_CF_ACCESS_AUD: ${FSM_CF_ACCESS_AUD}
       ports:
         - "34197-34206:34197-34206/udp"
       volumes:
         - ./fsm-data:/opt/fsm-data
         - ./factorio-server:/opt/factorio-server

     cloudflared:
       image: cloudflare/cloudflared:2026.12.2
       restart: unless-stopped
       command: tunnel --no-autoupdate run
       environment:
         TUNNEL_TOKEN: ${TUNNEL_TOKEN}
       depends_on:
         - fsm
   ```

6. Start it with `docker compose up -d` and open the hostname. `docker compose logs fsm` should show `Cloudflare Access login enabled for ...`. The initial password for the `admin` user is in `fsm-data/admin-credentials.txt`, not in the log. Log in with it and set your email under Users, see above.

Back up both folders: `fsm-data` holds the users and save backups, `factorio-server` the servers with their saves and mods. Stopping, restarting or updating the `fsm` container saves and stops the running Factorio servers first, and only those with autostart come back. Docker kills them after 10 seconds unless `stop_grace_period` (or `docker stop -t`) gives them more time, so keep it higher than the time your largest map needs to save.

Every Tuesday the latest release is built again with the newest Debian packages and Go. When something changed, the image replaces `latest` and its version tag, and also gets a tag with the date, such as `6.12.0-20270105`. Use one of those to go back to an earlier build.

## Discord

FSM can post logins, chat, server start and stop, deaths, research and rockets to a Discord channel, and show chat from that channel in the game.

![Discord settings](screenshots/07-discord.png)

In short:

1. Create a bot in the [Discord Developer Portal](https://discord.com/developers/applications) and invite it to your Discord server with the permissions View Channels and Send Messages.
2. Set its token in the environment variable `FSM_DISCORD_BOT_TOKEN` for the FSM process, and restart FSM.
3. Open **Discord** for a server in FSM, enter the channel ID, choose what to share, save, and send a test message.

Deaths, research and rockets need the mod [open-discord-bridge](https://mods.factorio.com/mod/open-discord-bridge) on the Factorio server, but not the bridge program that belongs to it. See [docs/discord.md](docs/discord.md) for every step, moving from the bridge program, and what to do when nothing is posted.

## Health check

`GET /health` needs no login and shows how many of the servers are running:

```json
{"status":"ok","servers":"1/2","running":1,"total":2}
```

It answers `200` as long as FSM itself works. Stopped servers do not change that, since they may be stopped on purpose. To be warned about them, compare `running` with the number you expect.

In Docker Compose:

```yaml
healthcheck:
  test: ["CMD", "curl", "-fsS", "http://localhost/health"]
  interval: 30s
  timeout: 5s
  retries: 3
  start_period: 30s
```

With macvlan and another `HTTP_PORT` than 80, add the port to the URL.

## Building from source
See [DEVELOPMENT.md](DEVELOPMENT.md).

## Contributing
1. Fork it, use `master` as the base branch
2. Create a feature branch, commit, push
3. Add a line to CHANGELOG.md
4. Open a pull request against `master`

## Credits
* Original project: **Mitch Roote**, [knoxfighter](https://github.com/knoxfighter), [Jannaahs](https://github.com/jannaahs) and [all contributors](https://github.com/OpenFactorioServerManager/factorio-server-manager/graphs/contributors)
* Multi-server work: thanks to @TheCoolestPaul
* **mickael9** for reverse engineering the Factorio save format: https://forums.factorio.com/viewtopic.php?f=5&t=8568

Not affiliated with Factorio or Wube Software.

## License
MIT, see [LICENSE.md](LICENSE.md).
