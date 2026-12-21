package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justrightnow/mingwenfly-go/internal/store"
)

func TestHealthz(t *testing.T) {
	st, err := store.Open(context.Background(), "sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	New(st).Router().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "ok") {
		t.Fatalf("bad response: %d %s", w.Code, w.Body.String())
	}
}
