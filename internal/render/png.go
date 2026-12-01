package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const macChrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

// ErrNoChrome is returned when no Chrome or Chromium can be found.
var ErrNoChrome = errors.New("no Chrome found (macOS app or google-chrome/chromium on PATH)")

// EnvChrome names the Chrome binary to use instead of looking for one.
const EnvChrome = "KREIDA_CHROME"

// FindChrome returns the Chrome binary: $KREIDA_CHROME when it is set, else the macOS app, else google-chrome,
// google-chrome-stable, chromium or chromium-browser from PATH.
func FindChrome() (string, error) {
	if p := os.Getenv(EnvChrome); p != "" {
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return "", fmt.Errorf("%s=%s is not a file: %w", EnvChrome, p, ErrNoChrome)
		}

		return p, nil
	}

	if runtime.GOOS == "darwin" {
		if _, err := os.Stat(macChrome); err == nil {
			return macChrome, nil
		}
	}

	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}

	return "", ErrNoChrome
}

// PNG opens a page in headless Chrome and writes a 1920x1200 screenshot. Chrome gets a throwaway profile, so a
// running Chrome of the same user cannot swallow the request.
func PNG(chrome, pageURL, out string) error {
	return shoot(context.Background(), chrome, pageURL, out, "--window-size=1920,1200")
}

// shoot runs headless Chrome on a page with the window flags and waits for its screenshot, at most 30 s and not past
// ctx.
func shoot(ctx context.Context, chrome, pageURL, out string, window ...string) error {
	if _, err := headless(ctx, chrome, 8000, append(window, "--screenshot="+out, pageURL)...); err != nil {
		return err
	}

	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		return errors.New("chrome wrote no screenshot")
	}

	return nil
}

// headless runs Chrome once, headless with a throwaway profile, with the page's virtual time budget in ms and the flags
// given, and returns what it printed. It takes at most 30 s and never runs past ctx.
func headless(ctx context.Context, chrome string, budget int, flags ...string) ([]byte, error) {
	profile, err := os.MkdirTemp("", "kreida-chrome-")
	if err != nil {
		return nil, fmt.Errorf("render.PNG: %w", err)
	}

	defer os.RemoveAll(profile)

	run, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	args := []string{"--headless=new", "--disable-gpu", "--hide-scrollbars", fmt.Sprintf("--virtual-time-budget=%d", budget),
		"--timeout=15000", "--user-data-dir=" + profile}

	cmd := exec.CommandContext(run, chrome, append(args, flags...)...)
	// a helper process of a killed Chrome may keep stderr open
	cmd.WaitDelay = 2 * time.Second

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if run.Err() != nil {
			return nil, errors.New("chrome did not finish in 30 s")
		}

		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}

		return nil, fmt.Errorf("render.PNG: %w", err)
	}

	return stdout.Bytes(), nil
}
