package connect

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCommitX answers the MCP calls the connector makes and records what was pushed.
func fakeCommitX(t *testing.T, pushed *map[string]any) *httptest.Server {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "index.html", Typeflag: tar.TypeReg, Mode: 0o644, Size: 5})
	_, _ = tw.Write([]byte("hello"))
	_ = tw.Close()
	_ = zw.Close()
	archive := base64.StdEncoding.EncodeToString(buf.Bytes())
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cx_test" {
			w.WriteHeader(401)
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Name string         `json:"name"`
				Args map[string]any `json:"arguments"`
			} `json:"params"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		var result any
		switch req.Method {
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "list_apps"}, map[string]any{"name": "get_app_source"}, map[string]any{"name": "push_app_source"}}}
		case "tools/call":
			text := `{"apps":[]}`
			switch req.Params.Name {
			case "get_app_source":
				text = `{"archive":"` + archive + `"}`
			case "push_app_source":
				*pushed = req.Params.Args
				text = `{"saved":true,"version":"abc"}`
			}
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
}

func ask(t *testing.T, s *Server, method string, params any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(string(b)+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var res struct {
		Result map[string]any `json:"result"`
		Error  any            `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.Error != nil {
		t.Fatalf("%s: %s", method, out.String())
	}
	return res.Result
}

func toolText(res map[string]any) string {
	return res["content"].([]any)[0].(map[string]any)["text"].(string)
}

func TestConnectorToolsPullPush(t *testing.T) {
	var pushed map[string]any
	srv := fakeCommitX(t, &pushed)
	defer srv.Close()
	s := NewServer(NewRemote(Config{URL: srv.URL, Key: "cx_test"}), "test")

	tools := ask(t, s, "tools/list", nil)["tools"].([]any)
	names := map[string]bool{}
	for _, x := range tools {
		names[x.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"list_apps", "app_pull", "app_push", "app_run_tests", "app_preview"} {
		if !names[want] {
			t.Errorf("tool %s missing: %v", want, names)
		}
	}
	if names["get_app_source"] || names["push_app_source"] {
		t.Error("the raw source tools must be replaced by app_pull / app_push")
	}
	if got := toolText(ask(t, s, "tools/call", map[string]any{"name": "list_apps"})); got != `{"apps":[]}` {
		t.Fatalf("passthrough: %s", got)
	}

	dir := filepath.Join(t.TempDir(), "app")
	pull := ask(t, s, "tools/call", map[string]any{"name": "app_pull", "arguments": map[string]any{"app_id": "slot-aaaaaa03", "dir": dir}})
	if pull["isError"] == true {
		t.Fatalf("pull: %v", pull)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index.html")); string(b) != "hello" {
		t.Fatalf("pulled file: %q", b)
	}
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("changed"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1"), 0o600)
	_ = os.MkdirAll(filepath.Join(dir, "node_modules", "x"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "node_modules", "x", "i.js"), []byte("x"), 0o644)
	push := ask(t, s, "tools/call", map[string]any{"name": "app_push", "arguments": map[string]any{"app_id": "slot-aaaaaa03", "dir": dir, "message": "edit"}})
	if push["isError"] == true {
		t.Fatalf("push: %v", push)
	}
	raw, _ := base64.StdEncoding.DecodeString(pushed["archive"].(string))
	zr, _ := gzip.NewReader(bytes.NewReader(raw))
	tr := tar.NewReader(zr)
	var files []string
	for {
		hd, err := tr.Next()
		if err != nil {
			break
		}
		files = append(files, hd.Name)
	}
	if len(files) != 1 || files[0] != "index.html" {
		t.Fatalf("pushed files %v: secrets, .git and dependencies must stay home", files)
	}
}

func TestUnpackRefusesEscapes(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "../evil", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	_ = zw.Close()
	if _, err := Unpack(buf.Bytes(), t.TempDir()); err == nil {
		t.Fatal("escaping path accepted")
	}
}

func TestBadKeyIsAPlainError(t *testing.T) {
	srv := fakeCommitX(t, new(map[string]any))
	defer srv.Close()
	_, _, err := NewRemote(Config{URL: srv.URL, Key: "wrong"}).Tool(context.Background(), "list_apps", nil)
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("err = %v", err)
	}
}

func TestDeviceLoginWaitsForApproval(t *testing.T) {
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/device/code":
			_, _ = w.Write([]byte(`{"device_code":"d","user_code":"BCDF-GHJK","verification_url":"https://x/connect?code=BCDF-GHJK","interval":0.01,"expires_in":5}`))
		case "/v1/device/token":
			polls++
			if polls < 3 {
				w.WriteHeader(428)
				return
			}
			_, _ = w.Write([]byte(`{"key":"cx_abc"}`))
		}
	}))
	defer srv.Close()
	var said []string
	key, err := DeviceLogin(context.Background(), srv.URL, func(s string) { said = append(said, s) }, false)
	if err != nil || key != "cx_abc" || polls != 3 || !strings.Contains(strings.Join(said, " "), "BCDF-GHJK") {
		t.Fatalf("key=%q err=%v polls=%d said=%v", key, err, polls, said)
	}
}
