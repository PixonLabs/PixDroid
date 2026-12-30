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
		case strings.HasPrefix(p, "/weather/"): // Microsoft is down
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
	ws.forecaURL, ws.azureURL = srv.URL, srv.URL
	on := config.WeatherSourceConfig{Enabled: true, APIKey: "k"}
	o := ws.Fetch(context.Background(), config.WeatherToolsConfig{Microsoft: on, Foreca: on}, 32.08, 34.78)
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

func TestWeatherSources_OpenWeather(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data/4.0/onecall/timeline/1h": // 1798624800 is 10:00 UTC, 12:00 at +02:00
			_, _ = w.Write([]byte(`{"timezone_offset":7200,"data":[{"dt":1798624800,"temp":19,"pop":0.12,"weather":[{"id":802,"icon":"03d"}]}]}`))
		case "/data/4.0/onecall/timeline/1day":
			_, _ = w.Write([]byte(`{"timezone_offset":7200,"data":[{"dt":1798624800,"temp":{"min":11,"max":19},"pop":0.2,"weather":[{"id":500,"icon":"10d"}]}]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	ws := NewWeatherSources()
	ws.owmURL = srv.URL
	o := ws.Fetch(context.Background(), config.WeatherToolsConfig{OpenWeather: config.WeatherSourceConfig{Enabled: true, APIKey: "k"}}, 32, 34)
	if o == nil || o.Source != "OpenWeather" || o.Hourly.Time[0] != "2026-12-30T12:00" || *o.Hourly.at("precipitation_probability", 0) != 12 || *o.Daily.at("weather_code", 0) != 61 {
		t.Fatalf("unexpected %+v", o)
	}
}
