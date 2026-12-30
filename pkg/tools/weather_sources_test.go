package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JoyBoy0110/pixdroid/pkg/config"
)

func TestWeatherSources_NextOneAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case strings.HasPrefix(p, "/v3/"): // The Weather Channel is down
			w.WriteHeader(http.StatusInternalServerError)
		case strings.Contains(p, "/forecast/hourly/34.7800,32.0800"):
			_, _ = w.Write([]byte(`{"forecast":[{"time":"2026-12-30T12:00+02:00","symbol":"d220","temperature":19,"precipProb":12}]}`))
		case strings.Contains(p, "/forecast/daily/"):
			_, _ = w.Write([]byte(`{"forecast":[{"date":"2026-12-30","symbol":"d000","maxTemp":19,"minTemp":11,"precipProb":20}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ws := NewWeatherSources()
	ws.twcURL, ws.forecaURL, ws.azureURL = srv.URL, srv.URL, srv.URL
	on := config.WeatherSourceConfig{Enabled: true, APIKey: "k"}
	o := ws.Fetch(context.Background(), config.WeatherToolsConfig{WeatherChannel: on, Foreca: on}, 32.08, 34.78)
	if o == nil || o.Source != "Foreca" {
		t.Fatalf("want Foreca, got %+v", o)
	}
	b, _ := json.Marshal(o)
	for _, want := range []string{`"2026-12-30T12:00"`, `"precipitation_probability":[12]`, `"weather_code":[80]`, `"temperature_2m_min":[11]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s in %s", want, b)
		}
	}
	off := config.WeatherSourceConfig{APIKey: "k"}
	if ws.Fetch(context.Background(), config.WeatherToolsConfig{Foreca: off}, 32.08, 34.78) != nil {
		t.Error("a switched-off service was asked")
	}
}

func TestWeatherSources_WeatherChannel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/wx/forecast/hourly/1day": // a plan without the 2-day forecast
			_, _ = w.Write([]byte(`{"validTimeLocal":["2026-12-30T12:00:00+0200"],"temperature":[19],"precipChance":[12],"iconCode":[30],"dayOrNight":["D"]}`))
		case "/v3/wx/forecast/daily/7day":
			_, _ = w.Write([]byte(`{"validTimeLocal":["2026-12-30T07:00:00+0200"],"calendarDayTemperatureMax":[19],"calendarDayTemperatureMin":[11],"daypart":[{"precipChance":[null,20],"iconCode":[null,29]}]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	ws := NewWeatherSources()
	ws.twcURL = srv.URL
	o := ws.Fetch(context.Background(), config.WeatherToolsConfig{WeatherChannel: config.WeatherSourceConfig{Enabled: true, APIKey: "k"}}, 32, 34)
	if o == nil || o.Source != "The Weather Channel" || *o.Daily.at("precipitation_probability_max", 0) != 20 || *o.Hourly.at("weather_code", 0) != 2 {
		t.Fatalf("unexpected %+v", o)
	}
}
