package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JoyBoy0110/pixdroid/pkg/config"
	"github.com/JoyBoy0110/pixdroid/pkg/logger"
)

const defaultForecastDays = 3 // today, tomorrow and the day after, without spending tokens on two weeks

// WeatherTool reads the forecast from Open-Meteo (free, no API key), improved by a keyed service when one is set up.
type WeatherTool struct {
	baseURL      string // forecast API
	geocodingURL string
	client       *http.Client
	sources      *WeatherSources
	Config       config.WeatherToolsConfig // the keyed services, empty means Open-Meteo only
}

func NewWeatherTool() *WeatherTool {
	return &WeatherTool{
		baseURL:      "https://api.open-meteo.com/v1/forecast",
		geocodingURL: "https://geocoding-api.open-meteo.com/v1/search",
		client:       &http.Client{Timeout: 12 * time.Second},
		sources:      NewWeatherSources(),
	}
}

func (t *WeatherTool) Name() string { return "weather" }

func (t *WeatherTool) Description() string {
	return "Current weather and the daily forecast (temperature, conditions, rain chance) for up to 16 days; use it, not a web search, for tomorrow or later dates. Give latitude and longitude (for example from the android get_current_location action) or a city name."
}

func (t *WeatherTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"latitude":  map[string]interface{}{"type": "number", "description": "Latitude"},
			"longitude": map[string]interface{}{"type": "number", "description": "Longitude"},
			"city":      map[string]interface{}{"type": "string", "description": "City name, used when coordinates are not given"},
			"days":      map[string]interface{}{"type": "integer", "description": "Days to forecast including today, 1-16 (default 3)"},
		},
	}
}

var weatherCodes = map[int]string{
	0: "clear sky", 1: "mostly clear", 2: "partly cloudy", 3: "overcast",
	45: "fog", 48: "freezing fog",
	51: "light drizzle", 53: "drizzle", 55: "heavy drizzle",
	61: "light rain", 63: "rain", 65: "heavy rain",
	66: "freezing rain", 67: "heavy freezing rain",
	71: "light snow", 73: "snow", 75: "heavy snow", 77: "snow grains",
	80: "light showers", 81: "showers", 82: "heavy showers",
	85: "snow showers", 86: "heavy snow showers",
	95: "thunderstorm", 96: "thunderstorm with hail", 99: "severe thunderstorm with hail",
}

func describeWeather(code int) string {
	if s, ok := weatherCodes[code]; ok {
		return s
	}
	return "unknown conditions"
}

