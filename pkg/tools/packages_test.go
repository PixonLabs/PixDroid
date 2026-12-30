package tools

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JoyBoy0110/pixdroid/pkg/mail"
	"github.com/JoyBoy0110/pixdroid/pkg/shop"
)

func TestTrackingNumber(t *testing.T) {
	for text, want := range map[string]string{
		"Package RS1361819056Y has been delivered":  "RS1361819056Y",
		"Your item RR123456785IL arrived":           "RR123456785IL",
		"Shipped with UPS 1Z999AA10123456784 today": "1Z999AA10123456784",
		"מספר משלוח: 1234567890":                    "1234567890",
		"Item RR123456780IL (bad check digit)":      "",
		"KSP הזמנתך מס' 961390486 נארזה":            "",
		"Your code is 493021, call 0521234567":      "",
		"tracking number: ABCDEFGHIJ":               "",
	} {
		if got := trackingNumber(text); got != want {
			t.Errorf("%q -> %q, want %q", text, got, want)
		}
	}
}

func TestBackupListSkipsShopAndRepeats(t *testing.T) {
	found := []parcel{
		{"email", "Package RS1361819056Y delivered", "Package RS1361819056Y delivered"},
		{"email", "Package RS1361819056Y shipped", "Package RS1361819056Y shipped"},
		{"email", "Package RN0047707326Y delivered", "Package RN0047707326Y delivered"},
		{"notification", "KSP: החבילה בדרך", "KSP: החבילה בדרך"},
		{"notification", "Bank: your code is 1234", "Bank: your code is 1234"},
	}
	got := backupList(found, `{"tracking":"RN0047707326Y"}`, "")
	if strings.Count(got, "\n") != 2 || !strings.Contains(got, "delivered | tracking RS1361819056Y") || !strings.Contains(got, "החבילה") {
		t.Fatal(got)
	}
}

type notesStub struct {
	stubTool
	run func() *ToolResult
}

func (s *notesStub) Execute(context.Context, map[string]interface{}) *ToolResult { return s.run() }

func TestPackagesAsksItsSourcesSideBySide(t *testing.T) {
	arrived, all := make(chan struct{}, 3), make(chan struct{})
	go func() {
		for i := 0; i < 3; i++ {
			<-arrived
		}
		close(all)
	}()
	meet := func() {
		arrived <- struct{}{}
		select {
		case <-all:
		case <-time.After(5 * time.Second):
			t.Error("the sources were not asked side by side")
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		meet()
		_, _ = w.Write([]byte(`{"result":{"content":[{"type":"text","text":"order 1"}]}}`))
	}))
	defer srv.Close()
	token := filepath.Join(t.TempDir(), "shop.json")
	if err := os.WriteFile(token, []byte(`{"access":"a"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var mailErr error
	registry := NewToolRegistry()
	registry.Register(&notesStub{stubTool{"android"}, func() *ToolResult {
		meet()
		return NewToolResult("[1] KSP: package has shipped")
	}})
	tool := &PackagesTool{shop: &shop.Client{Path: token, MCPURL: srv.URL, HTTP: srv.Client()}, registry: registry,
		mails: func() ([]mail.Full, error) {
			meet()
			return []mail.Full{{Summary: mail.Summary{Subject: "Item RR123456785IL arrived"}}}, mailErr
		}}
	got := tool.Execute(context.Background(), nil).ForLLM
	order := []string{"From Shop:", "Also found", "RR123456785IL", "KSP"}
	last := -1
	for _, want := range order {
		i := strings.Index(got, want)
		if i <= last {
			t.Fatalf("%q missing or out of order: %s", want, got)
		}
		last = i
	}
	mailErr = errors.New("down") // the barrier is already open
	arrived = make(chan struct{}, 3)
	got = tool.Execute(context.Background(), nil).ForLLM
	if !strings.Contains(got, "From Shop:") || !strings.Contains(got, "Mail was not checked: down") || !strings.Contains(got, "KSP") {
		t.Fatal(got)
	}
}
