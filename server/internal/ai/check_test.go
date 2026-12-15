package ai

import (
	"context"
	"errors"
	"testing"
)

func TestCheck(t *testing.T) {
	status := 200
	p := newProvider(t, func(_ string, body map[string]any) (int, string) {
		if status != 200 {
			return status, `{"error":{"message":"bad key"}}`
		}
		return 200, chat(`{"ok": true}`)
	})
	c := client(t, p)
	if got := c.Models(); got[RoleText] != "text-model" || got[RoleImage] != "image-model" || got[RoleAudio] != "audio-model" {
		t.Errorf("models: %v", got)
	}
	if err := c.Check(context.Background(), RoleText); err != nil {
		t.Errorf("text: %v", err)
	}
	if err := c.Check(context.Background(), RoleImage); err != nil {
		t.Errorf("image: %v", err)
	}
	if p.requests[1]["model"] != "image-model" {
		t.Errorf("the image check asked %v", p.requests[1]["model"])
	}
	if err := c.Check(context.Background(), RoleAudio); !errors.Is(err, ErrOff) {
		t.Errorf("audio: %v", err)
	}
	status = 401
	var failed *ProviderError
	if err := c.Check(context.Background(), RoleText); !errors.As(err, &failed) || failed.Status != 401 {
		t.Errorf("401: %v", err)
	}

	var none *Client
	if err := none.Check(context.Background(), RoleText); !errors.Is(err, ErrOff) {
		t.Errorf("nil client: %v", err)
	}
	if got := none.Models(); got[RoleText] != "" || len(got) != 3 {
		t.Errorf("nil models: %v", got)
	}
}
