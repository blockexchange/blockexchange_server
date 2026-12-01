package notify

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeIRC(t *testing.T) {
	assert.Equal(t, "a b c", sanitizeIRC("a\rb\nc"))
	assert.Equal(t, "ab", sanitizeIRC("a\x00b"))
	assert.Equal(t, "plain", sanitizeIRC("plain"))
}
