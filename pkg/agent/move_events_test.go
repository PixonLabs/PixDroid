package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/JoyBoy0110/pixdroid/pkg/bus"
	"github.com/JoyBoy0110/pixdroid/pkg/providers"
	"github.com/JoyBoy0110/pixdroid/pkg/tools"
)

func TestHistoryTurnOrder(t *testing.T) {
	call := providers.Message{Role: "assistant", ToolCalls: []providers.ToolCall{{ID: "a"}}}
	result := providers.Message{Role: "tool", ToolCallID: "a", Content: "x"}
	got := sanitizeToolMessages([]providers.Message{call, result, {Role: "assistant", Content: "old"},
		{Role: "user", Content: "q"}, {Role: "assistant", Content: "looking"}, call, result})
	if len(got) != 3 || got[0].Role != "user" || got[1].Content != "looking" || len(got[1].ToolCalls) != 1 {
		t.Fatalf("bad order: %+v", got)
	}
}

func TestSummaryKeepsWholeTurn(t *testing.T) {
	al := NewAgentLoop(testConfig(t), bus.NewMessageBus(), &mockProvider{})
	for _, role := range []string{"user", "assistant", "user", "assistant", "tool", "assistant", "tool", "assistant"} {
		al.sessions.AddMessage("s", role, role)
	}
	al.summarizeSession("s")
	if h := al.sessions.GetHistory("s"); len(h) != 6 || h[0].Role != "user" {
		t.Fatalf("kept history must start at the user message: %+v", h)
	}
}

// lookupThenFail asks for one tool call and then fails, like a rate limit followed by a refused request.
func lookupThenFail(action string) *scriptProvider {
	return &scriptProvider{replies: []*providers.LLMResponse{{ToolCalls: []providers.ToolCall{{
		ID: "c1", Name: "android", Arguments: map[string]interface{}{"action": action},
	}}}}}
}

func TestFailedModelAfterLookupSaysNothingChanged(t *testing.T) {
	al := NewAgentLoop(testConfig(t), bus.NewMessageBus(), lookupThenFail("query_events"))
	al.RegisterTool(fakeAndroidTool{})
	got, err := al.processMessage(context.Background(), bus.InboundMessage{Channel: "websocket", SenderID: "u",
		ChatID: "c", SessionKey: "s", Content: "delete those and add them to the calendar named Army"})
	if err != nil || !strings.HasPrefix(got, "Nothing was changed") || strings.Contains(got, "<pixcal>") {
		t.Fatalf("got %q, %v", got, err)
	}
}

type movedTool struct{ fakeAndroidTool }

func (movedTool) Execute(context.Context, map[string]interface{}) *tools.ToolResult {
	return tools.NewToolResult("Moved 8 of 8 events to Army.")
}

func TestMoveRepliesWithoutSecondCall(t *testing.T) {
	p := lookupThenFail("move_events")
	al := NewAgentLoop(testConfig(t), bus.NewMessageBus(), p)
	al.RegisterTool(movedTool{})
	got, err := al.processMessage(context.Background(), bus.InboundMessage{Channel: "websocket", SenderID: "u",
		ChatID: "c", SessionKey: "s", Content: "move those to Army"})
	if err != nil || got != "Moved 8 of 8 events to Army." || len(p.seen) != 1 {
		t.Fatalf("got %q after %d calls, %v", got, len(p.seen), err)
	}
}
