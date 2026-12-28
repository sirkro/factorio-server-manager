package discord

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var everything = factorio.DiscordSettings{
	ChannelID: "100", Joins: true, ChatToDiscord: true, ChatToGame: true, ServerStatus: true,
	Deaths: true, Research: true, Rockets: true, ModEvents: true,
}

func TestLogMessage(t *testing.T) {
	online := map[string]bool{}
	for _, c := range []struct{ line, want string }{
		{"2026-12-28 20:00:00 [JOIN] big_bob joined the game", `:inbox_tray: **big\_bob** joined the game (1 online)`},
		{"2026-12-28 20:00:01 [JOIN] Ann joined the game", ":inbox_tray: **Ann** joined the game (2 online)"},
		{"2026-12-28 20:00:02 [CHAT] Ann: hi: there", "**Ann**: hi: there"},
		{"2026-12-28 20:00:03 [CHAT] Ann: 2026-12-28 20:00:00 [LEAVE] big_bob left the game", "**Ann**: 2026-12-28 20:00:00 [LEAVE] big_bob left the game"},
		{"2026-12-28 20:00:04 [CHAT] <server>: restart soon", "**Server**: restart soon"},
		{"2026-12-28 20:00:05 [CHAT] <server>: " + gamePrefix + "Kim: hello", ""},
		{"2026-12-28 20:00:06 [LEAVE] big_bob left the game", `:outbox_tray: **big\_bob** left the game (1 online)`},
		{"2026-12-28 20:00:07 [WARNING] something", ""},
		{"  12.345 Info ServerMultiplayerManager.cpp:1: Ann joined the game", ""},
	} {
		assert.Equal(t, c.want, logMessage(c.line, everything, online), c.line)
	}

	off := factorio.DiscordSettings{}
	assert.Empty(t, logMessage("2026-12-28 20:00:00 [CHAT] Ann: hi", off, online))
	assert.Empty(t, logMessage("2026-12-28 20:00:00 [JOIN] Cid joined the game", off, online))
	assert.Len(t, online, 2, "counted also when joins are not shown")
}

func TestModMessage(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{`{"event":"vanilla.player_died","data":{"player":"Ann","cause":"small-biter"}}`, ":skull: **Ann** was killed by small-biter"},
		{`{"event":"vanilla.player_died","data":{"player":"Ann"}}`, ":skull: **Ann** died"},
		{`{"event":"vanilla.research_finished","data":{"tech_name":"automation"}}`, ":microscope: Research complete: **automation**"},
		{`{"event":"vanilla.rocket_launched","data":{"flight_count":1250000}}`, ":rocket: Rocket launched (total: 1250000)"},
		{`{"event":"mts.won","data":{"text":"North won","label":"X"}}`, "X North won"},
		// these come from the log
		{`{"event":"vanilla.player_joined","data":{"player":"Ann"}}`, ""},
		{`{"event":"vanilla.chat","data":{"player":"Ann","message":"hi"}}`, ""},
		{`{"event":"odb.link_removed","data":{"text":"x"}}`, ""},
		{`not json`, ""},
	} {
		assert.Equal(t, c.want, modMessage([]byte(c.line), everything), c.line)
		assert.Empty(t, modMessage([]byte(c.line), factorio.DiscordSettings{}), c.line)
	}
}

func TestModFile(t *testing.T) {
	server := &factorio.Server{ID: "1", Paths: factorio.InstancePaths{Root: t.TempDir()}}
	f := newModFile(server)
	assert.Empty(t, f.read(), "without the mod there is no file")

	require.NoError(t, os.MkdirAll(filepath.Dir(f.path), 0755))
	require.NoError(t, os.WriteFile(f.path, []byte("old\n"), 0644))
	f.skipOld()
	assert.Empty(t, f.read())

	write := func(text string, flags int) {
		file, err := os.OpenFile(f.path, os.O_CREATE|os.O_WRONLY|flags, 0644)
		require.NoError(t, err)
		_, err = file.WriteString(text)
		require.NoError(t, err)
		require.NoError(t, file.Close())
	}
	write("one\ntw", os.O_APPEND)
	assert.Equal(t, [][]byte{[]byte("one")}, f.read())
	write("o\n", os.O_APPEND)
	assert.Equal(t, [][]byte{[]byte("two")}, f.read())
	write("new\n", os.O_TRUNC)
	assert.Equal(t, [][]byte{[]byte("new")}, f.read())
}

