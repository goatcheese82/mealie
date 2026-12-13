package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// provider is a test server that speaks the chat completions API.
type provider struct {
	*httptest.Server
	mu       sync.Mutex
	requests []map[string]any
	headers  []http.Header
	// answer gives the status and the body for a request.
	answer func(path string, body map[string]any) (int, string)
}

func newProvider(t *testing.T, answer func(path string, body map[string]any) (int, string)) *provider {
	t.Helper()
	p := &provider{answer: answer}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			_ = json.NewDecoder(r.Body).Decode(&body)
		} else {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("form: %v", err)
			}
			body = map[string]any{"model": r.FormValue("model")}
			if f, h, err := r.FormFile("file"); err == nil {
				data, _ := io.ReadAll(f)
				body["file"], body["fileName"] = string(data), h.Filename
			}
		}
		p.mu.Lock()
		p.requests, p.headers = append(p.requests, body), append(p.headers, r.Header.Clone())
		p.mu.Unlock()
		status, text := p.answer(r.URL.Path, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, text)
	}))
	t.Cleanup(p.Close)
	return p
}

// chat wraps the content of a message in the answer of the API.
func chat(content string) string {
	raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
		"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": content},
	}}})
	return string(raw)
}

func client(t *testing.T, p *provider) *Client {
	t.Helper()
	c, err := New(Config{
		Text:  Provider{BaseURL: p.URL + "/v1/", APIKey: "text-key", Model: "text-model"},
		Image: Provider{BaseURL: p.URL + "/v1", APIKey: "image-key", Model: "image-model"},
		Audio: Provider{BaseURL: p.URL + "/v1", Model: "audio-model"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const pancakes = `{"name":"Pancakes","description":null,"recipe_yield":"4 servings","total_time":"PT30M","prep_time":null,"perform_time":null,
"ingredients":[{"title":"Batter","text":"250 g flour"},{"title":null,"text":"3 eggs"},{"title":null,"text":"  "}],
"instructions":[{"title":null,"text":"Mix."},{"title":null,"text":"Fry."}],"notes":[],
"nutrition":{"calories":250,"protein_content":"8","fat_content":null,"unknown":"x"}}`

func TestBuildRecipe(t *testing.T) {
	p := newProvider(t, func(string, map[string]any) (int, string) { return 200, chat(pancakes) })
	c := client(t, p)
	r, err := c.BuildRecipe(context.Background(), "the page", false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Pancakes" || r.Yield != "4 servings" || r.TotalTime != "PT30M" || r.Description != "" || r.Empty() {
		t.Fatalf("recipe: %+v", r)
	}
	if len(r.Ingredients) != 2 || r.Ingredients[0] != (Line{Title: "Batter", Text: "250 g flour"}) || len(r.Instructions) != 2 {
		t.Fatalf("lines: %+v", r)
	}
	if len(r.Nutrition) != 2 || r.Nutrition["calories"] != "250" || r.Nutrition["proteinContent"] != "8" {
		t.Fatalf("nutrition: %+v", r.Nutrition)
	}

	req := p.requests[0]
	if req["model"] != "text-model" {
		t.Errorf("model: %v", req["model"])
	}
	if got := p.headers[0].Get("Authorization"); got != "Bearer text-key" {
		t.Errorf("authorization: %q", got)
	}
	messages := req["messages"].([]any)
	system := messages[0].(map[string]any)
	if system["role"] != "system" || !strings.Contains(system["content"].(string), "transcribed recipe source") || strings.Contains(system["content"].(string), "The source is a video") {
		t.Errorf("system message: %v", system)
	}
	if user := messages[1].(map[string]any); user["content"] != "the page" {
		t.Errorf("user message: %v", user)
	}
	format := req["response_format"].(map[string]any)
	js := format["json_schema"].(map[string]any)
	if format["type"] != "json_schema" || js["name"] != "recipe" || js["strict"] != true {
		t.Errorf("response_format: %v", format)
	}
	if props := js["schema"].(map[string]any)["properties"].(map[string]any); props["ingredients"] == nil || props["nutrition"] == nil {
		t.Errorf("schema: %v", js["schema"])
	}

	if _, err := c.BuildRecipe(context.Background(), "the video", true); err != nil {
		t.Fatal(err)
	}
	if system := p.requests[1]["messages"].([]any)[0].(map[string]any)["content"].(string); !strings.Contains(system, "The source is a video") {
		t.Error("the video rules are not in the prompt")
	}
}

func TestBuildRecipeCutsLongText(t *testing.T) {
	p := newProvider(t, func(string, map[string]any) (int, string) { return 200, chat(`{"name":""}`) })
	r, err := client(t, p).BuildRecipe(context.Background(), strings.Repeat("é", MaxSourceChars+500), false)
	if err != nil || !r.Empty() {
		t.Fatalf("%+v, %v", r, err)
	}
	user := p.requests[0]["messages"].([]any)[1].(map[string]any)["content"].(string)
	if n := len([]rune(user)); n != MaxSourceChars {
		t.Fatalf("the model got %d characters", n)
	}
}

func TestAnswersThatAreNotClean(t *testing.T) {
	cases := map[string]string{
		"code fence":      "```json\n" + pancakes + "\n```",
		"sentence before": "Here is the recipe:\n" + pancakes,
		"lines as text":   `{"name":"Pancakes","ingredients":["250 g flour","3 eggs"],"instructions":["Mix.","Fry."]}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			p := newProvider(t, func(string, map[string]any) (int, string) { return 200, chat(content) })
			r, err := client(t, p).BuildRecipe(context.Background(), "x", false)
			if err != nil || r.Name != "Pancakes" || len(r.Ingredients) != 2 || len(r.Instructions) != 2 {
				t.Fatalf("%+v, %v", r, err)
			}
		})
	}
	t.Run("content in parts", func(t *testing.T) {
		raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{
			"content": []any{map[string]any{"type": "text", "text": pancakes}},
		}}}})
		p := newProvider(t, func(string, map[string]any) (int, string) { return 200, string(raw) })
		if r, err := client(t, p).BuildRecipe(context.Background(), "x", false); err != nil || r.Name != "Pancakes" {
			t.Fatalf("%+v, %v", r, err)
		}
	})
}

func TestErrors(t *testing.T) {
	choice := func(reason, content, refusal string) string {
		raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
			"finish_reason": reason, "message": map[string]any{"content": content, "refusal": refusal},
		}}})
		return string(raw)
	}
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"rate limit", 429, `{"error":"slow down"}`, ErrRateLimited},
		{"cut off", 200, choice("length", `{"name":"Pan`, ""), ErrCutOff},
		{"filter", 200, choice("content_filter", "", ""), ErrRefused},
		{"refusal", 200, choice("stop", "", "I cannot help with that."), ErrRefused},
		{"empty", 200, choice("stop", "", ""), ErrBadAnswer},
		{"no object", 200, chat("I found no recipe."), ErrBadAnswer},
		{"wrong types", 200, chat(`{"ingredients":"flour"}`), ErrBadAnswer},
		{"no choices", 200, `{"choices":[]}`, ErrBadAnswer},
		{"not JSON", 200, `<html>`, ErrBadAnswer},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newProvider(t, func(string, map[string]any) (int, string) { return c.status, c.body })
			if _, err := client(t, p).BuildRecipe(context.Background(), "x", false); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	t.Run("status 500", func(t *testing.T) {
		p := newProvider(t, func(string, map[string]any) (int, string) {
			return 500, "{\"error\": \"the model\n is on fire\"}"
		})
		_, err := client(t, p).BuildRecipe(context.Background(), "x", false)
		var failed *ProviderError
		if !errors.As(err, &failed) || failed.Status != 500 || failed.Detail != `{"error": "the model is on fire"}` {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("no server", func(t *testing.T) {
		p := newProvider(t, nil)
		c := client(t, p)
		p.Close()
		_, err := c.BuildRecipe(context.Background(), "x", false)
		var failed *ProviderError
		if !errors.As(err, &failed) || failed.Status != 0 {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("slow provider", func(t *testing.T) {
		release := make(chan struct{})
		p := newProvider(t, func(string, map[string]any) (int, string) { <-release; return 200, chat(pancakes) })
		defer close(release)
		c, err := New(Config{Text: Provider{BaseURL: p.URL, Model: "m"}, Timeout: 50 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.BuildRecipe(context.Background(), "x", false)
		var failed *ProviderError
		if !errors.As(err, &failed) || failed.Status != 0 {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("request cancelled", func(t *testing.T) {
		release := make(chan struct{})
		p := newProvider(t, func(string, map[string]any) (int, string) { <-release; return 200, chat(pancakes) })
		defer close(release)
		ctx, cancel := context.WithCancel(context.Background())
		go func() { time.Sleep(50 * time.Millisecond); cancel() }()
		if _, err := client(t, p).BuildRecipe(ctx, "x", false); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
}

// A server that does not know response_format with a schema gets the schema in the prompt.
func TestSchemaInPrompt(t *testing.T) {
	p := newProvider(t, func(_ string, body map[string]any) (int, string) {
		if body["response_format"] != nil {
			return 400, `{"error":"response_format.type must be text or json_object"}`
		}
		return 200, chat(pancakes)
	})
	c := client(t, p)
	for range 2 {
		if r, err := c.BuildRecipe(context.Background(), "x", false); err != nil || r.Name != "Pancakes" {
			t.Fatalf("%+v, %v", r, err)
		}
	}
	// The first call asks two times. The second call knows.
	if len(p.requests) != 3 {
		t.Fatalf("%d requests", len(p.requests))
	}
	last := p.requests[2]
	system := last["messages"].([]any)[0].(map[string]any)["content"].(string)
	if last["response_format"] != nil || !strings.Contains(system, `"recipe_yield"`) || !strings.Contains(system, "one JSON object") {
		t.Fatalf("the request without a schema: %v", last)
	}
}

func TestBadRequestStaysAnError(t *testing.T) {
	p := newProvider(t, func(string, map[string]any) (int, string) { return 400, `{"error":"no such model"}` })
	c := client(t, p)
	_, err := c.BuildRecipe(context.Background(), "x", false)
	var failed *ProviderError
	if !errors.As(err, &failed) || failed.Status != 400 || len(p.requests) != 2 {
		t.Fatalf("got %#v after %d requests", err, len(p.requests))
	}
	if c.noSchema.Load() {
		t.Fatal("a provider that refuses every request is not a provider without schemas")
	}
}

func TestReadImages(t *testing.T) {
	answer := `{"contains_recipe":true,"content":"# Pancakes\n250 g flour"}`
	p := newProvider(t, func(string, map[string]any) (int, string) { return 200, chat(answer) })
	c := client(t, p)
	images := []Image{{MIME: "image/jpeg", Data: []byte("one")}, {MIME: "image/png", Data: []byte("two")}}
	content, found, err := c.ReadImages(context.Background(), images)
	if err != nil || !found || content != "# Pancakes\n250 g flour" {
		t.Fatalf("%q, %v, %v", content, found, err)
	}
	req := p.requests[0]
	if req["model"] != "image-model" || p.headers[0].Get("Authorization") != "Bearer image-key" {
		t.Errorf("model %v, key %q", req["model"], p.headers[0].Get("Authorization"))
	}
	parts := req["messages"].([]any)[1].(map[string]any)["content"].([]any)
	if len(parts) != 3 || parts[0].(map[string]any)["type"] != "text" {
		t.Fatalf("parts: %v", parts)
	}
	if url := parts[1].(map[string]any)["image_url"].(map[string]any)["url"]; url != "data:image/jpeg;base64,b25l" {
		t.Errorf("first image: %v", url)
	}
	if url := parts[2].(map[string]any)["image_url"].(map[string]any)["url"]; url != "data:image/png;base64,dHdv" {
		t.Errorf("second image: %v", url)
	}

	answer = `{"contains_recipe":false,"content":""}`
	if _, found, err := c.ReadImages(context.Background(), images[:1]); err != nil || found {
		t.Fatalf("no recipe: %v, %v", found, err)
	}
	if _, _, err := c.ReadImages(context.Background(), nil); err == nil {
		t.Fatal("no images must be an error")
	}
	if _, _, err := c.ReadImages(context.Background(), make([]Image, MaxImages+1)); err == nil {
		t.Fatal("too many images must be an error")
	}
}

func TestParseIngredients(t *testing.T) {
	p := newProvider(t, func(_ string, body map[string]any) (int, string) {
		user := body["messages"].([]any)[1].(map[string]any)["content"].(string)
		n := strings.Count(user, "\n")
		items := make([]string, n)
		for i := range items {
			items[i] = `{"quantity":"1,5","unit":"cup","food":"flour","note":null}`
		}
		if n == 2 {
			items = []string{`{"quantity":2,"unit":null,"food":"egg","note":"large"}`, `{"quantity":0,"unit":null,"food":null,"note":"salt to taste"}`}
		}
		return 200, chat(`{"ingredients":[` + strings.Join(items, ",") + `]}`)
	})
	c := client(t, p)
	got, err := c.ParseIngredients(context.Background(), []string{"2 large  eggs", "salt to taste"})
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if got[0].Quantity == nil || *got[0].Quantity != 2 || got[0].Food != "egg" || got[0].Note != "large" || got[0].Unit != "" {
		t.Errorf("first: %+v", got[0])
	}
	if got[1].Quantity != nil || got[1].Note != "salt to taste" {
		t.Errorf("second: %+v", got[1])
	}
	if user := p.requests[0]["messages"].([]any)[1].(map[string]any)["content"]; user != "1. 2 large eggs\n2. salt to taste\n" {
		t.Errorf("the list for the model: %q", user)
	}

	// More lines than one request takes.
	many := make([]string, ingredientChunk+5)
	for i := range many {
		many[i] = "1 1/2 cups flour"
	}
	got, err = c.ParseIngredients(context.Background(), many)
	if err != nil || len(got) != len(many) || len(p.requests) != 3 {
		t.Fatalf("%d items, %d requests, %v", len(got), len(p.requests), err)
	}
	if q := got[len(got)-1].Quantity; q == nil || *q != 1.5 {
		t.Errorf("a quantity as text: %v", q)
	}
}

func TestParseIngredientsWrongCount(t *testing.T) {
	p := newProvider(t, func(string, map[string]any) (int, string) {
		return 200, chat(`{"ingredients":[{"quantity":1,"unit":null,"food":"egg","note":null}]}`)
	})
	if _, err := client(t, p).ParseIngredients(context.Background(), []string{"1 egg", "2 eggs"}); !errors.Is(err, ErrBadAnswer) {
		t.Fatalf("got %v", err)
	}
}

func TestSpeech(t *testing.T) {
	p := newProvider(t, func(path string, _ map[string]any) (int, string) {
		if path != "/v1/audio/transcriptions" {
			return 404, `{}`
		}
		return 200, `{"text":" Mix the flour and the eggs. "}`
	})
	c := client(t, p)
	got, err := c.Speech(context.Background(), "audio.m4a", strings.NewReader("sound"))
	if err != nil || got != "Mix the flour and the eggs." {
		t.Fatalf("%q, %v", got, err)
	}
	req := p.requests[0]
	if req["model"] != "audio-model" || req["file"] != "sound" || req["fileName"] != "audio.m4a" {
		t.Errorf("request: %v", req)
	}
	if got := p.headers[0].Get("Authorization"); got != "" {
		t.Errorf("a provider without a key got %q", got)
	}
}

func TestRoles(t *testing.T) {
	var none *Client
	if none.CanText() || none.CanImages() || none.CanAudio() {
		t.Fatal("a nil client can do nothing")
	}
	if _, err := none.BuildRecipe(context.Background(), "x", false); !errors.Is(err, ErrOff) {
		t.Fatalf("got %v", err)
	}
	if _, _, err := none.ReadImages(context.Background(), []Image{{}}); !errors.Is(err, ErrOff) {
		t.Fatalf("got %v", err)
	}
	if _, err := none.ParseIngredients(context.Background(), []string{"x"}); !errors.Is(err, ErrOff) {
		t.Fatalf("got %v", err)
	}
	if _, err := none.Speech(context.Background(), "a.mp3", strings.NewReader("")); !errors.Is(err, ErrOff) {
		t.Fatalf("got %v", err)
	}
	// Pictures need the text model too: it makes the recipe from what the image model read.
	c, err := New(Config{Image: Provider{BaseURL: "http://localhost:1", Model: "vision"}})
	if err != nil || c.CanImages() || c.CanText() {
		t.Fatalf("images without text: %v", err)
	}
	for _, bad := range []string{"", "localhost:11434", "ftp://host/v1", "http://user:pass@host/v1"} {
		if _, err := New(Config{Text: Provider{BaseURL: bad, Model: "m"}}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	// A role without a model is off, and its address is not examined.
	if c, err := New(Config{Text: Provider{BaseURL: "nonsense"}}); err != nil || c.CanText() {
		t.Fatalf("no model: %v", err)
	}
}

// A redirect must not carry the key and the recipe to a different server.
func TestNoRedirects(t *testing.T) {
	other := newProvider(t, func(string, map[string]any) (int, string) { return 200, chat(pancakes) })
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer front.Close()
	c, err := New(Config{Text: Provider{BaseURL: front.URL, APIKey: "key", Model: "m"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.BuildRecipe(context.Background(), "x", false)
	var failed *ProviderError
	if !errors.As(err, &failed) || failed.Status != http.StatusTemporaryRedirect || len(other.requests) != 0 {
		t.Fatalf("got %#v, the other server got %d requests", err, len(other.requests))
	}
}
