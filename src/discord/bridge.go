// Package discord posts what happens on the Factorio servers to Discord, and
// brings chat from Discord into the game.
package discord

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
	"github.com/bwmarrin/discordgo"
)

const (
	pollInterval = time.Second
	maxMessage   = 2000 // limit of Discord, in characters
	maxGameChat  = 900  // the RCON package takes 1014 bytes
	retryMin     = 15 * time.Second
	retryMax     = 15 * time.Minute
)

var ErrNoToken = errors.New("FSM_DISCORD_BOT_TOKEN is not set")

// catalog is the part of factorio.ServerManager that the bridge needs.
type catalog interface {
	ListServers() []*factorio.Server
	DiscordSettings(id string) factorio.DiscordSettings
}

// event is something that happened on a server, in the order it happened.
type event struct {
	server  *factorio.Server
	line    string        // a line of the Factorio log, or
	running *bool         // the server was started or stopped, or
	flushed chan struct{} // everything before this has been sent
}

type bridge struct {
	servers catalog
	session *discordgo.Session
	events  chan event
	// tells the connection loop that the settings have changed
	changed chan struct{}

	// only used by the goroutine that handles the events
	online map[string]map[string]bool
	files  map[string]*modFile

	mu        sync.Mutex
	listening bool
	lastError string
}

var active *bridge

// Start connects the servers with Discord. Without a token it does nothing.
func Start(token string, servers catalog) {
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	b, err := newBridge(token, servers)
	if err != nil {
		log.Printf("Discord: %s", err)
		return
	}
	active = b
	factorio.SetServerObserver(b)
	go b.handleEvents()
	go b.keepListening()
	log.Printf("Discord support enabled")
}

func newBridge(token string, servers catalog) (*bridge, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages | discordgo.IntentMessageContent
	session.Client.Timeout = 20 * time.Second
	b := &bridge{
		servers: servers,
		session: session,
		events:  make(chan event, 1000),
		changed: make(chan struct{}, 1),
		online:  map[string]map[string]bool{},
		files:   map[string]*modFile{},
	}
	session.AddHandler(func(_ *discordgo.Session, m *discordgo.MessageCreate) { b.fromDiscord(m) })
	return b, nil
}

// Status is what the settings page shows.
type Status struct {
	Configured bool   `json:"configured"`
	Listening  bool   `json:"listening"` // connected to receive chat from Discord
	Error      string `json:"error"`     // the last thing that went wrong, if it still does
}

func CurrentStatus() Status {
	b := active
	if b == nil {
		return Status{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return Status{Configured: true, Listening: b.listening, Error: b.lastError}
}

// SettingsChanged is called when the settings of a server have been saved.
func SettingsChanged() {
	if b := active; b != nil {
		select {
		case b.changed <- struct{}{}:
		default:
		}
	}
}

// Test posts a message to the channel of the server.
func Test(server *factorio.Server) error {
	b := active
	if b == nil {
		return ErrNoToken
	}
	channel := b.servers.DiscordSettings(server.ID).ChannelID
	if channel == "" {
		return errors.New("no Discord channel is set for this server")
	}
	return b.post(channel, fmt.Sprintf(":wave: Test message from **%s**", escape(server.Name)))
}

// Flush waits until everything that has happened is sent, but not longer than timeout.
func Flush(timeout time.Duration) {
	b := active
	if b == nil {
		return
	}
	done := make(chan struct{})
	deadline := time.After(timeout)
	select {
	case b.events <- event{flushed: done}:
	case <-deadline:
		return
	}
	select {
	case <-done:
	case <-deadline:
	}
}

func (b *bridge) ServerRunning(server *factorio.Server, running bool) {
	b.queue(event{server: server, running: &running})
}

func (b *bridge) ServerLog(server *factorio.Server, line string) {
	if logLine.MatchString(line) {
		b.queue(event{server: server, line: line})
	}
}

// queue never waits, since the caller reads the output of Factorio.
func (b *bridge) queue(e event) {
	select {
	case b.events <- e:
	default:
		log.Printf("Discord: too many events waiting, one is dropped")
	}
}

func (b *bridge) handleEvents() {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case e := <-b.events:
			b.handle(e)
		case <-ticker.C:
			for _, server := range b.servers.ListServers() {
				b.readModFile(server)
			}
		}
	}
}

func (b *bridge) handle(e event) {
	if e.flushed != nil {
		close(e.flushed)
		return
	}
	settings := b.servers.DiscordSettings(e.server.ID)
	if e.running == nil {
		online := b.online[e.server.ID]
		if online == nil {
			online = map[string]bool{}
			b.online[e.server.ID] = online
		}
		b.send(e.server, settings, logMessage(e.line, settings, online))
		return
	}

	delete(b.online, e.server.ID)
	text := ":green_circle: Server started"
	if *e.running {
		file := newModFile(e.server)
		file.skipOld()
		b.files[e.server.ID] = file
	} else {
		b.readModFile(e.server)
		delete(b.files, e.server.ID)
		text = ":red_circle: Server stopped"
	}
	if settings.ServerStatus {
		b.send(e.server, settings, text)
	}
}

