package cmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	dataview "github.com/iamnikolie/kreida/internal/views"
	"github.com/spf13/cobra"
)

func viewCommand(a *App, mode string) *cobra.Command {
	var out string
	var wait bool
	var timeout time.Duration
	opt := dataview.Options{Mode: mode}
	c := &cobra.Command{Use: mode + " [file|-]", Short: "Interactive " + mode + " from JSON or NDJSON", Args: cobra.MaximumNArgs(1), RunE: func(c *cobra.Command, args []string) error {
		var src io.Reader = a.In
		if len(args) > 0 && args[0] != "-" {
			f, e := os.Open(args[0])
			if e != nil {
				return e
			}
			defer f.Close()
			src = f
		}
		if wait && out != "" {
			return errors.New("choose --wait or --out")
		}
		opt.Live = wait
		if wait && timeout <= 0 {
			return errors.New("timeout must be positive")
		}
		view, e := dataview.Prepare(src, opt)
		if e != nil {
			return e
		}
		page, e := view.HTML()
		if e != nil {
			return e
		}
		if wait {
			return waitForView(c.Context(), a, view, page, timeout)
		}
		if out == "" {
			out = mode + ".html"
		}
		return saveView(a, out, args, page)
	}}
	f := c.Flags()
	f.StringVarP(&out, "out", "o", "", "standalone HTML file")
	f.StringVar(&opt.Title, "title", "Review data", "heading")
	f.StringVar(&opt.Group, "group", "", "group by a field")
	f.StringVar(&opt.Metric, "metric", "", "numeric field to aggregate")
	f.StringVar(&opt.Label, "label", "", "primary card field")
	f.BoolVar(&wait, "wait", false, "print a local link to stderr and return one answer on stdout")
	f.DurationVar(&timeout, "timeout", 10*time.Minute, "deadline for --wait")
	return c
}
func newTableCmd(a *App) *cobra.Command     { return viewCommand(a, "table") }
func newKanbanCmd(a *App) *cobra.Command    { return viewCommand(a, "kanban") }
func newDashboardCmd(a *App) *cobra.Command { return viewCommand(a, "dashboard") }
func newFormCmd(a *App) *cobra.Command      { return viewCommand(a, "form") }

func waitForView(ctx context.Context, a *App, view *dataview.View, page []byte, timeout time.Duration) error {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	token := make([]byte, 20)
	if _, e = rand.Read(token); e != nil {
		return e
	}
	route := "/" + hex.EncodeToString(token)
	url := "http://" + l.Addr().String()
	result := make(chan json.RawMessage, 1)
	var received atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.Host != l.Addr().String() || r.URL.Path != route {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != url || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(403)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
		if err != nil {
			http.Error(w, "Response too large", http.StatusRequestEntityTooLarge)
			return
		}
		reply, err := view.Reply(raw)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !received.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		result <- reply
		w.WriteHeader(http.StatusNoContent)
	})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if _, err := fmt.Fprintln(a.Err, url+route); err != nil {
		return err
	}
	select {
	case r := <-result:
		return json.NewEncoder(a.Out).Encode(r)
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(timeout):
		return errors.New("no answer before the deadline")
	case err := <-done:
		return err
	}
}
