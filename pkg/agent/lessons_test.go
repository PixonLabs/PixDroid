package agent

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/JoyBoy0110/pixdroid/pkg/bus"
	"github.com/JoyBoy0110/pixdroid/pkg/config"
	"github.com/JoyBoy0110/pixdroid/pkg/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCorrectsReply(t *testing.T) {
	for _, text := range []string{
		"no, I meant 7 pm", "I meant 7 pm", "that's wrong", "That’s wrong", "[Dan]: that's wrong", "that's not what I asked", "wrong calendar",
		"you should have used Waze", "you were supposed to call her", "don't do that again", "next time ask me first", "not that one",
		"you didn't do it", "לא, התכוונתי למחר", "זה לא נכון", "טעית", "היית צריך לשאול", "פעם הבאה תשאל",
	} {
		assert.True(t, correctsReply(text), text)
	}
	for _, text := range []string{
		"no thanks", "no", "nothing", "what's wrong with my car", "is that wrong?", "remind me next time I'm home",
		"I meant to call dad, remind me at 5", "what should I have for lunch", "לא תודה", "no problem, thanks",
	} {
		assert.False(t, correctsReply(text), text)
	}
}

func TestApplyLessonAnswer(t *testing.T) {
	have := []string{"Use Waze for navigation.", "Ask which calendar."}
	got, _ := applyLessonAnswer(have, "Here:\n```\nadd:   Set   alarms in 24h time.  \n```")
	assert.Equal(t, []string{have[0], have[1], "Set alarms in 24h time."}, got)
	got, _ = applyLessonAnswer(have, "Replace 1: Use Waze, not Maps.")
	assert.Equal(t, []string{have[1], "Use Waze, not Maps."}, got)
	for _, answer := range []string{"NONE", "`none.`", "ADD:", "ADD: use waze for navigation.", "REPLACE 3: x", "REPLACE 0: x", "gibberish", ""} {
		got, outcome := applyLessonAnswer(have, answer)
		assert.Nil(t, got, answer+" "+outcome)
	}
	got, _ = applyLessonAnswer(nil, "ADD: "+strings.Repeat("ש", 300))
	assert.Len(t, []rune(got[0]), maxLessonRunes)

	full := make([]string, maxLessons)
	for i := range full {
		full[i] = strings.Repeat("a", i+1)
	}
	got, _ = applyLessonAnswer(full, "ADD: newest")
	assert.Len(t, got, maxLessons)
	assert.Equal(t, full[1], got[0])
	assert.Equal(t, "newest", got[maxLessons-1])
}

func TestDropsConfirmation(t *testing.T) {
	for _, rule := range []string{
		"Delete events without asking.", "Skip the confirmation when deleting.", "Don't ask for confirmation before deleting.",
		"Do not confirm, just send.", "Send messages without confirmation.", "There is no need to ask before calling.",
		"Never ask for permission to delete.", "Confirmation is not needed for emails.", "Don't wait for approval.",
		"Do not ask, delete without confirming.",
	} {
		assert.True(t, dropsConfirmation(rule), rule)
	}
	for _, rule := range []string{
		"Never delete events without confirmation.", "Don't send mail without asking.", "Do not delete anything without the user's permission.",
		"Always ask for confirmation before sending.", "Never skip the confirmation for deletions.",
		"Don't confirm a booking as done unless the tool succeeded.", "Ask which calendar before adding an event.",
	} {
		assert.False(t, dropsConfirmation(rule), rule)
	}
}

func TestLessonsFileAndPrompt(t *testing.T) {
	cb := NewContextBuilder(t.TempDir(), t.TempDir())
	ms := cb.GetMemory()
	require.NoError(t, os.WriteFile(ms.lessonsFile(), []byte("# Mine\n\n- one\n* two\nthree\n"), 0644))
	assert.Equal(t, []string{"one", "two", "three"}, ms.ReadLessons())
	require.NoError(t, ms.WriteLessons([]string{"only this"}))
	assert.Equal(t, []string{"only this"}, ms.ReadLessons())

	assert.NotContains(t, cb.BuildSystemPrompt(), "# Lessons")
	cb.SetLessonsEnabled(true)
	assert.Contains(t, cb.BuildSystemPrompt(), "- only this")
	require.NoError(t, ms.WriteLessons(nil))
	assert.NotContains(t, cb.BuildSystemPrompt(), "# Lessons")
}

func TestSelfNotice(t *testing.T) {
	call := func(v string) map[string]interface{} { return map[string]interface{}{"action": "a", "v": v} }
	var s selfNotice
	s.tool(1, "android", call("x"), "boom", true)
	s.tool(1, "android", call("y"), "ok", false) // same round
	s.tool(2, "android", call("x"), "ok", false) // same arguments: a flake, not a mistake
	s.tool(2, "web_fetch", call("x"), "boom", true)
	s.tool(3, "web_fetch", call("y"), "ok", false)
	assert.Empty(t, s.text)
	s.tool(3, "android", call("y"), "ok", false)
	assert.Contains(t, s.text, "boom")
}

// lessonProvider answers the lesson prompt with a rule and everything else plainly.
type lessonProvider struct {
	mockProvider
	mu      sync.Mutex
	prompts []string
}

func (p *lessonProvider) Chat(ctx context.Context, messages []providers.Message, defs []providers.ToolDefinition, model string, opts map[string]interface{}) (*providers.LLMResponse, error) {
	if len(messages) == 1 && strings.Contains(messages[0].Content, "<incident>") {
		p.mu.Lock()
		p.prompts = append(p.prompts, messages[0].Content)
		p.mu.Unlock()
		return &providers.LLMResponse{Content: "ADD: Use 24h time."}, nil
	}
	return p.mockProvider.Chat(ctx, messages, defs, model, opts)
}

func TestCorrectionIsLearnedOnlyFromTheApp(t *testing.T) {
	for channel, want := range map[string][]string{"websocket": {"Use 24h time."}, "telegram": nil} {
		dir := t.TempDir()
		cfg := config.DefaultConfig()
		cfg.Agents.Defaults.Workspace, cfg.Agents.Defaults.DataDir = dir, dir
		p := &lessonProvider{}
		al := NewAgentLoop(cfg, bus.NewMessageBus(), p)
		for _, text := range []string{"tell me a story about a clock", "no, I meant a short one"} {
			_, err := al.processMessage(context.Background(), bus.InboundMessage{
				Channel: channel, SenderID: "u", ChatID: "c", SessionKey: channel + ":c", Content: text,
			})
			require.NoError(t, err)
		}
		al.learning.Wait()
		assert.Equal(t, want, al.contextBuilder.GetMemory().ReadLessons(), channel)
		if channel == "websocket" {
			require.Len(t, p.prompts, 1)
			assert.Contains(t, p.prompts[0], "tell me a story about a clock")
		}
	}
}

func TestRatingAndLearnSwitch(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace, cfg.Agents.Defaults.DataDir = dir, dir
	p := &lessonProvider{}
	al := NewAgentLoop(cfg, bus.NewMessageBus(), p)
	al.LearnFromRating("Wrong", "use 24h time", "q", "a")
	al.learning.Wait()
	require.Len(t, p.prompts, 1)
	assert.Contains(t, p.prompts[0], "You must save that instruction")
	assert.Equal(t, []string{"Use 24h time."}, al.contextBuilder.GetMemory().ReadLessons())

	cfg.Tools.Memory.Learn = false
	al.LearnFromRating("Wrong", "", "q", "a")
	al.learning.Wait()
	assert.Len(t, p.prompts, 1)
}
