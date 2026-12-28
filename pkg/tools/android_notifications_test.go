package tools

import "testing"

func TestDailyBriefFlagReachesPhone(t *testing.T) {
	p, err := validateNotificationsParams("read_notifications", map[string]interface{}{"brief": true})
	if err != nil || p["brief"] != true {
		t.Fatalf("brief flag dropped: %v %v", p, err)
	}
	p, _ = validateNotificationsParams("read_notifications", nil)
	if _, ok := p["brief"]; ok {
		t.Fatalf("brief set without being asked: %v", p)
	}
}

func TestValidateBriefData(t *testing.T) {
	if p, err := validateBriefDataParams("brief_data", map[string]interface{}{"card": "news", "extra": 1}); err != nil || len(p) != 1 || p["card"] != "news" {
		t.Fatal(p, err)
	}
	if _, err := validateBriefDataParams("brief_data", map[string]interface{}{"card": "mail"}); err == nil {
		t.Fatal("an unknown card must be refused")
	}
	if !(&AndroidTool{}).isActionEnabled("brief_data") || ChangesSomething("android", map[string]interface{}{"action": "brief_data"}) {
		t.Fatal("brief_data is always on and only reads")
	}
}
