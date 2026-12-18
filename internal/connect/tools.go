package connect

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// localTool is a tool that works on the user's own machine (their files, their test runner, their dev server); the rest of the
// tools are CommitX's own and are passed through to the API.
type localTool struct {
	Name, Desc string
	Schema     map[string]any
	Run        func(ctx context.Context, s *Server, a map[string]any) (any, error)
}

func obj(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func argS(a map[string]any, k string) string { s, _ := a[k].(string); return s }

func dirArg(a map[string]any, app string) string {
	if d := argS(a, "dir"); d != "" {
		return d
	}
	return app
}

func localTools() []localTool {
	return []localTool{
		{"app_pull", "Download a CommitX app's code into a folder on this machine (default ./<app_id>) so you can change it with your own tools. Run it once per app, then edit, test, and call app_push.",
			obj([]string{"app_id"}, map[string]any{"app_id": str("App id from list_apps."), "dir": str("Folder to put the code in (default ./<app_id>).")}), toolPull},
		{"app_push", "Send this machine's copy of the app back to CommitX (saved, not live). Then call deploy_app to put it live.",
			obj([]string{"app_id"}, map[string]any{"app_id": str("App id."), "dir": str("The app's folder (default ./<app_id>)."), "message": str("Short note about the change.")}), toolPush},
		{"app_run_tests", "Run the app's tests on this machine: `npm test` when package.json has a test script, `go test ./...` for a Go module. Returns pass or fail and the end of the output.",
			obj([]string{"app_id"}, map[string]any{"app_id": str("App id."), "dir": str("The app's folder (default ./<app_id>).")}), toolTests},
		{"app_preview", "Start the app's dev server on this machine and return its local address to open in a browser. Stop it with app_preview_stop.",
			obj([]string{"app_id"}, map[string]any{"app_id": str("App id."), "dir": str("The app's folder (default ./<app_id>).")}), toolPreview},
		{"app_preview_stop", "Stop the dev server started by app_preview.",
			obj([]string{"app_id"}, map[string]any{"app_id": str("App id.")}), toolPreviewStop},
	}
}

func toolPull(ctx context.Context, s *Server, a map[string]any) (any, error) {
	app := argS(a, "app_id")
	dir := dirArg(a, app)
	text, isErr, err := s.Remote.Tool(ctx, "get_app_source", map[string]any{"app_id": app})
	if err != nil || isErr {
		return nil, remoteErr(text, err)
	}
	var out struct {
		Archive string `json:"archive"`
	}
	raw, derr := base64.StdEncoding.DecodeString("")
	if json.Unmarshal([]byte(text), &out) == nil {
		raw, derr = base64.StdEncoding.DecodeString(out.Archive)
	}
	if derr != nil || len(raw) == 0 {
		return nil, errors.New("CommitX sent no code for this app")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	n, err := Unpack(raw, dir)
	if err != nil {
		return nil, err
	}
	abs, _ := filepath.Abs(dir)
	if _, e := exec.LookPath("git"); e == nil { // a local git history lets the agent see what it changed
		if _, e := os.Stat(filepath.Join(dir, ".git")); e != nil {
			_ = exec.Command("git", "-C", dir, "init", "-q").Run()
			_ = exec.Command("git", "-C", dir, "add", "-A").Run()
			_ = exec.Command("git", "-C", dir, "-c", "user.name=commitx", "-c", "user.email=connect@commitx.dev", "commit", "-qm", "as downloaded").Run()
		}
	}
	return map[string]any{"app_id": app, "dir": abs, "files": n}, nil
}

func toolPush(ctx context.Context, s *Server, a map[string]any) (any, error) {
	app := argS(a, "app_id")
	raw, files, err := Pack(dirArg(a, app))
	if err != nil {
		return nil, err
	}
	text, isErr, err := s.Remote.Tool(ctx, "push_app_source", map[string]any{"app_id": app, "archive": base64.StdEncoding.EncodeToString(raw), "message": argS(a, "message")})
	if err != nil || isErr {
		return nil, remoteErr(text, err)
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(text), &out)
	out["sent_files"] = files
	return out, nil
}

func remoteErr(text string, err error) error {
	if err != nil {
		return err
	}
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(text), &e) == nil && e.Error != "" {
		return errors.New(e.Error)
	}
	return errors.New(text)
}

func tail(b []byte, n int) string {
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return strings.TrimSpace(string(b))
}

func toolTests(ctx context.Context, s *Server, a map[string]any) (any, error) {
	dir := dirArg(a, argS(a, "app_id"))
	var cmd *exec.Cmd
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	switch {
	case hasTestScript(dir):
		cmd = exec.CommandContext(ctx, "npm", "test", "--silent")
	case fileExists(filepath.Join(dir, "go.mod")):
		cmd = exec.CommandContext(ctx, "go", "test", "./...")
	default:
		return map[string]any{"ran": false, "message": "No test command found (no npm test script, no go.mod)."}, nil
	}
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return map[string]any{"ran": true, "passed": err == nil, "output_tail": tail(out.Bytes(), 4000)}, nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func hasTestScript(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var p struct {
		Scripts map[string]string `json:"scripts"`
	}
	return json.Unmarshal(b, &p) == nil && p.Scripts["test"] != ""
}

var localURL = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|\[::1\]):\d+[^\s]*`)

var previews = struct {
	sync.Mutex
	m map[string]*exec.Cmd
}{m: map[string]*exec.Cmd{}}

func toolPreview(ctx context.Context, s *Server, a map[string]any) (any, error) {
	app := argS(a, "app_id")
	dir := dirArg(a, app)
	if !fileExists(filepath.Join(dir, "package.json")) {
		return nil, errors.New("this app has no package.json; start its dev server yourself")
	}
	toolPreviewStopQuiet(app)
	cmd := exec.Command("npm", "run", "dev")
	cmd.Dir = dir
	pr, pw, _ := os.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	setGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pw.Close()
	previews.Lock()
	previews.m[app] = cmd
	previews.Unlock()
	found := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(pr)
		sent := false
		for sc.Scan() {
			if u := localURL.FindString(sc.Text()); u != "" && !sent {
				sent = true
				found <- u
			}
		}
	}()
	select {
	case u := <-found:
		return map[string]any{"app_id": app, "url": u, "note": "Open this address in a browser. It runs on this machine only."}, nil
	case <-time.After(45 * time.Second):
		toolPreviewStopQuiet(app)
		return nil, errors.New("the dev server did not print an address within 45 seconds")
	case <-ctx.Done():
		toolPreviewStopQuiet(app)
		return nil, ctx.Err()
	}
}

func toolPreviewStopQuiet(app string) bool {
	previews.Lock()
	cmd := previews.m[app]
	delete(previews.m, app)
	previews.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	killGroup(cmd)
	go func() { _ = cmd.Wait() }()
	return true
}

func toolPreviewStop(_ context.Context, _ *Server, a map[string]any) (any, error) {
	return map[string]any{"stopped": toolPreviewStopQuiet(argS(a, "app_id"))}, nil
}

// StopPreviews ends every dev server this connector started.
func StopPreviews() {
	previews.Lock()
	apps := make([]string, 0, len(previews.m))
	for a := range previews.m {
		apps = append(apps, a)
	}
	previews.Unlock()
	for _, a := range apps {
		toolPreviewStopQuiet(a)
	}
}
