package gateway

import (
	"net/http"
	"strconv"

	"github.com/JoyBoy0110/pixdroid/pkg/tools"
)

// handleWeatherOverlay gives the app's brief the keyed service's forecast, so keys and parsing stay in one place.
// 204 means no service has a key or answered: the app keeps Open-Meteo.
func (s *Server) handleWeatherOverlay(w http.ResponseWriter, r *http.Request) {
	lat, latErr := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lon, lonErr := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	if latErr != nil || lonErr != nil || !(lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180) {
		writeJSONError(w, http.StatusBadRequest, "lat and lon are required")
		return
	}
	s.cfg.RLock()
	cfg := s.cfg.Tools.Weather
	s.cfg.RUnlock()
	o := tools.NewWeatherSources().Fetch(r.Context(), cfg, lat, lon)
	if o == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, o)
}
