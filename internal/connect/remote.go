package connect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Remote speaks MCP (JSON-RPC over HTTPS) to CommitX with the user's API key.
type Remote struct {
	Cfg  Config
	HTTP *http.Client
	id   int
}

// NewRemote makes a client with a sane timeout.
func NewRemote(c Config) *Remote {
	return &Remote{Cfg: c, HTTP: &http.Client{Timeout: 2 * time.Minute}}
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Call sends one JSON-RPC request and returns the result.
func (r *Remote) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	r.id++
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": r.id, "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Cfg.URL+"/mcp", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.Cfg.Key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach CommitX: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, errors.New("CommitX refused the API key: check it with `commitx-connect login`")
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(b, &out) != nil {
		return nil, fmt.Errorf("CommitX answered %d", resp.StatusCode)
	}
	if out.Error != nil {
		return nil, errors.New(out.Error.Message)
	}
	return out.Result, nil
}

// Tool calls one CommitX tool and returns its JSON text and whether it is an error.
func (r *Remote) Tool(ctx context.Context, name string, args map[string]any) (string, bool, error) {
	raw, err := r.Call(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return "", true, err
	}
	var res struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if json.Unmarshal(raw, &res) != nil || len(res.Content) == 0 {
		return "", true, errors.New("unexpected answer from CommitX")
	}
	return res.Content[0].Text, res.IsError, nil
}
