package connect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// DeviceLogin signs in through the browser: it asks CommitX for a code, shows it (and opens the page when it can), then waits until the
// agency owner approves it and returns the new API key. say receives the lines meant for the person at the terminal.
func DeviceLogin(ctx context.Context, base string, say func(string), open bool) (string, error) {
	host, _ := os.Hostname()
	var start struct {
		DeviceCode string  `json:"device_code"`
		UserCode   string  `json:"user_code"`
		URL        string  `json:"verification_url"`
		Interval   float64 `json:"interval"`
		ExpiresIn  float64 `json:"expires_in"`
	}
	if code, err := postJSON(ctx, base+"/v1/device/code", map[string]any{"name": "commitx-connect " + host}, &start); err != nil || code != 200 {
		return "", fmt.Errorf("could not start the sign-in (%v %d)", err, code)
	}
	say("Open " + start.URL)
	say("and approve the code " + start.UserCode + " (sign in first if asked).")
	if open {
		openBrowser(start.URL)
	}
	wait := time.Duration(start.Interval * float64(time.Second))
	if wait <= 0 {
		wait = 3 * time.Second
	}
	deadline := time.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(wait):
		}
		var tok struct {
			Key string `json:"key"`
		}
		code, err := postJSON(ctx, base+"/v1/device/token", map[string]any{"device_code": start.DeviceCode}, &tok)
		switch {
		case err != nil:
			continue // a network blip: keep waiting
		case code == 200 && tok.Key != "":
			return tok.Key, nil
		case code == 428 || code == 429:
			continue
		default:
			return "", errors.New("the sign-in expired; run login again")
		}
	}
	return "", errors.New("the sign-in timed out; run login again")
}

func postJSON(ctx context.Context, url string, in, out any) (int, error) {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = json.Unmarshal(body, out)
	return resp.StatusCode, nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
