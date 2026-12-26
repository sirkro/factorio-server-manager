package main

import "github.com/OpenFactorioServerManager/factorio-server-manager/factorio"

// Windows has no SIGTERM.
func stopServersOnTerminate(*factorio.ServerManager) {}
