package factorio

import (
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
