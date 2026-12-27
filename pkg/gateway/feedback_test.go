package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JoyBoy0110/pixdroid/pkg/config"
)

func TestHandleFeedback(t *testing.T) {
	s := NewServer(config.DefaultConfig(), "/tmp/config.json", nil)
	call := func(body string) int {
		rec := httptest.NewRecorder()
		s.handleFeedback(rec, httptest.NewRequest("POST", "/api/feedback", strings.NewReader(body)))
		return rec.Code
	}
	if code := call(`{"reason":"Wrong"}`); code != http.StatusServiceUnavailable {
		t.Fatalf("no agent: %d", code)
	}
	var got string
	s.SetFeedback(func(reason, shouldHave, question, answer string) {
		got = strings.Join([]string{reason, shouldHave, question, answer}, "|")
	})
	if code := call(`{"reason":"r","should_have":"s","question":"q","answer":"a"}`); code != http.StatusOK || got != "r|s|q|a" {
		t.Fatalf("%d %q", code, got)
	}
	if code := call(`nope`); code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", code)
	}
	if code := call(`{"answer":"` + strings.Repeat("x", 70<<10) + `"}`); code != http.StatusBadRequest {
		t.Fatalf("too big: %d", code)
	}
}
