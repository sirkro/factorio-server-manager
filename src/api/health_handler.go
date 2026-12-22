package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
)

const healthPath = "/health"

// Health is public, so it holds only counts and no names, versions or addresses.
type Health struct {
	Status  string `json:"status"`
	Servers string `json:"servers"` // running/total, e.g. "1/2"
	Running int    `json:"running"`
	Total   int    `json:"total"`
}

// HealthHandler answers 200 as long as FSM itself works. A stopped Factorio
// server does not change the status, since it may be stopped on purpose.
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	var running, total int
	if manager := factorio.GetServerManager(); manager != nil {
		running, total = manager.ServerCounts()
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	err := json.NewEncoder(w).Encode(Health{
		Status:  "ok",
		Servers: fmt.Sprintf("%d/%d", running, total),
		Running: running,
		Total:   total,
	})
	if err != nil {
		log.Printf("Error writing health response: %s", err)
	}
}
