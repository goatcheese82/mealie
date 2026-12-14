package config

import "testing"

func TestAI(t *testing.T) {
	c := Config{AIBaseURL: "https://api.example/v1", AIAPIKey: "main-key", AIModel: "text"}
	text, image, audio := c.AI()
	if text.BaseURL != "https://api.example/v1" || text.APIKey != "main-key" || text.Model != "text" {
		t.Errorf("text: %+v", text)
	}
	// No image model and no speech model: the roles are off.
	if image.Model != "" || audio.Model != "" {
		t.Errorf("image %+v, audio %+v", image, audio)
	}

	// The other models use the address and the key of the text model.
	c.AIImageModel, c.AIAudioModel = "vision", "whisper"
	_, image, audio = c.AI()
	if image.BaseURL != c.AIBaseURL || image.APIKey != "main-key" || image.Model != "vision" {
		t.Errorf("image: %+v", image)
	}
	if audio.BaseURL != c.AIBaseURL || audio.APIKey != "main-key" || audio.Model != "whisper" {
		t.Errorf("audio: %+v", audio)
	}

	// A model at another provider never gets the key of the text model.
	c.AIAudioBaseURL = "http://whisper.lan:9000/v1"
	c.AIImageBaseURL, c.AIImageAPIKey = "https://vision.example/v1", "vision-key"
	_, image, audio = c.AI()
	if audio.BaseURL != "http://whisper.lan:9000/v1" || audio.APIKey != "" {
		t.Errorf("audio at another provider: %+v", audio)
	}
	if image.BaseURL != "https://vision.example/v1" || image.APIKey != "vision-key" {
		t.Errorf("image at another provider: %+v", image)
	}

	// A key of its own at the same provider.
	c = Config{AIBaseURL: "https://api.example/v1", AIAPIKey: "main-key", AIModel: "text", AIImageModel: "vision", AIImageAPIKey: "second-key"}
	if _, image, _ = c.AI(); image.APIKey != "second-key" || image.BaseURL != c.AIBaseURL {
		t.Errorf("image with its own key: %+v", image)
	}
}
