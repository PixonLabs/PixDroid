package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func TestWeatherSources_FreeServices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/v1/forecast.json":
			_, _ = w.Write([]byte(`{"current":{"temp_c":19,"condition":{"code":1003}},"forecast":{"forecastday":[{"date":"2026-12-30",
				"day":{"maxtemp_c":19,"mintemp_c":11,"daily_chance_of_rain":20,"condition":{"code":1240}},
				"hour":[{"time":"2026-12-30 12:00","temp_c":19,"chance_of_rain":12,"is_day":1,"condition":{"code":1000}}]}]}}`))
		case strings.HasPrefix(p, "/VisualCrossingWebServices/"):
			_, _ = w.Write([]byte(`{"days":[{"datetime":"2026-12-30","tempmax":19,"tempmin":11,"precipprob":20,"icon":"rain",
				"hours":[{"datetime":"12:00:00","temp":19,"precipprob":12,"icon":"partly-cloudy-day"}]}]}`))
		case p == "/v4/timelines":
			_, _ = w.Write([]byte(`{"data":{"timelines":[{"timestep":"1h","intervals":[{"startTime":"2026-12-30T12:00:00+02:00","values":{"temperature":19,"precipitationProbability":12,"weatherCode":1101,"windSpeed":10}}]},
				{"timestep":"1d","intervals":[{"startTime":"2026-12-30T06:00:00+02:00","values":{"temperatureMax":19,"temperatureMin":11,"precipitationProbability":20,"weatherCode":4001}}]}]}}`))
		}
	}))
	defer srv.Close()
	ws := NewWeatherSources()
	ws.weatherAPIURL, ws.visualCrossingURL, ws.tomorrowURL = srv.URL, srv.URL, srv.URL
	on := config.WeatherSourceConfig{Enabled: true, APIKey: "k"}
	for name, cfg := range map[string]config.WeatherToolsConfig{
		"WeatherAPI": {WeatherAPI: on}, "Visual Crossing": {VisualCrossing: on}, "Tomorrow.io": {Tomorrow: on},
	} {
		o := ws.Fetch(context.Background(), cfg, 32, 34)
		if o == nil || o.Source != name || o.Hourly.Time[0] != "2026-12-30T12:00" || o.Daily.Time[0] != "2026-12-30" ||
			*o.Hourly.at("precipitation_probability", 0) != 12 || *o.Daily.at("temperature_2m_max", 0) != 19 {
			t.Errorf("%s: unexpected %+v", name, o)
		}
	}
}

func TestWeatherSources_AsksItsThreeRequestsTogether(t *testing.T) {
	for name, pick := range map[string]func(config.WeatherSourceConfig) config.WeatherToolsConfig{
		"azure": func(c config.WeatherSourceConfig) config.WeatherToolsConfig {
			return config.WeatherToolsConfig{Microsoft: c}
		},
		"openWeather": func(c config.WeatherSourceConfig) config.WeatherToolsConfig {
			return config.WeatherToolsConfig{OpenWeather: c}
		},
		"foreca": func(c config.WeatherSourceConfig) config.WeatherToolsConfig {
			return config.WeatherToolsConfig{Foreca: c}
		},
	} {
		arrived, all := make(chan struct{}, 3), make(chan struct{})
		go func() {
			for i := 0; i < 3; i++ {
				<-arrived
			}
			close(all)
		}()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			arrived <- struct{}{}
			select {
			case <-all:
			case <-time.After(2 * time.Second):
				t.Errorf("%s: requests did not overlap", name)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		ws := NewWeatherSources()
		ws.azureURL, ws.owmURL, ws.forecaURL = srv.URL, srv.URL, srv.URL
		ws.Fetch(context.Background(), pick(config.WeatherSourceConfig{Enabled: true, APIKey: "k"}), 32, 34)
		srv.Close()
	}
}

func TestWeatherTool_OpenMeteoFailingIsStillAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	tool := NewWeatherTool()
	tool.baseURL, tool.sources.forecaURL = srv.URL, srv.URL
	tool.Config.Foreca = config.WeatherSourceConfig{Enabled: true, APIKey: "k"}
	res := tool.Execute(context.Background(), map[string]interface{}{"latitude": 32.0, "longitude": 34.0})
	if !res.IsError || !strings.Contains(res.ForLLM, "could not get the weather") {
		t.Fatal(res.ForLLM)
	}
}
