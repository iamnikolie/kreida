package cmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	dataview "github.com/iamnikolie/kreida/internal/views"
	"github.com/spf13/cobra"
)

func newAppCmd(a *App) *cobra.Command {
	var out, session, response, resume string
	var wait, watch, check, commands bool
	var bindings string
	var timeout time.Duration
	c := &cobra.Command{Use: "app [spec.yaml|-]", Short: "Compose an interactive workspace from data and widgets", Args: cobra.MaximumNArgs(1), RunE: func(c *cobra.Command, args []string) error {
		path := "-"
		if len(args) == 1 {
			path = args[0]
		}
		if watch && path == "-" {
			return errors.New("--watch needs a file")
		}
		if wait && watch || (wait || watch) && (out != "" || check || timeout <= 0) || check && out != "" {
			return errors.New("choose --check, --out, --watch or --wait and a positive timeout")
		}
		mode := "file"
		if wait {
			mode = "wait"
		} else if watch {
			mode = "watch"
		}
		m, err := loadBindings(bindings, commands, watch)
		if err != nil {
			return err
		}
		if m != nil && !wait && !watch && !check && response == "" {
			dest := out
			if dest == "" {
				dest = "app.html"
			}
			if st, e := os.Stat(dest); e == nil {
				inputs := []string{bindings}
				for _, s := range m.Sources {
					inputs = append(inputs, s.File)
				}
				for _, in := range inputs {
					if info, e := os.Stat(in); e == nil && os.SameFile(info, st) {
						return errors.New("choose output different from bindings and sources")
					}
				}
			}
		}
		load := func(ctx context.Context) (*dataview.Workspace, error) {
			var r io.Reader = a.In
			if path != "-" {
				f, e := os.Open(path)
				if e != nil {
					return nil, e
				}
				defer f.Close()
				r = f
			}
			doc, err := dataview.ParseWorkspace(r, mode, session)
			if err != nil {
				return nil, err
			}
			return m.attach(ctx, doc)
		}
		w, e := load(c.Context())
		if e != nil {
			return e
		}
		if response != "" || resume != "" {
			restore := resume != ""
			if restore {
				if response != "" || watch || check {
					return errors.New("use --resume with --wait or --out")
				}
				response = resume
				if out == "" && !wait {
					out = "app.html"
				}
				if info, e := os.Stat(response); e == nil {
					if other, e := os.Stat(out); e == nil && os.SameFile(info, other) {
						return errors.New("choose an output different from the response")
					}
				}
			}
			if !restore && (wait || watch || out != "" || check) {
				return errors.New("use --response alone with the original document")
			}
			file, e := os.Open(response)
			if e != nil {
				return e
			}
			defer file.Close()
			data, e := io.ReadAll(io.LimitReader(file, (8<<20)+1))
			if e != nil {
				return e
			}
			if len(data) > 8<<20 {
				return errors.New("response exceeds 8 MiB")
			}
			verified, e := w.Reply(data)
			if e != nil {
				return e
			}
			if !restore {
				_, e = a.Out.Write(append(verified, '\n'))
				return e
			}
			w.Initial = verified
		}
		if check {
			_, e = fmt.Fprintln(a.Out, w.Revision)
			return e
		}
		if wait || watch {
			return serveWorkspace(c.Context(), a, w, load, timeout, m)
		}
		html, e := w.HTML()
		if e != nil {
			return e
		}
		if out == "" {
			out = "app.html"
		}
		return saveView(a, out, args, html)
	}}
	f := c.Flags()
	f.StringVar(&resume, "resume", "", "reopen a validated response against the same source revision")
	f.StringVar(&response, "response", "", "validate an offline response and print normalized JSON")
	f.StringVarP(&out, "out", "o", "", "private offline HTML file")
	f.BoolVar(&wait, "wait", false, "receive one validated response on stdout")
	f.BoolVar(&watch, "watch", false, "keep serving updates and stream responses as JSONL")
	f.BoolVar(&check, "check", false, "validate input and print revision")
	f.DurationVar(&timeout, "timeout", 30*time.Minute, "live session lifetime")
	f.StringVar(&session, "session", "", "opt in to browser draft storage for this revision")
	f.StringVar(&bindings, "bindings", "", "explicit trusted source and action manifest (JSON)")
	f.BoolVar(&commands, "enable-commands", false, "allow reviewed argv in the binding manifest")
	c.AddCommand(templateCommand(a), generateAppCommand(a))
	return c
}

func serveWorkspace(ctx context.Context, a *App, current *dataview.Workspace, load func(context.Context) (*dataview.Workspace, error), timeout time.Duration, m *appBindings) error {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer ln.Close()
	var secret [20]byte
	if _, e = rand.Read(secret[:]); e != nil {
		return e
	}
	route := "/" + hex.EncodeToString(secret[:])
	origin := "http://" + ln.Addr().String()
	watch := current.Mode == "watch"
	var mu sync.Mutex
	closed := false
	delivered := make(chan error, 1)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != ln.Addr().String() || r.URL.Path != route {
			http.NotFound(w, r)
			return
		}
		var data []byte
		if r.Method != "GET" {
			if r.Method != "POST" || r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(403)
				return
			}
			var err error
			data, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
			if err != nil {
				w.WriteHeader(413)
				return
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if closed {
			w.WriteHeader(410)
			return
		}
		if watch {
			next, err := load(r.Context())
			if err != nil {
				http.Error(w, "Invalid input. Fix the source document.", 503)
				return
			}
			current = next
		}
		if r.Method == "GET" {
			if r.URL.Query().Get("since") == current.Revision {
				w.WriteHeader(204)
				return
			}
			html, err := current.HTML()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(html)
			return
		}
		if r.Header.Get("If-Match") != "\""+current.Revision+"\"" {
			w.WriteHeader(409)
			return
		}
		reply, err := current.Reply(data)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err = m.dispatch(r.Context(), current, reply); err != nil {
			fmt.Fprintln(a.Err, "Action incomplete. Verify effects before retrying.", err)
			http.Error(w, "Action failed", 422)
			return
		}
		if _, err = a.Out.Write(append(reply, '\n')); err != nil {
			closed = true
			delivered <- err
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
		if !watch {
			closed = true
			delivered <- nil
		}
	})
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(ln) }()
	defer func() {
		done, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(done)
	}()
	if _, err := fmt.Fprintln(a.Err, origin+route); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(timeout):
		if watch {
			return nil
		}
		return errors.New("review deadline expired")
	case err := <-delivered:
		return err
	case err := <-stopped:
		return err
	}
}

func templateCommand(a *App) *cobra.Command {
	return &cobra.Command{Use: "template NAME", Short: "Print a starter YAML workspace", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		text, err := dataview.Template(args[0])
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(a.Out, text)
		return err
	}}
}
