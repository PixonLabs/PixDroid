package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JoyBoy0110/pixdroid/pkg/bus"
	"github.com/JoyBoy0110/pixdroid/pkg/providers"
	"github.com/JoyBoy0110/pixdroid/pkg/tools"
)

// logStub records each call; when gate is set, reads wait there until 8 of them are in at once.
type logStub struct {
	calendarStub
	mu           sync.Mutex
	ran          []string
	starts       []string
	active, peak int
	gate         chan struct{}
}

func (s *logStub) Execute(ctx context.Context, args map[string]interface{}) *tools.ToolResult {
	s.mu.Lock()
	s.ran = append(s.ran, fmt.Sprint(args["action"]))
	if st, ok := parseEventArg(args["start_time"]); ok && args["action"] == "create_event" {
		s.starts = append(s.starts, st.Weekday().String())
	}
	s.active++
	if s.active > s.peak {
		s.peak = s.active
		if s.peak == 8 && s.gate != nil {
			close(s.gate)
		}
	}
	s.mu.Unlock()
	if s.gate != nil {
		select {
		case <-s.gate:
		case <-time.After(5 * time.Second):
		}
	}
	s.mu.Lock()
	s.active--
	s.mu.Unlock()
	if args["action"] == "query_events" {
		return &tools.ToolResult{ForLLM: "No events found"}
	}
	return s.calendarStub.Execute(ctx, args)
}

func runCalls(t *testing.T, stub *logStub, userText string, args ...map[string]interface{}) {
	t.Helper()
	var calls []providers.ToolCall
	for i, a := range args {
		calls = append(calls, providers.ToolCall{ID: fmt.Sprint("c", i), Name: "android", Arguments: a})
	}
	al := NewAgentLoop(testConfig(t), bus.NewMessageBus(), &scriptProvider{replies: []*providers.LLMResponse{{ToolCalls: calls}, {Content: "Ok."}}})
	al.RegisterTool(stub)
	if _, err := al.ProcessDirect(context.Background(), userText, "k"); err != nil {
		t.Fatal(err)
	}
}

func create(title, start string) map[string]interface{} {
	return map[string]interface{}{"action": "create_event", "title": title, "start_time": start}
}

func TestCorrectedEventsAreAddedOnlyOnce(t *testing.T) {
	s := &logStub{}
	runCalls(t, s, "add a and b on Monday", create("a", "2026-12-29T09:00:00"), create("b", "2026-12-29T10:00:00"))
	if strings.Join(s.starts, ",") != "Monday,Monday" {
		t.Fatalf("events on %v", s.starts)
	}
}

func TestSameEventTwiceIsAddedOnce(t *testing.T) {
	s := &logStub{}
	runCalls(t, s, "add it", create("a", "2026-12-29T09:00:00"), create("a", "2026-12-29T09:00:00"))
	if len(s.ran) != 1 {
		t.Fatalf("ran %v", s.ran)
	}
}

func TestReadsAroundAChangeKeepTheirOrder(t *testing.T) {
	s := &logStub{}
	query := map[string]interface{}{"action": "query_events"}
	runCalls(t, s, "do it", query, query, map[string]interface{}{"action": "delete_event", "event_id": "1"}, map[string]interface{}{"action": "list_reminders"})
	if got := strings.Join(s.ran, ","); got != "query_events,query_events,delete_event,list_reminders" {
		t.Fatalf("ran %s", got)
	}
}

func TestReadsOverlapAtMostEightAtATime(t *testing.T) {
	s := &logStub{gate: make(chan struct{})}
	var args []map[string]interface{}
	for i := 0; i < 12; i++ {
		args = append(args, map[string]interface{}{"action": "query_events"})
	}
	runCalls(t, s, "do it", args...)
	if s.peak != 8 || len(s.ran) != 12 {
		t.Fatalf("peak=%d ran=%d", s.peak, len(s.ran))
	}
}
