package tools

import "fmt"

func init() {
	registerCategoryValidator(validateNotificationsParams, "read_notifications")
	registerCategoryValidator(validateBriefDataParams, briefDataAction)
}

// briefDataAction is how the daily brief reads the phone's news and prices. It is left out of the advertised
// actions so it costs no prompt tokens, and it only reads.
const briefDataAction = "brief_data"

func validateBriefDataParams(_ string, args map[string]interface{}) (map[string]interface{}, error) {
	card := toString(args["card"])
	if card != "news" && card != "investments" {
		return nil, fmt.Errorf("brief_data: card must be news or investments")
	}
	return map[string]interface{}{"card": card}, nil
}

func validateNotificationsParams(action string, args map[string]interface{}) (map[string]interface{}, error) {
	params := make(map[string]interface{})

	if action == "read_notifications" {
		// Set by the daily brief (not part of the model's schema) so the phone drops the apps ignored there.
		if v, ok := args["brief"].(bool); ok && v {
			params["brief"] = true
		}
		if v, ok := toInt(args["since_minutes"]); ok && v > 0 {
			params["since_minutes"] = v
		}
		if v, ok := toInt(args["limit"]); ok && v > 0 {
			params["limit"] = v
		}
		if v := toString(args["app"]); v != "" {
			params["app"] = v
		}
	}

	return params, nil
}
