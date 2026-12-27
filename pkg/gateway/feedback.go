package gateway

import (
	"encoding/json"
	"net/http"
)

type feedbackRequest struct {
	Reason     string `json:"reason"`
	ShouldHave string `json:"should_have"`
	Question   string `json:"question"`
	Answer     string `json:"answer"`
}

// POST /api/feedback {"reason","should_have","question","answer"} → {"status":"ok"}; learning happens in the background.
func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	var req feedbackRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}
	fn := s.feedback.Load()
	if fn == nil {
		http.Error(w, `{"error":"no LLM provider is configured"}`, http.StatusServiceUnavailable)
		return
	}
	(*fn)(req.Reason, req.ShouldHave, req.Question, req.Answer)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
