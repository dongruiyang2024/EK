package router

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestKBPolicyHistoryRoutes(t *testing.T) {
	for _, p := range []string{"/api/v1/sessions/continue-stream/:session_id", "/api/v1/memory/export", "/api/v1/messages/search", "/api/v1/sessions/:id/messages/:message_id/suggestions", "/api/v1/embed/:channel_id/messages/:session_id/load", "/api/v1/sessions/:id/artifacts", "/mcp/:endpoint_id"} {
		require.True(t, unverifiedHistoryRoute(p), p)
	}
	for _, p := range []string{"/api/v1/messages/:session_id/load", "/api/v1/sessions/:session_id/fork", "/api/v1/knowledge-chat/:session_id", "/api/v1/sessions/:session_id/stop"} {
		require.False(t, unverifiedHistoryRoute(p), p)
	}
}
