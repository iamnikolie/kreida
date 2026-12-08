package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/iamnikolie/kreida/internal/cloud"
	"github.com/iamnikolie/kreida/internal/notes"
	"github.com/spf13/cobra"
)

func newInboxCmd(a *App) *cobra.Command {
	var (
		all, asJSON, wait bool
		timeout           time.Duration
	)

	c := &cobra.Command{
		Use: "inbox [name] [--all] [--json] [--wait [--timeout 5m]]", Short: "Notes the human left for the agent: open ones",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := a.env()
			if err != nil {
				return err
			}

			name := arg(args, 0)

			if wait || cmd.Flags().Changed("timeout") {
				return waitInbox(cmd.Context(), a, rt, name, wait, all, asJSON, timeout)
			}

			var boards []string

			if name != "" {
				if _, err := rt.need(name); err != nil {
					return err
				}

				boards = []string{name}
			} else if boards, err = notes.Boards(rt.paths); err != nil {
				return err
			}

			list := []notes.Note{}

			for _, board := range boards {
				local, err := notes.List(rt.paths, board, all)
				if err != nil {
					return err
				}

				for _, n := range local {
					n.Board, n.From = board, notes.FromOwner
					list = append(list, n)
				}
			}

			// the cloud is a bonus: when it fails the local notes are still the answer
			comments, err := cloudComments(cmd.Context(), rt, name, all)
			if err != nil {
				fmt.Fprintf(a.Err, "kreida: cloud comments: %s\n", hint(err))
			}

			list = append(list, comments...)

			sort.SliceStable(list, func(i, j int) bool { return created(list[i]).Before(created(list[j])) })

			if asJSON {
				enc := json.NewEncoder(a.Out)
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")

				return enc.Encode(list)
			}

			if len(list) == 0 {
				if all {
					fmt.Fprintln(a.Out, "no notes")
				} else {
					fmt.Fprintln(a.Out, "no open notes")
				}

				return nil
			}

			for _, n := range list {
				printNote(a, n)
			}

			return nil
		},
	}

	c.Flags().BoolVar(&all, "all", false, "include the notes already resolved")
	c.Flags().BoolVar(&asJSON, "json", false, "print a JSON array of notes")
	c.Flags().BoolVar(&wait, "wait", false, "wait for a new open note on the board, print it and exit")
	c.Flags().DurationVar(&timeout, "timeout", 0, "with --wait: give up after this long and print `no new notes`")

	return c
}

// waitPoll is how often --wait looks at the notes file. Polling a stat, not fsnotify: a note lands by a rename over the
// file, which a watch on the file loses, and one stat of a small file a few times a second costs nothing.
const waitPoll = 200 * time.Millisecond

