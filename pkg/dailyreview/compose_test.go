package dailyreview

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeTools struct {
	mu    sync.Mutex
	calls []string
	data  map[string]string
}

func (f *fakeTools) exec(_ context.Context, tool string, args map[string]interface{}) (string, error) {
	key := tool
	if a, ok := args["action"].(string); ok {
		key = tool + ":" + a
	}
	f.mu.Lock()
	f.calls = append(f.calls, key)
	f.mu.Unlock()
	if d, ok := f.data[key]; ok {
		if d == "ERR" {
			return "", errors.New("boom")
		}
		return d, nil
	}
	return "", errors.New("unexpected " + key)
}

func TestComposeRunsEachSectionWithItsOwnToolAndJoinsInOrder(t *testing.T) {
	ft := &fakeTools{data: map[string]string{
		"android:query_events":         "Events found: 1\n--- Title: Dentist Start: 2026-12-20T10:00:00",
		"android:read_notifications":   "No notifications",
		"android:get_current_location": "Latitude: 31.87\nLongitude: 34.74\n",
		"weather":                      "17° partly cloudy",
	}}
	var writes int
	var mu sync.Mutex
	in := ComposeInput{
		Sections: []string{SectionCalendar, SectionNotifications, SectionWeather},
		Now:      time.Date(2026, 12, 20, 7, 50, 0, 0, time.UTC),
		Exec:     ft.exec,
		Write: func(_ context.Context, sys, user string) (string, error) {
			mu.Lock()
			writes++
			mu.Unlock()
			switch {
			case strings.Contains(user, "Section: Weather"):
				return "- 17° and partly cloudy", nil
			case strings.Contains(user, "Section: Today's calendar"):
				return "- 10:00 Dentist", nil
			}
			return "Good morning. Dentist at 10:00.", nil // the greeting
		},
	}
	got := Compose(context.Background(), in)
	want := "Good morning. Dentist at 10:00.\n\n## ☀️ Weather\n- 17° and partly cloudy\n\n## 📅 Today\n- 10:00 Dentist\n\n## 🔔 Notifications\n- No new notifications."
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if writes != 3 { // weather, calendar, greeting; the empty notifications needed no model
		t.Fatalf("writes=%d", writes)
	}
	for _, need := range []string{"android:query_events", "android:read_notifications", "android:get_current_location", "weather"} {
		found := false
		for _, c := range ft.calls {
			found = found || c == need
		}
		if !found {
			t.Errorf("tool %s was not called: %v", need, ft.calls)
		}
	}
}

func TestComposeSurvivesBrokenSourcesAndModel(t *testing.T) {
	ft := &fakeTools{data: map[string]string{"android:query_events": "ERR", "android:get_current_location": "ERR"}}
	in := ComposeInput{
		Sections: []string{SectionCalendar, SectionWeather}, City: "",
		Now:   time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC),
		Exec:  ft.exec,
		Write: func(context.Context, string, string) (string, error) { return "", errors.New("down") },
	}
	got := Compose(context.Background(), in)
	if !strings.HasPrefix(got, "Good afternoon.") || !strings.Contains(got, "## 📅 Today\n- Today's calendar is not available right now.") || !strings.Contains(got, "## ☀️ Weather\n- Weather is not available right now.") {
		t.Fatal(got)
	}
}

func TestWeatherFallsBackToTheCity(t *testing.T) {
	ft := &fakeTools{data: map[string]string{"android:get_current_location": "ERR", "weather": "20° clear"}}
	in := ComposeInput{Sections: []string{SectionWeather}, City: "Yavne", Now: time.Now(), Exec: ft.exec,
		Write: func(context.Context, string, string) (string, error) { return "- 20° clear", nil }}
	if got := Compose(context.Background(), in); !strings.Contains(got, "- 20° clear") {
		t.Fatal(got)
	}
}

func TestParseLatLon(t *testing.T) {
	if lat, lon, ok := parseLatLon("Latitude: 31.87\nLongitude: 34.74\nAccuracy: 10m"); !ok || lat != 31.87 || lon != 34.74 {
		t.Fatal(lat, lon, ok)
	}
	if _, _, ok := parseLatLon("Could not determine location"); ok {
		t.Fatal("should fail")
	}
}