func TestGameChat(t *testing.T) {
	message := func(content string) *discordgo.MessageCreate {
		return &discordgo.MessageCreate{Message: &discordgo.Message{
			Content: content,
			Author:  &discordgo.User{Username: "kim", GlobalName: "Kim"},
			Member:  &discordgo.Member{},
		}}
	}
	assert.Equal(t, gamePrefix+"Kim: /quit now", gameChat(message("/quit\nnow")), "never a command, always one line")
	assert.Empty(t, gameChat(message(" \n")))

	long := gameChat(message(strings.Repeat("æ", 2000)))
	assert.LessOrEqual(t, len(long), 1000)
	assert.True(t, strings.HasSuffix(long, "æ…"))

	named := message("hi")
	named.Member.Nick = "Kimmy\nBob"
	assert.Equal(t, gamePrefix+"Kimmy Bob: hi", gameChat(named))
}

type fakeServers struct {
	servers  []*factorio.Server
	settings map[string]factorio.DiscordSettings
}

func (f *fakeServers) ListServers() []*factorio.Server { return f.servers }
func (f *fakeServers) DiscordSettings(id string) factorio.DiscordSettings {
	return f.settings[id]
}

// fakeDiscord answers like the REST API and passes on what is posted.
func fakeDiscord(t *testing.T, status int, body string) chan string {
	posted := make(chan string, 20)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			Content  string `json:"content"`
			Mentions *struct {
				Parse []string `json:"parse"`
			} `json:"allowed_mentions"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&message))
		assert.Equal(t, "Bot secret", r.Header.Get("Authorization"))
		if assert.NotNil(t, message.Mentions) {
			assert.NotNil(t, message.Mentions.Parse, "without the list everyone can be pinged")
			assert.Empty(t, message.Mentions.Parse)
		}
		posted <- strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/messages") + " " + message.Content
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	old := discordgo.EndpointChannels
	discordgo.EndpointChannels = api.URL + "/"
	t.Cleanup(func() {
		api.Close()
		discordgo.EndpointChannels = old
	})
	return posted
}

func TestEventsArriveInOrder(t *testing.T) {
	posted := fakeDiscord(t, 200, `{}`)
	one := &factorio.Server{ID: "1", Name: "One", Paths: factorio.InstancePaths{Root: t.TempDir()}}
	two := &factorio.Server{ID: "2", Name: "Two", Paths: factorio.InstancePaths{Root: t.TempDir()}}
	joinsOnly := factorio.DiscordSettings{ChannelID: "200", Joins: true}
	servers := &fakeServers{[]*factorio.Server{one, two}, map[string]factorio.DiscordSettings{"1": everything, "2": joinsOnly}}
	b, err := newBridge("secret", servers)
	require.NoError(t, err)
	active = b
	t.Cleanup(func() { active = nil })
	go b.handleEvents()

	b.ServerRunning(one, true)
	b.ServerRunning(two, true)
	b.ServerLog(one, "2026-12-28 20:00:00 [JOIN] Ann joined the game")
	b.ServerLog(two, "2026-12-28 20:00:00 [JOIN] Bob joined the game")
	b.ServerLog(two, "2026-12-28 20:00:01 [CHAT] Bob: not shown")
	b.ServerRunning(one, false)
	b.ServerRunning(two, false)
	Flush(5 * time.Second)

	for _, want := range []string{
		"100 :green_circle: Server started",
		"100 :inbox_tray: **Ann** joined the game (1 online)",
		"200 :inbox_tray: **Bob** joined the game (1 online)",
		"100 :red_circle: Server stopped",
	} {
		assert.Equal(t, want, <-posted)
	}
	assert.Empty(t, posted)

	joinsOnly.ChannelID = "100"
	servers.settings["2"] = joinsOnly
	b.ServerLog(two, "2026-12-28 20:00:02 [JOIN] Bob joined the game")
	Flush(5 * time.Second)
	assert.Equal(t, "100 [Two] :inbox_tray: **Bob** joined the game (1 online)", <-posted)
}

func TestErrorIsShown(t *testing.T) {
	fakeDiscord(t, 403, `{"code":50001,"message":"Missing Access"}`)
	server := &factorio.Server{ID: "1", Name: "One"}
	assert.ErrorIs(t, Test(server), ErrNoToken)

	b, err := newBridge("secret", &fakeServers{[]*factorio.Server{server}, map[string]factorio.DiscordSettings{"1": everything}})
	require.NoError(t, err)
	active = b
	t.Cleanup(func() { active = nil })
	assert.EqualError(t, Test(server), "Discord answered: Missing Access")
	assert.Equal(t, Status{Configured: true, Error: "Discord answered: Missing Access"}, CurrentStatus())
}
