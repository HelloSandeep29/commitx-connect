// Package connect is the CommitX connector: it runs on an agency's own machine, signs in with a CommitX API key and gives the
// agency's own coding agent (Claude Code, Codex) the CommitX tools over MCP. The agent and its subscription stay on that machine.
package connect

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DefaultURL is where the CommitX API lives.
const DefaultURL = "https://app.commitx.dev"

// Config is what login saves: the API address and the key (the file is private to the user, mode 0600).
type Config struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

// ConfigPath is ~/.config/commitx/connect.json, or $COMMITX_CONFIG.
func ConfigPath() string {
	if p := os.Getenv("COMMITX_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "commitx", "connect.json")
}

// Load reads the saved sign-in; COMMITX_API_KEY and COMMITX_URL win over the file.
func Load() (Config, error) {
	var c Config
	if b, err := os.ReadFile(ConfigPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if v := os.Getenv("COMMITX_API_KEY"); v != "" {
		c.Key = v
	}
	if v := os.Getenv("COMMITX_URL"); v != "" {
		c.URL = v
	}
	if c.URL == "" {
		c.URL = DefaultURL
	}
	c.URL = strings.TrimRight(c.URL, "/")
	if c.Key == "" {
		return c, errors.New("not signed in: run `commitx-connect login`")
	}
	return c, nil
}

// Save writes the sign-in, private to the user.
func Save(c Config) error {
	p := ConfigPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(p, b, 0o600)
}
