package websocket

import (
	"testing"
	"time"
)

// A client can send any JSON value to the gamelog room.
func TestGamelogSurvivesNonString(t *testing.T) {
	room := WebsocketHub.GetRoom("gamelog")
	room.Send(1.0)
	room.Send(nil)
	done := make(chan struct{})
	go func() { room.Send("line"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("room stopped")
	}
}
