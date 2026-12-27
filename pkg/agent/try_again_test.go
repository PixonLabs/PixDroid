package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JoyBoy0110/pixdroid/pkg/bus"
	"github.com/JoyBoy0110/pixdroid/pkg/providers"
)

func outgoingLast(msgs ...providers.Message) string {
	out := withClock(msgs, time.Now())
	return out[len(out)-1].Content
}

func TestAppNoteIsNotTheUsersText(t *testing.T) {
	got := outgoingLast(providers.Message{Role: "user", Content: "and tel aviv"})
	if !strings.Contains(got, "The user did not write this") || strings.Contains(got, "answer was wrong") || !strings.HasSuffix(got, "]\nand tel aviv") {
		t.Fatalf("got %q", got)
	}
}

func TestTryAgainKeepsTheRealRequest(t *testing.T) {
	msgs := []providers.Message{
		{Role: "user", Content: "Daily brief. Do these"},
		{Role: "user", Content: "what is the weather like in ramat hasharon tomorrow"},
		{Role: "assistant", Content: "clear"},
		{Role: "user", Content: "and tell aviv"},
		{Role: "assistant", Content: "dates"},
		{Role: "user", Content: "try again"},
	}
	got := outgoingLast(msgs...)
	for _, want := range []string{"answer was wrong", `"what is the weather like in ramat hasharon tomorrow", then "and tell aviv"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "Daily brief") {
		t.Errorf("the brief prompt is not a request: %q", got)
	}
	// Tools are chosen from the real requests, not from "try again".
	if recent := recentUserTexts(msgs); len(recent) != 2 || recent[0] != "and tell aviv" {
		t.Errorf("recent = %q", recent)
	}
	for text, want := range map[string]bool{"Try again!": true, "[Naor]: again": true, "נסה שוב": true,
		"try again tomorrow at 5": false, "set it again for Monday": false} {
		if isRetry(text) != want {
			t.Errorf("isRetry(%q) = %v", text, !want)
		}
	}
}

func TestFollowUpAndCalendarRules(t *testing.T) {
	if !strings.Contains(getToolCallStyle(), "asks the previous question again") || !strings.Contains(getCalendarSection(), "look them up first") {
		t.Fatal("follow-up or calendar rule missing from the prompt")
	}
}

func TestSummarizingPostsNothingInTheChat(t *testing.T) {
	msgBus := bus.NewMessageBus()
	al := NewAgentLoop(testConfig(t), msgBus, &scriptProvider{replies: []*providers.LLMResponse{{Content: "summary"}}})
	for i := 0; i < 50; i++ {
		al.sessions.AddMessage("s", "user", "hello")
	}
	al.maybeSummarize("s")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, busy := al.summarizing.Load("s"); !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("summarizing did not finish")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if m, ok := msgBus.SubscribeOutbound(ctx); ok {
		t.Fatalf("posted %q", m.Content)
	}
}
