# Discord

FSM (6.12.0 and newer) can post what happens on a Factorio server to a Discord channel, and show chat from that channel in the game. You choose the channel and the events for each server. No other program is needed.

![The Discord page of a server](../screenshots/07-discord.png)

| Event | Needs | From the start |
|---|---|---|
| Players logging in and out | | On |
| Chat from the game | | Off |
| Server started and stopped | | Off |
| Chat from Discord to the game | Message Content Intent for the bot | Off |
| Deaths, completed research, rocket launches | The mod [open-discord-bridge](https://mods.factorio.com/mod/open-discord-bridge) | Off |
| Events from other mods | The same mod, and a mod that sends events through it | Off |

Nothing is posted before a channel is set.

## Set it up

### 1. Create the bot

1. Open the [Discord Developer Portal](https://discord.com/developers/applications) and choose **New Application**.
2. Under **Bot**, choose **Reset Token** and copy the token. Treat it as a password: anyone who has it controls the bot.
3. Only for chat from Discord to the game: turn on **Message Content Intent** on the same page.
4. Under **OAuth2 > URL Generator**, choose the scope `bot` and the permissions **View Channels** and **Send Messages**. Open the URL and add the bot to your Discord server.
5. If the channel is private, give the bot access to it.

### 2. Give FSM the token

Put the token in `.env` next to `docker-compose.yml`:

```bash
FSM_DISCORD_BOT_TOKEN=<bot token>
```

and pass it on in `docker-compose.yml`:

```yaml
services:
  fsm:
    environment:
      FSM_DISCORD_BOT_TOKEN: ${FSM_DISCORD_BOT_TOKEN}
```

Run `docker compose up -d`. This restarts FSM and disconnects players. If you used the setup wizard, add `-e FSM_DISCORD_BOT_TOKEN=<bot token>` to the `docker run` command in `fsm-start.sh` instead. Running the wizard again removes it.

`fsm-data/factorio-server-manager.log` now contains `Discord support enabled`. This only means that a token is set, not that Discord accepts it.

### 3. Choose what to share

1. In Discord, turn on **Developer Mode** (User Settings > Advanced), right-click the channel and choose **Copy Channel ID**.
2. In FSM, open **Discord** in the menu on the left for the server.
3. Enter the channel ID, choose the events and save.
4. Choose **Send test message**. This is what shows that the token, the channel and the permissions are right.

Changes work at once, without a restart. For deaths, research and rockets, also install the mod open-discord-bridge under **Mods**. The page warns when the mod is missing or disabled:

<img src="../screenshots/08-discord-mod-missing.png" width="425" alt="Warning that the mod is not installed on the server">

## Good to know

* Several servers can share a channel. Their messages then start with the name of the server.
* The bot looks offline unless a server receives chat from Discord. Posting works anyway.
* Names and chat from the game cannot ping anyone on Discord, and chat from Discord cannot run commands in the game.
* Empty the channel field to turn Discord off for one server. Remove the token to turn it off for all.
* The choices are stored in `servers.json` in `/opt/factorio-server`. The token is not stored.
* Linking players with Discord users, and commands in Discord, are not supported.

## Moving from the open-discord-bridge program

The mod and the bridge program have the same name. FSM replaces the program, **not the mod**.

1. Note the channel ID that the bridge uses, for example from `ODB_DISCORD_CHANNEL_ID`.
2. Stop and remove the bridge program. If both run, everything is posted twice.
3. Set `FSM_DISCORD_BOT_TOKEN` to the token the bridge used, and restart FSM. You do not need a new bot.
4. Enter the channel ID in FSM, choose the events and send a test message.

Keep the mod installed: FSM reads the file it writes (`script-output/open-discord-bridge/events.jsonl`). FSM does not need the RCON password that the bridge used.

## Problems

Errors are shown on the Discord page and written to `fsm-data/factorio-server-manager.log`, on lines with `Discord:`.

| What you see | What to do |
|---|---|
| No Discord in the menu | FSM is older than 6.12.0, or the browser or a proxy has [kept the old page](configuration.md#updating) |
| `FSM_DISCORD_BOT_TOKEN is not set for FSM` | The variable does not reach the container. Check with `docker compose config`, and note that it prints the token |
| `Discord does not accept the bot token` | Reset the token in the Developer Portal and use the new one |
| `Discord answered: Missing Access` or `Missing Permissions` | Give the bot View Channels and Send Messages in the channel |
| `Discord answered: Unknown Channel` | The channel ID is wrong. Copy it again |
| `Message Content Intent is not enabled` | Turn it on under Bot in the Developer Portal. FSM tries again by itself |
| No deaths, research or rockets | Install and enable the mod, and restart the Factorio server |
| Everything is posted twice | The old bridge program is still running |
