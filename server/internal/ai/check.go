package ai

import "context"

// Role is one kind of work of a model.
type Role string

// The roles.
const (
	RoleText  Role = "text"
	RoleImage Role = "image"
	RoleAudio Role = "audio"
)

// Models returns the name of the model of each role. A role without a
// model has an empty name.
func (c *Client) Models() map[Role]string {
	out := map[Role]string{RoleText: "", RoleImage: "", RoleAudio: ""}
	if c == nil {
		return out
	}
	for role, p := range map[Role]Provider{RoleText: c.cfg.Text, RoleImage: c.cfg.Image, RoleAudio: c.cfg.Audio} {
		if p.On() {
			out[role] = p.Model
		}
	}
	return out
}

var checkSchema = mustSchema("check", object([]string{"ok"}, map[string]any{
	"ok": map[string]any{"type": "boolean", "description": "true"},
}))

// Check asks the model of the text or image role a short question, to
// see that the provider answers and the model writes JSON. The audio role
// cannot be asked without a recording, so it is not checked.
func (c *Client) Check(ctx context.Context, role Role) error {
	if c == nil {
		return ErrOff
	}
	var p Provider
	switch role {
	case RoleText:
		p = c.cfg.Text
	case RoleImage:
		p = c.cfg.Image
	default:
		return ErrOff
	}
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.ask(ctx, p, "You check that a connection works.", `Answer with {"ok": true}.`, nil, checkSchema, &out); err != nil {
		return err
	}
	if !out.OK {
		return ErrBadAnswer
	}
	return nil
}
