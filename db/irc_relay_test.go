package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// published lines arrive at the listener through postgres NOTIFY
func TestIRCRelay(t *testing.T) {
	repos := CreateTestDatabase(t)

	received := make(chan []string, 1)
	err := repos.IRCRelay.Listen(func(lines []string) {
		received <- lines
	})
	assert.NoError(t, err)

	lines := []string{"line 1", "line 'two' with \"quotes\""}
	assert.NoError(t, repos.IRCRelay.Publish(lines))

	select {
	case got := <-received:
		assert.Equal(t, lines, got)
	case <-time.After(5 * time.Second):
		t.Fatal("relayed lines not received")
	}
}
