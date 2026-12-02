package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/iamnikolie/kreida/internal/board"
	"github.com/spf13/cobra"
)

// newCardCmd prints one card as it is written in the board, or, with YAML on stdin, replaces that card and nothing
// else: a note on a card is acted on for that card only, so the human's edits elsewhere stay as they are.
func newCardCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use: "card <name> <id>", Short: "Print one card's YAML; with YAML on stdin, replace only that card (validated)",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := runCard(a, arg(args, 0), arg(args, 1))
			if err != nil {
				return errors.New(oneLine(err.Error()))
			}

			return nil
		},
	}
}

func runCard(a *App, name, id string) error {
	rt, err := a.env()
	if err != nil {
		return err
	}

	f, err := rt.need(name)
	if err != nil {
		return err
	}

	if id == "" {
		return fmt.Errorf("no card id (kreida card %s <id>)", name)
	}

	if !a.stdinGiven() {
		text, err := os.ReadFile(f)
		if err != nil {
			return err
		}

		card, err := board.Card(string(text), id)
		if err != nil {
			return err
		}

		_, err = io.WriteString(a.Out, card)

		return err
	}

	in, err := io.ReadAll(a.In)
	if err != nil {
		return err
	}

	if strings.TrimSpace(string(in)) == "" {
		return fmt.Errorf("no card YAML on stdin (to print the card, give it none: kreida card %s %s </dev/null)", name, id)
	}

	// read, replace and write under the board's lock, so two card edits at once both land
	unlock, err := lockBoard(rt, name)
	if err != nil {
		return err
	}

	defer unlock()

	text, err := os.ReadFile(f)
	if err != nil {
		return err
	}

	out, err := board.ReplaceCard(string(text), id, string(in))
	if err != nil {
		return err
	}

	if out == string(text) {
		fmt.Fprintln(a.Out, rt.boardURL(name, ""))

		return nil
	}

	// a writer that takes no lock (the page, kreida set) may have saved the board meanwhile: that edit wins
	if now, err := os.ReadFile(f); err != nil || string(now) != string(text) {
		return fmt.Errorf("board %s changed while the card was replaced; nothing written, run it again", name)
	}

	// save, not write: every byte outside the card stays, a missing last line break too
	if err := rt.save(name, out); err != nil {
		return err
	}

	warnBoardImages(a, rt, name)
	fmt.Fprintln(a.Out, rt.boardURL(name, ""))

	return nil
}

// stdinGiven tells input on stdin (a pipe or a file) from none (a terminal, /dev/null).
func (a *App) stdinGiven() bool {
	f, ok := a.In.(*os.File)
	if !ok {
		return true
	}

	st, err := f.Stat()

	return err == nil && st.Mode()&os.ModeCharDevice == 0
}

// lockBoard takes the board's lock for card edits (an advisory lock on a file under the kreida home, away from the
// watched boards directory) and returns its release.
func lockBoard(rt session, name string) (func(), error) {
	dir := filepath.Join(rt.paths.Home, "locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()

		return nil, fmt.Errorf("lock board %s: %w", name, err)
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