func TestBriefShowsOnlyTodaysRemindersAndNoEchoedNow(t *testing.T) {
	now := time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC)
	f := &fakeTools{data: map[string]string{
		"android:list_reminders": "Reminders (3):\n1: call mom, Mon 28 Dec 18:00\n2: send dad, Tue 29 Dec 09:00\n3: pills, Mon 28 Dec 08:00, every day",
		"memory:read_long_term":  "No long-term memory yet.",
	}}
	var asked string
	in := ComposeInput{Sections: []string{SectionMemory}, Now: now, Exec: f.exec,
		Write: func(_ context.Context, system, user string) (string, error) {
			if strings.Contains(user, "Section: Reminders") {
				asked = user
			}
			return "- Now: Mon 28 Dec 07:00.\n- ok", nil
		}}
	out := Compose(context.Background(), in)
	if !strings.Contains(asked, "call mom") || !strings.Contains(asked, "pills") || strings.Contains(asked, "send dad") {
		t.Errorf("reminders given to the model: %q", asked)
	}
	if strings.Contains(out, "Now: Mon 28") {
		t.Errorf("echoed instruction line: %q", out)
	}
	f.data["android:list_reminders"] = "Reminders (1):\n2: send dad, Tue 29 Dec 09:00"
	if out := Compose(context.Background(), in); !strings.Contains(out, "No reminders for today") {
		t.Errorf("want the empty line, got %q", out)
	}
}

func TestComposeNewsAndInvestments(t *testing.T) {
	run := func(news, investments string) string {
		return Compose(context.Background(), ComposeInput{
			Sections: []string{SectionNews, SectionInvestments, SectionNowPlaying}, Now: time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC),
			Exec: func(_ context.Context, _ string, args map[string]interface{}) (string, error) {
				switch args["card"] {
				case "news":
					return news, nil
				case "investments":
					return investments, nil
				}
				return "Song", nil
			},
			Write: func(_ context.Context, _, user string) (string, error) {
				if strings.Contains(user, "## 📰") || strings.Contains(user, "## 📈") {
					t.Errorf("the greeting saw news or prices: %s", user)
				}
				return "", errors.New("down")
			},
		})
	}
	// Model down: the first three headlines as they are; the phone's price line is used as is, after the news.
	got := run("- Not playing games, says minister (A)\n- Two (B)\n- Three (C)\n- Four (D)", "- Biggest moves: Teva ▲1.00%")
	want := "## 📰 News\n- Not playing games, says minister (A)\n- Two (B)\n- Three (C)\n\n## 📈 Investments\n- Biggest moves: Teva ▲1.00%\n\n## 🎵"
	if !strings.Contains(got, want) {
		t.Fatal(got)
	}
	// No investments set: no heading. A plain-text error from the phone is not shown as news.
	got = run("Unknown action: brief_data", "")
	if strings.Contains(got, "Investments") || !strings.Contains(got, "- News is not available right now.") {
		t.Fatal(got)
	}
}

func TestGreetingDoesNotWaitForInvestments(t *testing.T) {
	greeted := make(chan struct{})
	got := Compose(context.Background(), ComposeInput{
		Sections: []string{SectionInvestments, SectionNowPlaying}, Now: time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC),
		Exec: func(_ context.Context, _ string, args map[string]interface{}) (string, error) {
			if args["card"] != "investments" {
				return "Song", nil
			}
			select {
			case <-greeted:
				return "- Teva up", nil
			case <-time.After(5 * time.Second):
				return "", errors.New("the greeting waited")
			}
		},
		Write: func(_ context.Context, system, _ string) (string, error) {
			if strings.Contains(system, "a greeting that starts") {
				close(greeted)
				return "Good morning.", nil
			}
			return "- Song", nil
		},
	})
	if !strings.Contains(got, "- Teva up") {
		t.Fatal(got)
	}
}
