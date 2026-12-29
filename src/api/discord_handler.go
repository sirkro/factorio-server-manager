package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/OpenFactorioServerManager/factorio-server-manager/discord"
	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
)

var discordChannelID = regexp.MustCompile(`^[0-9]{15,25}$`)

type discordResponse struct {
	Settings factorio.DiscordSettings `json:"settings"`
	Status   discord.Status           `json:"status"`
	Mod      string                   `json:"mod"` // enabled, disabled or missing
}

func GetDiscordSettingsHandler(w http.ResponseWriter, r *http.Request) {
	var resp interface{}
	defer func() { WriteResponse(w, resp) }()
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")

	server, ok := serverFromRequest(r)
	manager := factorio.GetServerManager()
	if !ok || manager == nil {
		w.WriteHeader(http.StatusNotFound)
		resp = "server not found"
		return
	}
	resp = discordResponse{manager.DiscordSettings(server.ID), discord.CurrentStatus(), server.DiscordModState()}
}

func UpdateDiscordSettingsHandler(w http.ResponseWriter, r *http.Request) {
	var resp interface{}
	defer func() { WriteResponse(w, resp) }()
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")

	server, ok := serverFromRequest(r)
	manager := factorio.GetServerManager()
	if !ok || manager == nil {
		w.WriteHeader(http.StatusNotFound)
		resp = "server not found"
		return
	}
	var settings factorio.DiscordSettings
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		resp = fmt.Sprintf("invalid Discord settings: %s", err)
		return
	}
	settings.ChannelID = strings.TrimSpace(settings.ChannelID)
	if settings.ChannelID != "" && !discordChannelID.MatchString(settings.ChannelID) {
		w.WriteHeader(http.StatusBadRequest)
		resp = "the channel ID must be a number, copied from Discord with \"Copy Channel ID\""
		return
	}
	if err := manager.SetDiscordSettings(server.ID, settings); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		resp = fmt.Sprintf("error saving Discord settings: %s", err)
		return
	}
	discord.SettingsChanged()
	resp = discordResponse{settings, discord.CurrentStatus(), server.DiscordModState()}
}

func TestDiscordHandler(w http.ResponseWriter, r *http.Request) {
	var resp interface{}
	defer func() { WriteResponse(w, resp) }()
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")

	server, ok := serverFromRequest(r)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		resp = "server not found"
		return
	}
	if err := discord.Test(server); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		resp = err.Error()
		return
	}
	resp = "ok"
}
