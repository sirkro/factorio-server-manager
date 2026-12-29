package factorio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiscordSettingsAreKept(t *testing.T) {
	file := filepath.Join(t.TempDir(), "servers.json")
	m := &ServerManager{catalogFile: file, catalog: ServerCatalog{Servers: []ServerRecord{{ID: "1"}, {ID: "2"}}}}
	assert.Equal(t, DiscordSettings{Joins: true}, m.DiscordSettings("1"), "default")

	want := DiscordSettings{ChannelID: "123", ChatToGame: true}
	require.NoError(t, m.SetDiscordSettings("1", want))
	assert.Error(t, m.SetDiscordSettings("3", want))
	// saving other settings of the server must not remove them
	require.NoError(t, m.UpdateServer(&Server{ID: "1", Name: "new name"}))

	loaded := &ServerManager{catalogFile: file}
	require.NoError(t, loaded.loadCatalog())
	assert.Equal(t, want, loaded.DiscordSettings("1"))
	assert.Equal(t, DiscordSettings{Joins: true}, loaded.DiscordSettings("2"))
}

func TestDiscordModState(t *testing.T) {
	dir := t.TempDir()
	server := &Server{ID: "1", Paths: InstancePaths{ModsDir: dir}}
	write := func(name, text string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0644))
	}

	// still in the list after the file was removed
	write("mod-list.json", `{"mods":[{"name":"open-discord-bridge","enabled":true}]}`)
	assert.Equal(t, "missing", server.DiscordModState())

	write("open-discord-bridge_0.2.0.zip", "")
	assert.Equal(t, "enabled", server.DiscordModState())

	write("mod-list.json", `{"mods":[{"name":"open-discord-bridge","enabled":false}]}`)
	assert.Equal(t, "disabled", server.DiscordModState())

	write("mod-list.json", `{"mods":[{"name":"base","enabled":true}]}`)
	assert.Equal(t, "enabled", server.DiscordModState(), "Factorio adds it as enabled")
}