// waitInbox is `kreida inbox <name> --wait`: it blocks until an open note that was not open when it started lands on
// the board, prints every such note in file order as the plain inbox does, and exits. Local notes only: cloud comments
// are not waited on. A timeout prints `no new notes`; a signal ends it quietly.
func waitInbox(ctx context.Context, a *App, rt session, name string, wait, all, asJSON bool, timeout time.Duration) error {
	switch {
	case !wait:
		return errors.New("--timeout goes with --wait")
	case name == "":
		return errors.New("--wait needs a board name: kreida inbox <name> --wait")
	case all:
		return errors.New("--wait waits for open notes; drop --all")
	case timeout < 0:
		return fmt.Errorf("bad --timeout %s", timeout)
	}

	if _, err := rt.need(name); err != nil {
		return err
	}

	limit := ctx
	if timeout > 0 {
		var cancel context.CancelFunc

		limit, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	tick := time.NewTicker(waitPoll)
	defer tick.Stop()

	w, said := notes.Watch(rt.paths, name), false

	for {
		if !said && w.Ready() {
			fmt.Fprintf(a.Err, "kreida: waiting for a new note on %s\n", name)

			said = true
		}

		if fresh := w.Poll(); len(fresh) > 0 {
			for i := range fresh {
				fresh[i].Board, fresh[i].From = name, notes.FromOwner
			}

			if asJSON {
				enc := json.NewEncoder(a.Out)
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")

				return enc.Encode(fresh)
			}

			for _, n := range fresh {
				printNote(a, n)
			}

			return nil
		}

		select {
		case <-tick.C:
		case <-limit.Done():
			if ctx.Err() == nil {
				fmt.Fprintln(a.Out, "no new notes")
			}

			return nil
		}
	}
}

// cloudComments asks the cloud for the comments clients left: on one board when name is set, on all the owner's boards
// otherwise. Not logged in is no comments. A board that is not published has none either.
func cloudComments(ctx context.Context, rt session, name string, all bool) ([]notes.Note, error) {
	cfg, err := cloud.Load(rt.paths)
	if err != nil || !cfg.LoggedIn() {
		return nil, err
	}

	cl, err := cloud.ClientFor(cfg)
	if err != nil {
		return nil, err
	}

	var comments []notes.Note

	if name == "" {
		comments, err = cl.AllComments(ctx, all)
	} else {
		comments, err = cl.Comments(ctx, name, all)
		if cloud.IsStatus(err, 404) {
			return nil, nil
		}

		for i := range comments {
			comments[i].Board = name
		}
	}

	// whatever the cloud says of its author, a comment is a viewer's word, never the owner's
	for i := range comments {
		comments[i].From = notes.FromViewer
	}

	return comments, err
}

// created is when a note was written; a time that does not read sorts first.
func created(n notes.Note) time.Time {
	t, _ := time.Parse(time.RFC3339, n.Created)

	return t
}

// oneLine is a stranger's word for a header: no control characters, no line break.
func oneLine(s string) string { return strings.Join(strings.Fields(notes.Plain(s)), " ") }

// printNote writes one note as a block: a header line (with the step, for a note left while presenting), the text
// indented by two spaces, a blank line. The text is printed as it is and every line of it is indented, so no text can
// pass for a header of its own.
func printNote(a *App, n notes.Note) {
	node, author := oneLine(n.Node), oneLine(n.Author)
	if node == "" {
		node = "board"
	}

	// a viewer's comment says so in its header, whatever name it came with: a request to weigh, not the owner's word
	switch {
	case n.From == notes.FromViewer:
		author = strings.TrimSpace("viewer " + author)
	case author == "":
		author = "you"
	}

	// a note written while presenting names the step it was left on
	if n.Step > 0 {
		node += fmt.Sprintf(" · step %d", n.Step)
	}

	header := fmt.Sprintf("%s %s on %s · %s · %s", oneLine(n.Board), oneLine(n.ID), node, author, stamp(n.Created))
	if n.Resolved != "" {
		header += " · resolved " + stamp(n.Resolved)
	}

	fmt.Fprintln(a.Out, header)

	for _, line := range strings.Split(strings.TrimSpace(notes.Plain(n.Text)), "\n") {
		fmt.Fprintln(a.Out, "  "+line)
	}

	fmt.Fprintln(a.Out)
}

// stamp shows an RFC 3339 time in local time, to the minute; what does not read as a time is shown as it came.
func stamp(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return oneLine(s)
	}

	return t.Local().Format("2006-01-02 15:04")
}

func newResolveCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use: "resolve <name> <id>...", Short: "Close notes once you have acted on them (n… local, c_… comments from your configured server)",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := a.env()
			if err != nil {
				return err
			}

			name := arg(args, 0)
			if _, err := rt.need(name); err != nil {
				return err
			}

			ids := args[1:]
			if len(ids) == 0 {
				return fmt.Errorf("no note id (kreida inbox %s)", name)
			}

			// no login, no change at all: not half of the ids closed
			var cl *cloud.Client

			if slices.ContainsFunc(ids, isComment) {
				cfg, err := cloud.Load(rt.paths)
				if err != nil {
					return err
				}

				if !cfg.LoggedIn() {
					return cloud.ErrNotLoggedIn
				}

				if cl, err = cloud.ClientFor(cfg); err != nil {
					return err
				}
			}

			now := time.Now()

			for _, id := range ids {
				if isComment(id) {
					if err := cl.ResolveComment(cmd.Context(), name, id); err != nil {
						return hint(err)
					}
				} else if err := notes.Resolve(rt.paths, name, id, now); err != nil {
					return err
				}

				fmt.Fprintf(a.Out, "resolved %s\n", id)
			}

			return nil
		},
	}
}

// isComment tells a comment on kreida cloud (c_…) from a note on this machine (n…).
func isComment(id string) bool { return strings.HasPrefix(id, "c_") }
