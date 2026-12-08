package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// panicOnce is a ResponseWriter whose first Write panics, as a handler deep inside may.
type panicOnce struct {
	*httptest.ResponseRecorder
	done bool
}

func (p *panicOnce) Write(b []byte) (int, error) {
	if !p.done {
		p.done = true

		panic("secret detail from /Users/someone/.kreida")
	}

	return p.ResponseRecorder.Write(b)
}

func TestAPanicTellsTheCallerNothingOfTheInside(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	w := &panicOnce{ResponseRecorder: httptest.NewRecorder()}

	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/boards", nil))

	assert.Equal(t, `{"error":"internal error"}`, w.Body.String())
	assert.NotContains(t, w.Body.String(), "secret")
}
