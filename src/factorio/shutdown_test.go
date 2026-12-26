package factorio

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStopServersWaitsUntilAllHaveExited(t *testing.T) {
	defer shuttingDown.Store(false)
	first := &Server{ID: "1", Running: true}
	stopped := &Server{ID: "2"}
	late := &Server{ID: "3"}

	stops := map[string]int{}
	rounds := 0
	list := func() []*Server {
		rounds++
		switch rounds {
		case 2:
			late.Running = true // was being started when the signal came
		case 3:
			first.Running = false // done saving
		case 4:
			late.Running = false
		}
		return []*Server{first, stopped, late}
	}
	stopServers(list, func(s *Server) error {
		stops[s.ID]++
		return errors.New("an error must not end the wait")
	})

	assert.Equal(t, map[string]int{"1": 1, "3": 1}, stops, "one signal to each running server")
	assert.Equal(t, 4, rounds)
}

func TestNoServerStartsDuringShutdown(t *testing.T) {
	shuttingDown.Store(true)
	defer shuttingDown.Store(false)
	assert.ErrorIs(t, (&Server{ID: "1"}).Run(), errShuttingDown)
}
