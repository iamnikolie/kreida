package cmd

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"github.com/iamnikolie/kreida/internal/board"
	"github.com/iamnikolie/kreida/internal/render"
	"github.com/spf13/cobra"
)

func newPdfCmd(a *App) *cobra.Command {
	var out, theme string

	c := &cobra.Command{
		Use: "pdf <name> [-o file]", Short: "Render a board's presentation steps to one PDF, a page each (headless Chrome)",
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

			if len(b.Steps) == 0 {
				return fmt.Errorf("board %s has no steps: (a PDF page is one step; see Steps in kreida skill)", name)
			}

			chrome, err := render.FindChrome()
			if err != nil {
				return err
			}

			warnBoardImages(a, rt, name)

			if err := rt.control(a.Exe).Up(nil); err != nil {
				return err
			}

			if out == "" {
				out = name + ".pdf"
			}

			abs, err := filepath.Abs(out)
			if err != nil {
				return err
			}

			pages := make([]string, len(b.Steps))
			for i := range pages {
				pages[i] = rt.boardURL(name, "&present=1&static=1&theme="+url.QueryEscape(theme)+"&step="+strconv.Itoa(i+1))
			}

			if err := render.PDF(chrome, pages, abs); err != nil {
				return err
			}

			fmt.Fprintln(a.Out, abs)

			return nil
		},
	}

	c.Flags().StringVarP(&out, "output", "o", "", "write the PDF here (default <name>.pdf)")
	c.Flags().StringVar(&theme, "theme", "light", "light|dark")

	return c
}
