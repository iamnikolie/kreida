package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/iamnikolie/kreida/internal/board"
	"github.com/iamnikolie/kreida/internal/render"
	"github.com/spf13/cobra"
)

func newCheckCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use: "check <name>", Short: "Find cards whose text is clipped or whose picture is missing, in the board and each step",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := a.env()
			if err != nil {
				return err
			}

			name := arg(args, 0)

			f, err := rt.need(name)
			if err != nil {
				return err
			}

			text, err := os.ReadFile(f)
			if err != nil {
				return err
			}

			b, err := board.Parse(string(text))
			if err != nil {
				return fmt.Errorf("invalid board: %s", err)
			}

			chrome, err := render.FindChrome()
			if err != nil {
				return err
			}

			if err := rt.control(a.Exe).Up(nil); err != nil {
				return err
			}

			r, err := render.Check(chrome, rt.boardURL(name, "&present=1&static=1&check=1"), len(b.Steps))
			if err != nil {
				return err
			}

			if len(r.Problems) == 0 {
				fmt.Fprintf(a.Out, "ok %s: no clipped text or missing picture in %s\n", name, views(len(b.Steps)))

				return nil
			}

			for _, p := range r.Problems {
				fmt.Fprintln(a.Out, problemLine(p))
			}

			return fmt.Errorf("%s: %d card(s) to fix", name, len(r.Problems))
		},
	}
}

// views says what the check looked at.
func views(steps int) string {
	switch steps {
	case 0:
		return "the board"
	case 1:
		return "the board and its step"
	}

	return fmt.Sprintf("the board and its %d steps", steps)
}

// pictureFaults says why a card has no picture, by the reason the page gives.
var pictureFaults = map[string]string{
	"missing": "picture file missing", "unreadable": "picture file unreadable", "unsupported": "picture not PNG, JPEG, GIF or WebP",
	"too-big": "picture over the size limit", "not-loaded": "picture did not load",
}

// problemLine names the card, the step that brings it in, and what is wrong with it.
func problemLine(p render.CheckProblem) string {
	where := fmt.Sprintf("%s %q", p.Card, p.Title)
	if p.Step > 0 {
		where += fmt.Sprintf(" (step %d)", p.Step)
	}

	var what []string
	if p.Clip > 0 {
		what = append(what, fmt.Sprintf("text clipped by %d px", p.Clip))
	}

	if p.Image != "" {
		why, ok := pictureFaults[p.Image]
		if !ok {
			why = "picture not shown: " + p.Image
		}

		what = append(what, why)
	}

	return where + ": " + strings.Join(what, ", ")
}
