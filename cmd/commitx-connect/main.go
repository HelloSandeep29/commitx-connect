// Command commitx-connect is the CommitX connector: install it on your machine, sign in with an API key, and your own Claude Code
// or Codex gets the CommitX tools. docs/connect.md
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/HelloSandeep29/commitx-connect/internal/connect"
)

const version = "1.0.0"

const usage = `commitx-connect: use your own Claude Code or Codex on CommitX projects.

  commitx-connect login [--key cx_...] [--url https://app.commitx.dev]   sign in through your browser (or save an API key)
  commitx-connect install [claude|codex|all]                             add the CommitX tools to your agent (default: all found)
  commitx-connect whoami                                                 check the key and show your plan usage
  commitx-connect mcp                                                    the tool server your agent starts (you do not run it)
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "login":
		err = login(ctx, os.Args[2:])
	case "install":
		err = install(os.Args[2:])
	case "whoami":
		err = whoami(ctx)
	case "mcp":
		err = serve(ctx)
	case "version", "--version":
		fmt.Println("commitx-connect", version)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "commitx-connect:", err)
		os.Exit(1)
	}
}

func login(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	key := fs.String("key", "", "an API key (default: $COMMITX_API_KEY; without one you sign in through the browser)")
	url := fs.String("url", "", "CommitX address (default "+connect.DefaultURL+")")
	noOpen := fs.Bool("no-browser", false, "print the link, do not open it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := connect.Config{URL: strings.TrimRight(*url, "/"), Key: *key}
	if cfg.URL == "" {
		cfg.URL = connect.DefaultURL
	}
	if cfg.Key == "" {
		cfg.Key = os.Getenv("COMMITX_API_KEY")
	}
	if cfg.Key == "" {
		k, err := connect.DeviceLogin(ctx, cfg.URL, func(s string) { fmt.Println(s) }, !*noOpen)
		if err != nil {
			return err
		}
		cfg.Key = k
	}
	if !strings.HasPrefix(cfg.Key, "cx_") {
		return fmt.Errorf("that does not look like a CommitX API key (it starts with cx_)")
	}
	if err := connect.Save(cfg); err != nil {
		return err
	}
	fmt.Println("Signed in. Next: commitx-connect install")
	return nil
}

func install(args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	want := "all"
	if len(args) > 0 {
		want = args[0]
	}
	done := 0
	for _, t := range []struct {
		name string
		run  func(string) (string, error)
	}{{"claude", connect.InstallClaude}, {"codex", connect.InstallCodex}} {
		if want != "all" && want != t.name {
			continue
		}
		msg, err := t.run(self)
		if err != nil {
			if want == "all" {
				fmt.Println("skipped:", err)
				continue
			}
			return err
		}
		fmt.Println(msg)
		done++
	}
	if done == 0 {
		return fmt.Errorf("nothing was set up; install Claude Code or Codex first")
	}
	fmt.Println("Restart your agent, then ask it: \"list my CommitX apps\".")
	return nil
}

func whoami(ctx context.Context) error {
	cfg, err := connect.Load()
	if err != nil {
		return err
	}
	text, isErr, err := connect.NewRemote(cfg).Tool(ctx, "get_usage", map[string]any{})
	if err != nil {
		return err
	}
	if isErr {
		return fmt.Errorf("%s", text)
	}
	fmt.Println(cfg.URL, "-", text)
	return nil
}

func serve(ctx context.Context) error {
	cfg, err := connect.Load()
	if err != nil {
		return err
	}
	return connect.NewServer(connect.NewRemote(cfg), version).Serve(ctx, os.Stdin, os.Stdout)
}