func (b *bridge) readModFile(server *factorio.Server) {
	file := b.files[server.ID]
	if file == nil {
		return
	}
	lines := file.read()
	if len(lines) == 0 {
		return
	}
	settings := b.servers.DiscordSettings(server.ID)
	for _, line := range lines {
		b.send(server, settings, modMessage(line, settings))
	}
}

func (b *bridge) send(server *factorio.Server, settings factorio.DiscordSettings, text string) {
	if text == "" || settings.ChannelID == "" {
		return
	}
	if b.sharedChannel(settings.ChannelID) {
		text = fmt.Sprintf("[%s] %s", escape(server.Name), text)
	}
	if err := b.post(settings.ChannelID, text); err != nil {
		log.Printf("Discord: cannot post for server %s: %s", server.ID, err)
	}
}

// sharedChannel reports whether more than one server uses the channel, so that
// the messages need the name of the server.
func (b *bridge) sharedChannel(channel string) bool {
	count := 0
	for _, server := range b.servers.ListServers() {
		if b.servers.DiscordSettings(server.ID).ChannelID == channel {
			count++
		}
	}
	return count > 1
}

func (b *bridge) post(channel, text string) error {
	_, err := b.session.ChannelMessageSendComplex(channel, &discordgo.MessageSend{
		Content: shorten(text, maxMessage),
		// a player must not be able to ping everyone from the game
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	})
	err = explain(err)
	b.setError(err)
	return err
}

// explain keeps the response of Discord short enough for the settings page.
func explain(err error) error {
	var rest *discordgo.RESTError
	if errors.As(err, &rest) {
		switch {
		case rest.Response != nil && rest.Response.StatusCode == 401:
			return errors.New("Discord does not accept the bot token")
		case rest.Message != nil && rest.Message.Message != "":
			return fmt.Errorf("Discord answered: %s", rest.Message.Message)
		}
	}
	return err
}

func (b *bridge) setError(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastError = ""
	if err != nil {
		b.lastError = err.Error()
	}
}

func (b *bridge) wantsChat() bool {
	for _, server := range b.servers.ListServers() {
		settings := b.servers.DiscordSettings(server.ID)
		if settings.ChannelID != "" && settings.ChatToGame {
			return true
		}
	}
	return false
}

// keepListening is connected to Discord only while a server wants chat from
// there. Posting needs no connection, and works without the Message Content
// intent. Once connected, discordgo reconnects by itself.
func (b *bridge) keepListening() {
	open := false
	wait := retryMin
	for {
		var retry <-chan time.Time
		if want := b.wantsChat(); want && !open {
			if err := b.session.Open(); err != nil {
				_ = b.session.Close()
				if strings.Contains(err.Error(), "4014") {
					err = errors.New("Message Content Intent is not enabled for the bot in the Discord Developer Portal")
				}
				log.Printf("Discord: cannot connect, next try in %s: %s", wait, err)
				b.setError(err)
				retry = time.After(wait)
				wait = min(wait*2, retryMax)
			} else {
				open = true
				wait = retryMin
				b.setError(nil)
				log.Printf("Discord: receiving chat")
			}
		} else if !want && open {
			_ = b.session.Close()
			open = false
			log.Printf("Discord: no longer receiving chat")
		}
		b.mu.Lock()
		b.listening = open
		b.mu.Unlock()

		select {
		case <-b.changed:
			wait = retryMin
		case <-retry:
		}
	}
}

func (b *bridge) fromDiscord(m *discordgo.MessageCreate) {
	// bots include this one
	if m.Author == nil || m.Author.Bot || m.WebhookID != "" {
		return
	}
	text := gameChat(m)
	if text == "" {
		return
	}
	for _, server := range b.servers.ListServers() {
		settings := b.servers.DiscordSettings(server.ID)
		if settings.ChannelID != m.ChannelID || !settings.ChatToGame || !server.GetRunning() {
			continue
		}
		if err := server.Say(text); err != nil {
			log.Printf("Discord: cannot send chat to server %s: %s", server.ID, err)
		}
	}
}

// gameChat always starts with gamePrefix, so a message can never be a command.
func gameChat(m *discordgo.MessageCreate) string {
	message := oneLine(m.ContentWithMentionsReplaced())
	if message == "" {
		if len(m.Attachments) == 0 {
			return ""
		}
		message = "(attachment)"
	}
	name := m.Author.Username
	if m.Author.GlobalName != "" {
		name = m.Author.GlobalName
	}
	if m.Member != nil && m.Member.Nick != "" {
		name = m.Member.Nick
	}
	text := gamePrefix + oneLine(name) + ": " + message
	if len(text) > maxGameChat {
		text = text[:maxGameChat]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
		text += "…"
	}
	return text
}

// oneLine keeps a message from Discord from looking like several chat lines.
func oneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r < ' ' || r == 0x7f || r == ' ' }), " ")
}

func shorten(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}
