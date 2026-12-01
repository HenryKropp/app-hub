package workspace

import "encoding/json"

// appManifest is the web app manifest of one company (ADR 054): what the
// browser needs to install the Ziv as an app. Each company is its own app,
// opening straight into that company; the principal one is just "Ziv".
func appManifest(slug, name string) []byte {
	base, title := "", "Ziv"
	if slug != "principal" {
		base = "/w/" + slug
		if name != "" {
			title = "Ziv · " + name
		}
	}
	type icon struct {
		Src     string `json:"src"`
		Sizes   string `json:"sizes"`
		Type    string `json:"type"`
		Purpose string `json:"purpose,omitempty"`
	}
	b, _ := json.Marshal(struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		ShortName       string `json:"short_name"`
		Description     string `json:"description"`
		Lang            string `json:"lang"`
		StartURL        string `json:"start_url"`
		Scope           string `json:"scope"`
		Display         string `json:"display"`
		BackgroundColor string `json:"background_color"`
		ThemeColor      string `json:"theme_color"`
		Icons           []icon `json:"icons"`
	}{
		ID:              base + "/",
		Name:            title,
		ShortName:       "Ziv",
		Description:     "Os apps da sua empresa, num lugar só.",
		Lang:            "pt-BR",
		StartURL:        base + "/",
		Scope:           base + "/",
		Display:         "standalone",
		BackgroundColor: "#ffffff",
		ThemeColor:      "#ffffff",
		Icons: []icon{
			{Src: "/icons/ziv-192.png", Sizes: "192x192", Type: "image/png"},
			{Src: "/icons/ziv-512.png", Sizes: "512x512", Type: "image/png"},
			{Src: "/icons/ziv-maskable-512.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
		},
	})
	return b
}
