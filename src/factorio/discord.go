package factorio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// DiscordSettings says what one server shares with Discord. An empty channel
// turns Discord off for the server.
type DiscordSettings struct {
	ChannelID     string `json:"channel_id"`
	Joins         bool   `json:"joins"`
	ChatToDiscord bool   `json:"chat_to_discord"`
	ChatToGame    bool   `json:"chat_to_game"`
	ServerStatus  bool   `json:"server_status"`
	// Factorio does not log these. They need the mod open-discord-bridge.
	Deaths    bool `json:"deaths"`
	Research  bool `json:"research"`
	Rockets   bool `json:"rockets"`
	ModEvents bool `json:"mod_events"`
}

func defaultDiscordSettings() DiscordSettings {
	return DiscordSettings{Joins: true}
}

// ServerObserver is told what happens on the Factorio servers. It is called
// from the goroutines that run them, so it must not wait for anything.
type ServerObserver interface {
	ServerRunning(server *Server, running bool)
	ServerLog(server *Server, line string)
}

var observer atomic.Pointer[ServerObserver]

func SetServerObserver(o ServerObserver) {
	observer.Store(&o)
}

func notifyRunning(server *Server, running bool) {
	if o := observer.Load(); o != nil {
		(*o).ServerRunning(server, running)
	}
}

func notifyLog(server *Server, line string) {
	if o := observer.Load(); o != nil {
		(*o).ServerLog(server, line)
	}
}

func (m *ServerManager) DiscordSettings(id string) DiscordSettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, record := range m.catalog.Servers {
		if record.ID == id && record.Discord != nil {
			return *record.Discord
		}
	}
	return defaultDiscordSettings()
}

func (m *ServerManager) SetDiscordSettings(id string, settings DiscordSettings) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.catalog.Servers {
		if m.catalog.Servers[i].ID == id {
			m.catalog.Servers[i].Discord = &settings
			return m.saveCatalogLocked()
		}
	}
	return fmt.Errorf("server %s not found", id)
}

// Say writes a line in the game chat. Factorio shows it as sent by <server>.
func (server *Server) Say(text string) error {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "/") {
		return fmt.Errorf("not a chat message")
	}
	if console := server.Rcon; console != nil {
		if _, err := console.Write(text); err == nil {
			return nil
		}
	}
	// the connection is missing or broken, so try once with a new one
	if err := server.connectRC(); err != nil {
		return err
	}
	server.RconConnected = true
	_, err := server.Rcon.Write(text)
	return err
}

const discordMod = "open-discord-bridge"

// DiscordModState tells whether the server loads the mod that writes the
// events Factorio does not log: "enabled", "disabled" or "missing".
func (server *Server) DiscordModState() string {
	files, _ := filepath.Glob(filepath.Join(server.modsDir(), discordMod+"_*"))
	if len(files) == 0 {
		return "missing"
	}
	var list ModSimpleList
	if raw, err := os.ReadFile(filepath.Join(server.modsDir(), "mod-list.json")); err == nil {
		_ = json.Unmarshal(raw, &list)
	}
	for _, mod := range list.Mods {
		if mod.Name == discordMod && !mod.Enabled {
			return "disabled"
		}
	}
	// Factorio enables mods that are not in the list
	return "enabled"
}
