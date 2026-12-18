package connect

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"sync"
)

// Server is the stdio MCP server the agent starts: CommitX's own tools (passed through) plus the local ones.
type Server struct {
	Remote  *Remote
	Version string
	locals  map[string]localTool
	hidden  map[string]bool // CommitX tools the local ones replace
	wmu     sync.Mutex
}

// NewServer builds the server for a signed-in user.
func NewServer(r *Remote, version string) *Server {
	s := &Server{Remote: r, Version: version, locals: map[string]localTool{}, hidden: map[string]bool{"get_app_source": true, "push_app_source": true}}
	for _, t := range localTools() {
		s.locals[t.Name] = t
	}
	return s
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (s *Server) send(w io.Writer, id json.RawMessage, result any, code int, msg string) {
	m := map[string]any{"jsonrpc": "2.0", "id": id}
	if code != 0 {
		m["error"] = map[string]any{"code": code, "message": msg}
	} else {
		m["result"] = result
	}
	b, _ := json.Marshal(m)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_, _ = w.Write(append(b, '\n'))
}

// Serve reads newline-delimited JSON-RPC from in until it closes.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	defer StopPreviews()
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var wg sync.WaitGroup
	for sc.Scan() {
		var req request
		if json.Unmarshal(sc.Bytes(), &req) != nil || req.Method == "" {
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue // a notification
		}
		wg.Add(1)
		go func() { defer wg.Done(); s.handle(ctx, out, req) }()
	}
	wg.Wait()
	return sc.Err()
}

func (s *Server) handle(ctx context.Context, w io.Writer, req request) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		s.send(w, req.ID, map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "commitx", "version": s.Version},
			"instructions": "CommitX tools. To change an app's code: app_pull, edit the files with your own tools, app_run_tests, app_push, then deploy_app. " +
				"list_apps / create_app start a project; get_portal_link hands it to the client."}, 0, "")
	case "ping":
		s.send(w, req.ID, map[string]any{}, 0, "")
	case "tools/list":
		s.toolsList(ctx, w, req)
	case "tools/call":
		s.toolsCall(ctx, w, req)
	default:
		s.send(w, req.ID, nil, -32601, "Method not found.")
	}
}

func (s *Server) toolsList(ctx context.Context, w io.Writer, req request) {
	raw, err := s.Remote.Call(ctx, "tools/list", map[string]any{})
	if err != nil {
		s.send(w, req.ID, nil, -32000, err.Error())
		return
	}
	var res struct {
		Tools []map[string]any `json:"tools"`
	}
	_ = json.Unmarshal(raw, &res)
	tools := []any{}
	for _, t := range res.Tools {
		if n, _ := t["name"].(string); !s.hidden[n] {
			tools = append(tools, t)
		}
	}
	for _, name := range []string{"app_pull", "app_push", "app_run_tests", "app_preview", "app_preview_stop"} {
		lt := s.locals[name]
		tools = append(tools, map[string]any{"name": lt.Name, "description": lt.Desc, "inputSchema": lt.Schema})
	}
	s.send(w, req.ID, map[string]any{"tools": tools}, 0, "")
}

func (s *Server) toolsCall(ctx context.Context, w io.Writer, req request) {
	var p struct {
		Name string         `json:"name"`
		Args map[string]any `json:"arguments"`
	}
	if json.Unmarshal(req.Params, &p) != nil {
		s.send(w, req.ID, nil, -32602, "Invalid params.")
		return
	}
	if p.Args == nil {
		p.Args = map[string]any{}
	}
	reply := func(text string, isErr bool) {
		s.send(w, req.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isErr}, 0, "")
	}
	if lt, ok := s.locals[p.Name]; ok {
		out, err := lt.Run(ctx, s, p.Args)
		if err != nil {
			reply(err.Error(), true)
			return
		}
		b, _ := json.Marshal(out)
		reply(string(b), false)
		return
	}
	if s.hidden[p.Name] {
		s.send(w, req.ID, nil, -32602, "Unknown tool.")
		return
	}
	text, isErr, err := s.Remote.Tool(ctx, p.Name, p.Args)
	if err != nil {
		reply(err.Error(), true)
		return
	}
	reply(text, isErr)
}
