package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
)

// gamePrefix marks chat that came from Discord. Factorio logs it like all
// other chat, and it must not go back to Discord.
const gamePrefix = "[color=#5865F2][Discord][/color] "

// Anchored, so a player cannot write a chat message that looks like an event.
var logLine = regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d \[(JOIN|LEAVE|CHAT)\] (.+)$`)

// logMessage turns a line of the Factorio log into a message, or "" when the
// line is nothing for Discord. online is kept up to date for every line.
func logMessage(line string, settings factorio.DiscordSettings, online map[string]bool) string {
	match := logLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
	if match == nil {
		return ""
	}
	text := match[2]
	switch match[1] {
	case "JOIN":
		player, ok := strings.CutSuffix(text, " joined the game")
		if !ok {
			return ""
		}
		online[player] = true
		if settings.Joins {
			return fmt.Sprintf(":inbox_tray: **%s** joined the game (%d online)", escape(player), len(online))
		}
	case "LEAVE":
		player, _, ok := strings.Cut(text, " left the game")
		if !ok {
			return ""
		}
		delete(online, player)
		if settings.Joins {
			return fmt.Sprintf(":outbox_tray: **%s** left the game (%d online)", escape(player), len(online))
		}
	case "CHAT":
		player, message, ok := strings.Cut(text, ": ")
		if !ok || !settings.ChatToDiscord {
			return ""
		}
		if player == "<server>" {
			if strings.HasPrefix(message, gamePrefix) {
				return ""
			}
			player = "Server"
		}
		return fmt.Sprintf("**%s**: %s", escape(player), message)
	}
	return ""
}

// modEvent is a line in the file that the mod open-discord-bridge writes.
type modEvent struct {
	Event string                 `json:"event"`
	Data  map[string]interface{} `json:"data"`
}

func modMessage(line []byte, settings factorio.DiscordSettings) string {
	var event modEvent
	if err := json.Unmarshal(line, &event); err != nil {
		return ""
	}
	value := func(key string) string {
		switch v := event.Data[key].(type) {
		case nil:
			return ""
		case float64:
			return fmt.Sprintf("%.0f", v)
		default:
			return fmt.Sprint(v)
		}
	}

	switch event.Event {
	case "vanilla.player_died":
		if !settings.Deaths {
			return ""
		}
		if cause := value("cause"); cause != "" {
			return fmt.Sprintf(":skull: **%s** was killed by %s", escape(value("player")), escape(cause))
		}
		return fmt.Sprintf(":skull: **%s** died", escape(value("player")))
	case "vanilla.research_finished":
		if !settings.Research {
			return ""
		}
		return fmt.Sprintf(":microscope: Research complete: **%s**", escape(value("tech_name")))
	case "vanilla.rocket_launched":
		if !settings.Rockets {
			return ""
		}
		return fmt.Sprintf(":rocket: Rocket launched (total: %s)", value("flight_count"))
	}

	// chat, joins and leaves come from the log, which works without the mod
	if !settings.ModEvents || strings.HasPrefix(event.Event, "vanilla.") || strings.HasPrefix(event.Event, "odb.") {
		return ""
	}
	text := value("text")
	if text == "" {
		return ""
	}
	if label := value("label"); label != "" {
		return label + " " + text
	}
	return text
}

var markdown = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`)

func escape(name string) string {
	return markdown.Replace(name)
}

// modFile follows the event file of one server.
type modFile struct {
	path   string
	offset int64
	rest   []byte // a line that is not complete yet
}

func newModFile(server *factorio.Server) *modFile {
	return &modFile{path: filepath.Join(server.Paths.Root, "script-output", "open-discord-bridge", "events.jsonl")}
}

// skipOld ignores what an earlier run of the server left behind. The mod
// empties the file itself at its first event.
func (f *modFile) skipOld() {
	if err := os.Remove(f.path); err == nil || os.IsNotExist(err) {
		return
	}
	if info, err := os.Stat(f.path); err == nil {
		f.offset = info.Size()
	}
}

// read returns the complete lines written since the last call.
func (f *modFile) read() [][]byte {
	file, err := os.Open(f.path)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil
	}
	if info.Size() < f.offset {
		f.offset, f.rest = 0, nil
	}
	if info.Size() == f.offset {
		return nil
	}
	data, err := io.ReadAll(io.NewSectionReader(file, f.offset, info.Size()-f.offset))
	if err != nil {
		return nil
	}
	f.offset += int64(len(data))
	lines := bytes.Split(append(f.rest, data...), []byte("\n"))
	f.rest = append([]byte(nil), lines[len(lines)-1]...)
	return lines[:len(lines)-1]
}
