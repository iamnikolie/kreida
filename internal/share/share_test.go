package share_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/iamnikolie/kreida/internal/paths"
	"github.com/iamnikolie/kreida/internal/share"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newStore(t *testing.T) (share.Store, paths.Paths) {
	t.Helper()

	home := t.TempDir()
	p := paths.Paths{Home: home, Dir: filepath.Join(home, "boards")}

	return share.Store{Paths: p}, p
}

func TestOneTokenPerBoardRevocable(t *testing.T) {
	s, _ := newStore(t)

	link, err := s.ShareFor("b1", 0)
	require.NoError(t, err)

	tok := link.Token
	assert.Regexp(t, regexp.MustCompile(`^[A-Za-z0-9_-]{24}$`), tok)
	assert.Empty(t, link.Expires, "a link never expires unless asked")

	again, err := s.ShareFor("b1", 0)
	require.NoError(t, err)
	assert.Equal(t, tok, again.Token)

	assert.Equal(t, "b1", s.BoardOf(tok))
	assert.Equal(t, "", s.BoardOf("../../etc"))

	n, err := s.Unshare("b1")
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, "", s.BoardOf(tok))

	n, err = s.Unshare("b1")
	require.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestFileFormatAndMode(t *testing.T) {
	s, p := newStore(t)

	// an existing store: links listed in the order they were made
	old := "{\n  \"tokenAAAAAAAAAAAAAAAAAAAA\": {\n    \"board\": \"zeta\",\n    \"created\": \"2026-01-01T00:00:00.000Z\"\n  },\n" +
		"  \"tokenBBBBBBBBBBBBBBBBBBBB\": {\n    \"board\": \"alpha\",\n    \"created\": \"2026-01-02T00:00:00.000Z\"\n  }\n}\n"
	require.NoError(t, os.MkdirAll(p.Home, 0o755))
	require.NoError(t, os.WriteFile(p.SharesFile(), []byte(old), 0o600))

	links := s.All()
	require.Len(t, links, 2)
	assert.Equal(t, "zeta", links[0].Board, "creation order is kept, not sorted")
	assert.Equal(t, "alpha", s.BoardOf("tokenBBBBBBBBBBBBBBBBBBBB"))

	// rewriting without changes keeps the bytes identical
	_, err := s.Unshare("nobody")
	require.NoError(t, err)

	got, _ := os.ReadFile(p.SharesFile())
	assert.Equal(t, old, string(got))

	st, _ := os.Stat(p.SharesFile())
	assert.Equal(t, os.FileMode(0o600), st.Mode().Perm())
}

func TestFreshFileIsPrivate(t *testing.T) {
	s, p := newStore(t)

	_, err := s.Share("b")
	require.NoError(t, err)

	st, err := os.Stat(p.SharesFile())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), st.Mode().Perm())

	_, err = s.Unshare("b")
	require.NoError(t, err)

	got, _ := os.ReadFile(p.SharesFile())
	assert.Equal(t, "{}\n", string(got))
}

func TestTokenShapeIsChecked(t *testing.T) {
	s, _ := newStore(t)

	assert.Equal(t, "", s.BoardOf(""))
	assert.Equal(t, "", s.BoardOf("short"))
	assert.Equal(t, "", s.BoardOf("has spaces in it 1234567"))
}

func TestALinkWithALifetimeStopsOpeningWhenItEnds(t *testing.T) {
	s, p := newStore(t)

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }

	link, err := s.ShareFor("b", 2*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "2026-03-01T14:00:00.000Z", link.Expires)
	assert.Equal(t, "b", s.BoardOf(link.Token))

	data, _ := os.ReadFile(p.SharesFile())
	assert.Contains(t, string(data), `"expires": "2026-03-01T14:00:00.000Z"`)

	// sharing again without a lifetime keeps the expiry; with one, moves it
	same, err := s.ShareFor("b", 0)
	require.NoError(t, err)
	assert.Equal(t, link, same)

	longer, err := s.ShareFor("b", 24*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, link.Token, longer.Token)
	assert.Equal(t, "2026-03-02T12:00:00.000Z", longer.Expires)

	now = now.Add(24 * time.Hour)
	assert.Equal(t, "", s.BoardOf(link.Token), "a link stops at its expiry")
	assert.True(t, s.All()[0].ExpiredAt(now), "an expired link is still listed until revoked or replaced")

	// sharing an expired board makes a new token, never revives the old one
	fresh, err := s.ShareFor("b", 0)
	require.NoError(t, err)
	assert.NotEqual(t, link.Token, fresh.Token)
	assert.Empty(t, fresh.Expires)
	assert.Len(t, s.All(), 1)
	assert.Equal(t, "", s.BoardOf(link.Token))
	assert.Equal(t, "b", s.BoardOf(fresh.Token))
}

func TestAnExpiryThatDoesNotParseCountsAsPassed(t *testing.T) {
	now := time.Now()

	assert.False(t, share.Link{}.ExpiredAt(now))
	assert.True(t, share.Link{Expires: "soon"}.ExpiredAt(now))
	assert.True(t, share.Link{Expires: "2000-01-01T00:00:00.000Z"}.ExpiredAt(now))
	assert.False(t, share.Link{Expires: "2999-01-01T00:00:00.000Z"}.ExpiredAt(now))
}
