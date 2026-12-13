// Package ai asks a language model to read recipes. It speaks the chat
// completions API that OpenAI made and that many other servers offer, for
// example Ollama, LM Studio and OpenRouter.
//
// The package has three roles, and each role can have its own model: text
// (make a recipe from text, read ingredient lines), images (read the text
// of a photo) and audio (write down the speech of a video).
package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

var (
	// ErrOff means the role has no model, so the server cannot do the work.
	ErrOff = errors.New("ai: no model is set for this work")
	// ErrRateLimited means the provider refused the request because of a limit (status 429).
	ErrRateLimited = errors.New("ai: the provider has a rate limit")
	// ErrRefused means the model refused to answer.
	ErrRefused = errors.New("ai: the model refused the request")
	// ErrCutOff means the answer was longer than the model can write.
	ErrCutOff = errors.New("ai: the answer of the model was cut off")
	// ErrBadAnswer means the answer is not the JSON that the request asked for.
	ErrBadAnswer = errors.New("ai: the answer of the model is not usable")
)

// ProviderError means the provider did not answer, or answered with an
// error. Status is 0 when there was no answer. The text of the provider's
// answer is for the log of the server only: it can have details of the
// network that the provider is on.
type ProviderError struct {
	Status int
	Detail string
	Err    error
}

func (e *ProviderError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("ai: the provider answered with status %d: %s", e.Status, e.Detail)
	}
	return fmt.Sprintf("ai: the provider did not answer: %v", e.Err)
}

func (e *ProviderError) Unwrap() error { return e.Err }

// Provider is one model on one server.
type Provider struct {
	// BaseURL is the address of the API, for example https://api.openai.com/v1.
	BaseURL string
	// APIKey is sent as a bearer token. It can be empty for a local server.
	APIKey string
	// Model is the name of the model. The role is off when it is empty.
	Model string
}

// On reports whether the role has a model.
func (p Provider) On() bool { return p.Model != "" && p.BaseURL != "" }

// Config is the model for each role.
type Config struct {
	Text  Provider
	Image Provider
	Audio Provider
	// Timeout is the limit of one request to a provider.
	Timeout time.Duration
	Log     *slog.Logger
}

// Client sends requests to the providers.
type Client struct {
	cfg  Config
	http *http.Client
	log  *slog.Logger
	// noSchema is set when a provider refused a request with a JSON
	// schema. The next requests put the schema in the prompt.
	noSchema atomic.Bool
}

// maxAnswerBytes is the largest answer of a provider that the client reads.
const maxAnswerBytes = 8 << 20

