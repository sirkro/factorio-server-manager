package factorio

import (
	"errors"
	"log"
	"sync/atomic"
	"time"
)

var errShuttingDown = errors.New("FSM is shutting down")

var shuttingDown atomic.Bool

// StopAllServers stops the running servers, which makes Factorio save the
// game, and returns when all of them have exited. No server can be started
// after this. There is no time limit here: Docker and systemd have their own.
func (m *ServerManager) StopAllServers() {
	stopServers(m.ListServers, (*Server).Stop)
}

func stopServers(list func() []*Server, stop func(*Server) error) {
	shuttingDown.Store(true)

	// Factorio may treat a second signal as an order to quit without saving
	signalled := make(map[*Server]bool)
	for {
		running := 0
		// a server that was just being started shows up in a later round
		for _, server := range list() {
			if !server.GetRunning() {
				continue
			}
			running++
			if signalled[server] {
				continue
			}
			signalled[server] = true
			log.Printf("Stopping Factorio server %s", server.ID)
			if err := stop(server); err != nil {
				log.Printf("Error stopping Factorio server %s: %s", server.ID, err)
			}
		}
		if running == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