func (t *WeatherTool) get(ctx context.Context, u string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("weather service returned HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(body, out)
}

func (t *WeatherTool) Execute(ctx context.Context, args map[string]interface{}) *ToolResult {
	lat, latOK := args["latitude"].(float64)
	lon, lonOK := args["longitude"].(float64)
	place := ""
	if !latOK || !lonOK {
		city := strings.TrimSpace(toString(args["city"]))
		if city == "" {
			return ErrorResult("weather needs latitude and longitude, or a city")
		}
		var geo struct {
			Results []struct {
				Name      string  `json:"name"`
				Country   string  `json:"country"`
				Latitude  float64 `json:"latitude"`
				Longitude float64 `json:"longitude"`
			} `json:"results"`
		}
		if err := t.get(ctx, t.geocodingURL+"?count=1&name="+url.QueryEscape(city), &geo); err != nil {
			return ErrorResult("could not look up the city: " + err.Error())
		}
		if len(geo.Results) == 0 {
			return ErrorResult("city not found: " + city)
		}
		lat, lon = geo.Results[0].Latitude, geo.Results[0].Longitude
		place = geo.Results[0].Name + ", " + geo.Results[0].Country
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return ErrorResult("coordinates out of range")
	}

	q := url.Values{}
	q.Set("latitude", fmt.Sprintf("%.4f", lat))
	q.Set("longitude", fmt.Sprintf("%.4f", lon))
	q.Set("current", "temperature_2m,apparent_temperature,weather_code,wind_speed_10m")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max")
	q.Set("timezone", "auto")
	days := defaultForecastDays
	switch n := args["days"].(type) {
	case float64:
		days = int(n)
	case int:
		days = n
	}
	q.Set("forecast_days", strconv.Itoa(min(max(days, 1), 16)))

	// The keyed service is asked alongside Open-Meteo. Buffered, so it never blocks when Open-Meteo fails.
	overlay := make(chan *WeatherOverlay, 1)
	go func(cfg config.WeatherToolsConfig) {
		var o *WeatherOverlay
		defer func() {
			if r := recover(); r != nil {
				logger.ErrorCF("tool", "Weather service crashed", map[string]interface{}{"panic": fmt.Sprint(r)})
			}
			overlay <- o
		}()
		o = t.sources.Fetch(ctx, cfg, lat, lon)
	}(t.Config)

	var f struct {
		Current struct {
			Temp    float64 `json:"temperature_2m"`
			Feels   float64 `json:"apparent_temperature"`
			Code    int     `json:"weather_code"`
			WindKmh float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Time []string  `json:"time"`
			Code []int     `json:"weather_code"`
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []float64 `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := t.get(ctx, t.baseURL+"?"+q.Encode(), &f); err != nil {
		return ErrorResult("could not get the weather: " + err.Error())
	}
	if len(f.Daily.Max) == 0 || len(f.Daily.Min) == 0 {
		return ErrorResult("the weather service returned no forecast")
	}

	source := "Open-Meteo"
	if o := <-overlay; o != nil {
		source = o.Source
		cur := func(k string, v *float64) {
			if n, ok := o.Current[k]; ok {
				*v = n
			}
		}
		cur("temperature_2m", &f.Current.Temp)
		cur("apparent_temperature", &f.Current.Feels)
		cur("wind_speed_10m", &f.Current.WindKmh)
		if n, ok := o.Current["weather_code"]; ok {
			f.Current.Code = int(n)
		}
		for i, date := range f.Daily.Time {
			for j, d := range o.Daily.Time {
				if d != date {
					continue
				}
				set := func(key string, into []float64) {
					if v := o.Daily.at(key, j); v != nil && i < len(into) {
						into[i] = *v
					}
				}
				set("temperature_2m_max", f.Daily.Max)
				set("temperature_2m_min", f.Daily.Min)
				set("precipitation_probability_max", f.Daily.Rain)
				if v := o.Daily.at("weather_code", j); v != nil && i < len(f.Daily.Code) {
					f.Daily.Code[i] = int(*v)
				}
			}
		}
	}

	var b strings.Builder
	if place != "" {
		fmt.Fprintf(&b, "Weather for %s\n", place)
	}
	fmt.Fprintf(&b, "Now: %.0f°C (feels like %.0f°C), %s, wind %.0f km/h\n", f.Current.Temp, f.Current.Feels, describeWeather(f.Current.Code), f.Current.WindKmh)
	today := describeWeather(f.Current.Code)
	if len(f.Daily.Code) > 0 {
		today = describeWeather(f.Daily.Code[0])
	}
	fmt.Fprintf(&b, "Today: %s, high %.0f°C, low %.0f°C", today, f.Daily.Max[0], f.Daily.Min[0])
	if len(f.Daily.Rain) > 0 {
		fmt.Fprintf(&b, ", chance of rain %.0f%%", f.Daily.Rain[0])
	}
	d := f.Daily
	for i := 1; i < min(len(d.Time), len(d.Code), len(d.Max), len(d.Min)); i++ {
		day, err := time.Parse("2006-01-02", d.Time[i])
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "\n%s: %s, high %.0f°C, low %.0f°C", day.Format("Mon 2006-01-02"), describeWeather(d.Code[i]), d.Max[i], d.Min[i])
		if i < len(d.Rain) {
			fmt.Fprintf(&b, ", chance of rain %.0f%%", d.Rain[i])
		}
	}
	fmt.Fprintf(&b, "\nSource: %s", source)
	return NewToolResult(b.String())
}
