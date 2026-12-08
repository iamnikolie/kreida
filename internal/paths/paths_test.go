package paths_test

import (
	"testing"

	"github.com/iamnikolie/kreida/internal/paths"
	"github.com/stretchr/testify/assert"
)

func TestValidNameRefusesTheDotSegments(t *testing.T) {
	for _, ok := range []string{"demo", "a.b_c-9", "...", ".hidden", "v1.2"} {
		assert.True(t, paths.ValidName(ok), ok)
	}

	for _, bad := range []string{"", ".", "..", "a/b", "a b", "../x"} {
		assert.False(t, paths.ValidName(bad), bad)
	}
}
