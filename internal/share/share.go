// Package share keeps read-only share links: a token that opens one board. The CLI writes the store, the server reads
// it on every request, so the file is the single source of truth and a revoked or expired link stops working at once.
package share

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"time"

	"github.com/iamnikolie/kreida/internal/history"
	"github.com/iamnikolie/kreida/internal/paths"
)

var tokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,}$`)

// Link is one share link. Expires is empty for a link that never expires.
type Link struct {
	Token   string
	Board   string
	Created string
	Expires string
}

// ExpiredAt says whether the link no longer opens at now. An expiry that does not parse counts as passed.
func (l Link) ExpiredAt(now time.Time) bool {
	if l.Expires == "" {
		return false
	}

	t, err := time.Parse(isoLayout, l.Expires)

	return err != nil || !now.Before(t)
}

// isoLayout is the format history.ISO writes.
const isoLayout = "2006-01-02T15:04:05.000Z"

// Store reads and writes <home>/shares.json. Now is the clock; nil means time.Now.
type Store struct {
	Paths paths.Paths
	Now   func() time.Time
}

type stored struct {
	Board   string `json:"board"`
	Created string `json:"created"`
	Expires string `json:"expires,omitempty"`
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}

	return time.Now()
}

// All lists the links in the order they were made. A missing or unreadable file is an empty list.
func (s Store) All() []Link {
	var m map[string]stored

	if data, err := os.ReadFile(s.Paths.SharesFile()); err == nil {
		_ = json.Unmarshal(data, &m)
	}

	out := make([]Link, 0, len(m))
	for token, l := range m {
		out = append(out, Link{Token: token, Board: l.Board, Created: l.Created, Expires: l.Expires})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created < out[j].Created
		}

		return out[i].Token < out[j].Token
	})

	return out
}

func (s Store) save(links []Link) error {
	m := map[string]stored{}
	for _, l := range links {
		m[l.Token] = stored{l.Board, l.Created, l.Expires}
	}

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("share.save: %w", err)
	}

	if err := os.MkdirAll(s.Paths.Home, 0o755); err != nil {
		return fmt.Errorf("share.save: %w", err)
	}

	if err := os.WriteFile(s.Paths.SharesFile(), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("share.save: %w", err)
	}

	return nil
}

// Share returns the board's link token, making one if there is none; it is ShareFor with no lifetime.
func (s Store) Share(board string) (string, error) {
	l, err := s.ShareFor(board, 0)

	return l.Token, err
}

// ShareFor returns the board's link, making one if there is none: one link per board. A link past its expiry is
// replaced by a new token. ttl > 0 sets the link to expire that long from now; ttl 0 keeps the link's expiry as it
// is (none for a new link).
func (s Store) ShareFor(board string, ttl time.Duration) (Link, error) {
	now := s.now()
	all := s.All()
	links := make([]Link, 0, len(all)+1)
	at := -1

	for _, l := range all {
		if l.Board != board {
			links = append(links, l)

			continue
		}

		if !l.ExpiredAt(now) {
			at = len(links)
			links = append(links, l)
		}
	}

	if at >= 0 && ttl <= 0 && len(links) == len(all) {
		return links[at], nil
	}

	if at < 0 {
		raw := make([]byte, 18)
		if _, err := rand.Read(raw); err != nil {
			return Link{}, fmt.Errorf("share.ShareFor: %w", err)
		}

		at = len(links)
		links = append(links, Link{Token: base64.RawURLEncoding.EncodeToString(raw), Board: board, Created: history.ISO(now)})
	}

	if ttl > 0 {
		links[at].Expires = history.ISO(now.Add(ttl))
	}

	if err := s.save(links); err != nil {
		return Link{}, err
	}

	return links[at], nil
}

// Unshare revokes the board's links and returns how many there were.
func (s Store) Unshare(board string) (int, error) {
	var keep []Link

	dropped := 0

	for _, l := range s.All() {
		if l.Board == board {
			dropped++
		} else {
			keep = append(keep, l)
		}
	}

	if err := s.save(keep); err != nil {
		return 0, err
	}

	return dropped, nil
}

// BoardOf is the board a token opens, or "" for an unknown or malformed token.
func (s Store) BoardOf(token string) string {
	if !tokenRe.MatchString(token) {
		return ""
	}

	now := s.now()

	for _, l := range s.All() {
		if l.Token == token && !l.ExpiredAt(now) {
			return l.Board
		}
	}

	return ""
}
