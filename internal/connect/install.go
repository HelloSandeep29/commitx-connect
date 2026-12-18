package connect

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const codexBlock = "\n[mcp_servers.commitx]\ncommand = %q\nargs = [\"mcp\"]\n"

// InstallClaude registers the connector with Claude Code for the user (all projects): `claude mcp add`.
func InstallClaude(self string) (string, error) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return "", errors.New("Claude Code (`claude`) was not found on this machine")
	}
	_ = exec.Command(claude, "mcp", "remove", "commitx", "--scope", "user").Run() // so a second install replaces the first
	out, err := exec.Command(claude, "mcp", "add", "--scope", "user", "commitx", "--", self, "mcp").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("claude mcp add failed: %s", strings.TrimSpace(string(out)))
	}
	return "Claude Code: added the CommitX tools (user scope).", nil
}

// InstallCodex adds the connector to Codex's config (~/.codex/config.toml, or $CODEX_HOME).
func InstallCodex(self string) (string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home = filepath.Join(h, ".codex")
	}
	p := filepath.Join(home, "config.toml")
	b, _ := os.ReadFile(p)
	if bytes.Contains(b, []byte("[mcp_servers.commitx]")) {
		return "Codex: the CommitX tools were already added.", nil
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	b = append(b, []byte(fmt.Sprintf(codexBlock, self))...)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return "", err
	}
	return "Codex: added the CommitX tools to " + p + ".", nil
}
