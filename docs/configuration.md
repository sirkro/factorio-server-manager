# Configuration and operation

For the Docker image `ghcr.io/sirkro/factorio-server-manager`. The image is built for `linux/amd64`, like the Factorio server itself.

## Data folders

Keep both on a volume or a bind mount, and back up both.

| Path in the container | Contents |
|---|---|
| `/opt/fsm-data` | Users (`sqlite.db`), save backups (`backups/`), the log (`factorio-server-manager.log`), your own translations (`locales/`) and `setup.conf` |
| `/opt/factorio-server` | `servers.json` (the servers and their settings, also for Discord), `instances/<id>/` (saves, mods, config and logs of each server), `versions/` and `downloads/` (Factorio itself, can be downloaded again) |

`fsm-data/setup.conf` must exist, or the container prints `First-time setup required!` and stops. The setup wizard creates it, or you write it yourself as in the [README](../README.md#docker-compose).

`fsm-data/conf.json` is written again at every start of the container, so **changes in it are lost**. Use environment variables instead. The file also holds the key for the login cookies, so everyone has to log in again after a restart. Logins through Cloudflare Access are not affected.

## Environment variables

All of them are optional. Without Docker, the same variables work in the environment that FSM starts in.

| Variable | Default | What it does |
|---|---|---|
| `FSM_SERVER_IP` | `0.0.0.0` | The IP address or hostname that FSM shows as the address of the servers. It does not change what FSM listens on |
| `FSM_GAME_PORT_RANGE` | `34197-34220` | The UDP ports new servers get. Set it to the range you publish, or a new server can get a port nobody can reach |
| `FSM_DISCORD_BOT_TOKEN` | | Turns on [Discord](discord.md). Secret |
| `FSM_CF_ACCESS_TEAM_DOMAIN`, `FSM_CF_ACCESS_AUD` | | [Login through Cloudflare Access](../README.md#login-through-cloudflare-access). Set both |
| `FSM_UPDATE_CHECK` | | `false` stops FSM from asking GitHub for new versions |
| `FSM_DEBUG_SQL` | | `1` writes database queries to the log |

The web interface always listens on port 80 in the container, except with macvlan. Choose another port on the host with `ports:`, for example `"8080:80"`.

## Ports

| Port | Use |
|---|---|
| 80/tcp | Web interface and `/health` |
| 34197 and up, UDP | One per Factorio server. Open them in the firewall, and forward them in the router for players from the internet |
| 40000 and up, TCP | RCON. FSM uses it inside the container, so do not publish it |

FSM needs outbound HTTPS to factorio.com (downloads and mods) and api.github.com (update check), and when you use them also to discord.com, gateway.discord.gg and your Cloudflare Access team domain.

## Security

Every FSM user has full access to all servers. Do not publish the web interface directly to the internet: use a VPN, your local network or [Cloudflare Access](../README.md#login-through-cloudflare-access). Without HTTPS in front, passwords are sent unencrypted.

Keep tokens in an `.env` file next to `docker-compose.yml` or in another secret store, and out of git.

## Updating

| Tag | Moves |
|---|---|
| `latest` | With every release and weekly rebuild |
| `6.12.0` | Only when the same release is rebuilt with newer Debian packages or Go |
| `6.12.0-YYYYMMDD` | Never. One weekly rebuild |

1. Read the [changelog](../CHANGELOG.md), and check that nobody is playing. The update disconnects players.
2. With Docker Compose, change the tag and run `docker compose up -d`. For the same tag, run `docker compose pull` first. If you used the setup wizard, run `docker pull ghcr.io/sirkro/factorio-server-manager:latest` and then `bash /opt/fsm-data/fsm-start.sh`.
3. Look at `/health` and the version in the top left corner of the web interface.

FSM saves and stops the Factorio servers before it exits, if Docker gives it the time (`stop_grace_period: 2m`). Afterwards, only servers with autostart come back by themselves.

**The new version does not show?** The file names are the same in every version, so the browser can keep the old page. Press Ctrl+F5. Cloudflare and other proxies can also keep `bundle.js` for some hours. Then every browser shows the old page: purge `https://<your hostname>/bundle.js` there.

To go back, use the earlier tag. Take a copy of both data folders before a large update.

## Logs

FSM writes to `fsm-data/factorio-server-manager.log`. `docker logs fsm` shows the same from shortly after the start, so look in the file for the first lines. The logs of each Factorio server are under **Logs** in the web interface.
