//go:build !windows

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/OpenFactorioServerManager/factorio-server-manager/discord"
	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
)

// stopServersOnTerminate lets Factorio save before FSM exits on SIGTERM, which
// is what "docker stop" and an update of the container send. A second SIGTERM
// ends FSM at once. Ctrl+C is left alone, since a terminal sends it to Factorio too.
func stopServersOnTerminate(manager *factorio.ServerManager) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	go func() {
		<-signals
		signal.Stop(signals)
		log.Printf("Stopping all Factorio servers before FSM exits")
		manager.StopAllServers()
		log.Printf("All Factorio servers are stopped")
		discord.Flush(5 * time.Second)
		os.Exit(0)
	}()
}
