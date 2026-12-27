package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestWeather(t *testing.T) (*WeatherTool, func()) {
	mux := http.NewServeMux()
	mux.HandleFunc("/forecast", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("latitude") != "32.0800" {
			http.Error(w, "bad lat", 400)
			return
		}
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":21.4,"apparent_temperature":20.1,"weather_code":2,"wind_speed_10m":12},
			"daily":{"weather_code":[61],"temperature_2m_max":[24.2],"temperature_2m_min":[16.8],"precipitation_probability_max":[70]}}`))
	})
	mux.HandleFunc("/geo", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") == "Nowhere" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"results":[{"name":"Tel Aviv","country":"Israel","latitude":32.08,"longitude":34.78}]}`))
	})
	srv := httptest.NewServer(mux)
	tool := NewWeatherTool()
	tool.baseURL = srv.URL + "/forecast"
	tool.geocodingURL = srv.URL + "/geo"
	return tool, srv.Close
}

func TestWeatherTool_Coordinates(t *testing.T) {
	tool, done := newTestWeather(t)
	defer done()
	res := tool.Execute(context.Background(), map[string]interface{}{"latitude": 32.08, "longitude": 34.78})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.ForLLM)
	}
	for _, want := range []string{"21°C", "light rain", "high 24°C", "low 17°C", "70%"} {
		if !strings.Contains(res.ForLLM, want) {
			t.Errorf("result missing %q: %s", want, res.ForLLM)
		}
	}
}

func TestWeatherTool_CityAndErrors(t *testing.T) {
	tool, done := newTestWeather(t)
	defer done()
	res := tool.Execute(context.Background(), map[string]interface{}{"city": "Tel Aviv"})
	if res.IsError || !strings.Contains(res.ForLLM, "Tel Aviv, Israel") {
		t.Fatalf("city lookup failed: %+v", res)
	}
	if !tool.Execute(context.Background(), map[string]interface{}{"city": "Nowhere"}).IsError {
		t.Error("unknown city should error")
	}
	if !tool.Execute(context.Background(), map[string]interface{}{}).IsError {
		t.Error("missing arguments should error")
	}
	if !tool.Execute(context.Background(), map[string]interface{}{"latitude": 95.0, "longitude": 0.0}).IsError {
		t.Error("out-of-range coordinates should error")
	}
}

func TestWeatherTool_LaterDays(t *testing.T) {
	asked := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("forecast_days")
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":10,"apparent_temperature":10,"weather_code":1},
			"daily":{"time":["2026-12-27","2026-12-28"],"weather_code":[2,95],"temperature_2m_max":[20,16],"temperature_2m_min":[8,12],"precipitation_probability_max":[0,80]}}`))
	}))
	defer srv.Close()
	tool := NewWeatherTool()
	tool.baseURL = srv.URL
	for days, want := range map[interface{}]string{nil: "3", 1: "1", 40.0: "16"} {
		res := tool.Execute(context.Background(), map[string]interface{}{"latitude": 32.0, "longitude": 34.0, "days": days})
		if res.IsError || asked != want {
			t.Fatalf("days=%v asked=%s result=%s", days, asked, res.ForLLM)
		}
		if tomorrow := "Mon 2026-12-28: thunderstorm, high 16°C, low 12°C, chance of rain 80%"; !strings.Contains(res.ForLLM, tomorrow) {
			t.Errorf("missing tomorrow: %s", res.ForLLM)
		}
	}
}