// New returns a Client. A nil *Client is valid: every role is off.
func New(cfg Config) (*Client, error) {
	for _, p := range []*Provider{&cfg.Text, &cfg.Image, &cfg.Audio} {
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.Model = strings.TrimSpace(p.Model)
		if p.Model == "" {
			continue
		}
		u, err := url.Parse(p.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, fmt.Errorf("ai: %q is not the address of an API", p.BaseURL)
		}
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Minute
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Client{
		cfg: cfg, log: cfg.Log,
		http: &http.Client{
			// A redirect could send the API key and the recipe to a different server.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// CanText reports whether the client can make recipes from text.
func (c *Client) CanText() bool { return c != nil && c.cfg.Text.On() }

// CanImages reports whether the client can read photos. The text that it
// reads becomes a recipe with the text model.
func (c *Client) CanImages() bool { return c != nil && c.cfg.Image.On() && c.cfg.Text.On() }

// CanAudio reports whether the client can write down speech.
func (c *Client) CanAudio() bool { return c != nil && c.cfg.Audio.On() }

// Image is a picture for the model.
type Image struct {
	// MIME is the media type, for example image/jpeg.
	MIME string
	Data []byte
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	ResponseFormat any           `json:"response_format,omitempty"`
}

type chatAnswer struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content json.RawMessage `json:"content"`
			Refusal string          `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
}

// schema is the form of an answer: a name and a JSON schema.
type schema struct {
	name string
	json string
}

// ask sends one chat request and reads the JSON answer into out.
func (c *Client) ask(ctx context.Context, p Provider, system, user string, images []Image, form schema, out any) error {
	if !p.On() {
		return ErrOff
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	var content any = user
	if len(images) > 0 {
		parts := []map[string]any{{"type": "text", "text": user}}
		for _, img := range images {
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{
				"url": "data:" + img.MIME + ";base64," + base64.StdEncoding.EncodeToString(img.Data),
			}})
		}
		content = parts
	}
	withSchema := !c.noSchema.Load()
	for {
		req := chatRequest{Model: p.Model}
		if withSchema {
			req.Messages = []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: content}}
			req.ResponseFormat = map[string]any{"type": "json_schema", "json_schema": map[string]any{
				"name": form.name, "strict": true, "schema": json.RawMessage(form.json),
			}}
		} else {
			req.Messages = []chatMessage{
				{Role: "system", Content: system + "\n\n###\nAnswer with one JSON object and nothing else. It must match this JSON schema:\n" + form.json},
				{Role: "user", Content: content},
			}
		}
		body, err := json.Marshal(req)
		if err != nil {
			return err
		}
		raw, err := c.post(ctx, p, "/chat/completions", "application/json", bytes.NewReader(body))
		var failed *ProviderError
		if withSchema && errors.As(err, &failed) && (failed.Status == http.StatusBadRequest || failed.Status == http.StatusUnprocessableEntity) {
			// Some servers do not know response_format with a schema. Ask again without it.
			c.log.WarnContext(ctx, "the AI provider refused a request with a JSON schema; the schema goes in the prompt from now on", "model", p.Model, "status", failed.Status, "detail", failed.Detail)
			withSchema = false
			continue
		}
		if err != nil {
			return err
		}
		if !withSchema {
			c.noSchema.Store(true)
		}
		return readAnswer(raw, out)
	}
}

func readAnswer(raw []byte, out any) error {
	var answer chatAnswer
	if err := json.Unmarshal(raw, &answer); err != nil || len(answer.Choices) == 0 {
		return fmt.Errorf("%w: no choices", ErrBadAnswer)
	}
	choice := answer.Choices[0]
	switch choice.FinishReason {
	case "length":
		return ErrCutOff
	case "content_filter":
		return ErrRefused
	}
	text := contentText(choice.Message.Content)
	if strings.TrimSpace(text) == "" {
		if choice.Message.Refusal != "" {
			return ErrRefused
		}
		return fmt.Errorf("%w: empty", ErrBadAnswer)
	}
	object, ok := jsonObject(text)
	if !ok {
		return fmt.Errorf("%w: no JSON object", ErrBadAnswer)
	}
	if err := json.Unmarshal([]byte(object), out); err != nil {
		return fmt.Errorf("%w: %v", ErrBadAnswer, err)
	}
	return nil
}

// contentText gives the text of a message. The content is a string, or a
// list of parts of which some are text.
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, part := range parts {
		if part.Type == "text" || part.Type == "output_text" || part.Type == "" {
			b.WriteString(part.Text)
		}
	}
	return b.String()
}

// jsonObject finds the JSON object in the text of an answer. A model can
// put the object in a code fence, or write a sentence before it.
func jsonObject(text string) (string, bool) {
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start < 0 || end < start {
		return "", false
	}
	object := text[start : end+1]
	return object, json.Valid([]byte(object))
}

// post sends a request to the provider and gives the body of a 2xx answer.
func (c *Client) post(ctx context.Context, p Provider, path, contentType string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil && context.Cause(ctx) != context.DeadlineExceeded {
			return nil, ctx.Err()
		}
		return nil, &ProviderError{Err: err}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswerBytes+1))
	if err != nil {
		return nil, &ProviderError{Err: err}
	}
	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case res.StatusCode < 200 || res.StatusCode > 299:
		return nil, &ProviderError{Status: res.StatusCode, Detail: detail(raw)}
	case len(raw) > maxAnswerBytes:
		return nil, fmt.Errorf("%w: too long", ErrBadAnswer)
	}
	return raw, nil
}

// detail keeps the start of an error answer for the log, on one line.
func detail(raw []byte) string {
	s := strings.Join(strings.Fields(strings.ToValidUTF8(string(raw), "")), " ")
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// Speech writes down the speech of an audio file. fileName tells the
// provider the format, for example audio.m4a.
func (c *Client) Speech(ctx context.Context, fileName string, audio io.Reader) (string, error) {
	if !c.CanAudio() {
		return "", ErrOff
	}
	p := c.cfg.Audio
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("model", p.Model); err != nil {
		return "", err
	}
	if err := form.WriteField("response_format", "json"); err != nil {
		return "", err
	}
	part, err := form.CreateFormFile("file", fileName)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, audio); err != nil {
		return "", err
	}
	if err := form.Close(); err != nil {
		return "", err
	}
	raw, err := c.post(ctx, p, "/audio/transcriptions", form.FormDataContentType(), &body)
	if err != nil {
		return "", err
	}
	var answer struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return "", fmt.Errorf("%w: %v", ErrBadAnswer, err)
	}
	return strings.TrimSpace(answer.Text), nil
}
