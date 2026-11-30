package claudecode

import (
	"context"
	"fmt"
)

// QuerySynthetic sends a synthetic user turn on the default session.
// Pair it with ReceiveMessages or ReceiveResponse to receive the reply.
func (c *Client) QuerySynthetic(ctx context.Context, text string) error {
	return c.QuerySyntheticWithSession(ctx, text, "")
}

// QuerySyntheticWithSession sends a synthetic user turn on the named
// session. An empty sessionID uses the CLI's default session.
func (c *Client) QuerySyntheticWithSession(_ context.Context, text, sessionID string) error {
	turn := wireUserTurn{
		Type:        wireTypeUser,
		SessionID:   sessionID,
		IsSynthetic: true,
		Message:     wireUserContent{Role: wireTypeUser, Content: text},
	}
	if err := c.tr.writeLine(turn); err != nil {
		return fmt.Errorf("claudecode: send prompt: %w", err)
	}

	return nil
}
