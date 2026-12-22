package factorio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPendingRestartIsClearedByRestart(t *testing.T) {
	server := &Server{ID: "1"}
	server.SetRunning(true)
	server.PendingRestart = true

	server.SetRunning(true)
	assert.True(t, server.PendingRestart, "still the same process")

	server.SetRunning(false)
	assert.False(t, server.PendingRestart, "stopped")

	server.PendingRestart = true
	server.SetRunning(true)
	assert.False(t, server.PendingRestart, "started")
}

func TestPendingRestartIsNotKeptAcrossFsmRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "servers.json")
	// catalog written by 6.9.2 and older
	require.NoError(t, os.WriteFile(file, []byte(`{"version":1,"next_id":2,"servers":[{"id":"1","port":34197,"pending_restart":true}]}`), 0644))

	manager := &ServerManager{catalogFile: file}
	require.NoError(t, manager.loadCatalog())
	server := serverFromRecord(manager.catalog.Servers[0])
	assert.Equal(t, 34197, server.Port)
	assert.False(t, server.PendingRestart)
}
