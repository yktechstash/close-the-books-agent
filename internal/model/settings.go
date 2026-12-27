package model

import "cmp"

// Settings returns the model that the settings name. CLOUDFLARE_ACCOUNT is
// enough for Cloudflare's free models, with the token in MODEL_KEY. MODEL_URL is
// for any other server. Without either, the model is always away.
func Settings(get func(string) string) Model {
	m := Model{URL: get("MODEL_URL"), Name: get("MODEL_NAME"), Key: get("MODEL_KEY")}
	if account := get("CLOUDFLARE_ACCOUNT"); m.URL == "" && account != "" {
		m.URL = "https://api.cloudflare.com/client/v4/accounts/" + account + "/ai/v1"
		m.Name = cmp.Or(m.Name, "@cf/qwen/qwen3-30b-a3b-fp8")
	}
	return m
}
