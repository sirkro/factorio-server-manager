package factorio

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestServerCounts(t *testing.T) {
	first, second := &Server{ID: "1", Running: true}, &Server{ID: "2"}
	m := &ServerManager{servers: map[string]*Server{"1": first, "2": second}}

	check := func(wantRunning, wantTotal int) {
		t.Helper()
		running, total := m.ServerCounts()
		assert.Equal(t, wantRunning, running)
		assert.Equal(t, wantTotal, total)
	}
	check(1, 2)

	// CreateServer holds the lock during a download
	m.mu.Lock()
	first.Running = false
	check(0, 2)
	m.mu.Unlock()

	delete(m.servers, "2")
	check(0, 1)
}
