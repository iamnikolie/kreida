package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// CheckReport is what the page found in check mode (`?check`): how many views it walked (the whole board, then each
// step), every card that shows badly in them, and every step that fits only by shrinking its cards too small to read.
type CheckReport struct {
	Views    int            `json:"views"`
	Problems []CheckProblem `json:"problems"`
	Small    []CheckStep    `json:"small"`
}

// CheckStep is a step (1-based) the view fits only at Scale, where card text shows at Text px.
type CheckStep struct {
	Step  int     `json:"step"`
	Title string  `json:"title"`
	Scale float64 `json:"scale"`
	Text  float64 `json:"text"`
}

// CheckProblem is one card that shows badly: text clipped by Clip px, or a picture that is not there (Image says why:
// missing, unreadable, unsupported, too-big or not-loaded). Step is the 1-based step that brings the card in, 0 for a
// card that shows from the start.
type CheckProblem struct {
	Card  string `json:"card"`
	Title string `json:"title"`
	Step  int    `json:"step"`
	Clip  int    `json:"clip"`
	Image string `json:"image"`
}

var checkTag = regexp.MustCompile(`(?s)<script[^>]*\bid="kreida-check"[^>]*>(.*?)</script>`)

// Check opens a page in check mode in one headless Chrome at the PNG's window size and reads the report the page wrote
// into itself. steps is how many steps the page walks after the whole board: each gets its share of virtual time.
func Check(chrome, pageURL string, steps int) (*CheckReport, error) {
	dom, err := headless(context.Background(), chrome, 8000+1000*steps, "--window-size=1920,1200", "--dump-dom", pageURL)
	if err != nil {
		return nil, err
	}

	m := checkTag.FindSubmatch(dom)
	if m == nil {
		return nil, errors.New("the page wrote no check report (did it load? run kreida png to see it)")
	}

	var r CheckReport
	if err := json.Unmarshal(m[1], &r); err != nil {
		return nil, fmt.Errorf("render.Check: %w", err)
	}

	return &r, nil
}
