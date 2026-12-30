package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/JoyBoy0110/pixdroid/pkg/config"
)

// Keyed weather services, asked in the order of their ForecastWatch 2021-2024 Middle East rank.
// The Weather Channel ranks first but only gives new keys in the US and Canada, so it is not here.
// The first one that answers wins; Open-Meteo stays underneath for what they lack.

// WeatherOverlay is a service's answer under Open-Meteo's field names, so it can be laid over that answer.
type WeatherOverlay struct {
	Source  string             `json:"source"`
	Current map[string]float64 `json:"current,omitempty"`
	Hourly  WeatherSeries      `json:"hourly"`
	Daily   WeatherSeries      `json:"daily"`
}

// WeatherSeries is values per local time ("2006-01-02T15:00") or date.
type WeatherSeries struct {
	Time []string
	Vals map[string][]*float64
}

func (s WeatherSeries) MarshalJSON() ([]byte, error) {
	m := map[string]interface{}{"time": s.Time}
	for k, v := range s.Vals {
		m[k] = v
	}
	return json.Marshal(m)
}

func (s *WeatherSeries) add(t string, vals map[string]*float64) {
	if s.Vals == nil {
		s.Vals = map[string][]*float64{}
	}
	s.Time = append(s.Time, t)
	for k, v := range vals {
		s.Vals[k] = append(s.Vals[k], v)
	}
}

func (s WeatherSeries) at(key string, i int) *float64 {
	if i < len(s.Vals[key]) {
		return s.Vals[key][i]
	}
	return nil
}

// WeatherSources asks the keyed services. The URL fields are replaced in tests.
type WeatherSources struct {
	forecaURL, azureURL, owmURL                   string
	weatherAPIURL, visualCrossingURL, tomorrowURL string
	client                                        *http.Client
}

func NewWeatherSources() *WeatherSources {
	return &WeatherSources{
		forecaURL: "https://weatherapi.foreca.net",
		azureURL:  "https://atlas.microsoft.com",
		owmURL:    "https://api.openweathermap.org",

		weatherAPIURL:     "https://api.weatherapi.com",
		visualCrossingURL: "https://weather.visualcrossing.com",
		tomorrowURL:       "https://api.tomorrow.io",

		client: &http.Client{Timeout: 6 * time.Second},
	}
}

// Fetch returns the first answer with both hourly and daily data, or nil when none has a key or answers.
func (w *WeatherSources) Fetch(ctx context.Context, cfg config.WeatherToolsConfig, lat, lon float64) *WeatherOverlay {
	for _, s := range []struct {
		name string
		cfg  config.WeatherSourceConfig
		get  func(context.Context, string, float64, float64) *WeatherOverlay
	}{
		{"Microsoft", cfg.Microsoft, w.azure},
		{"Foreca", cfg.Foreca, w.foreca},
		{"OpenWeather", cfg.OpenWeather, w.openWeather},
		{"WeatherAPI", cfg.WeatherAPI, w.weatherAPI},
		{"Visual Crossing", cfg.VisualCrossing, w.visualCrossing},
		{"Tomorrow.io", cfg.Tomorrow, w.tomorrow},
	} {
		key := strings.TrimSpace(s.cfg.APIKey)
		if !s.cfg.Enabled || key == "" {
			continue
		}
		if o := s.get(ctx, key, lat, lon); o != nil && len(o.Hourly.Time) > 0 && len(o.Daily.Time) > 0 {
			o.Source = s.name
			return o
		}
	}
	return nil
}

// get returns false on any failure. Errors are dropped on purpose: they carry the URL, and the URL carries the key.
func (w *WeatherSources) get(ctx context.Context, u string, q url.Values, out interface{}) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"?"+q.Encode(), nil)
	if err != nil {
		return false
	}
	resp, err := w.client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return err == nil && json.Unmarshal(body, out) == nil
}

// together runs a service's requests side by side and reports which worked; a panic counts as a failed one.
func together(requests ...func() bool) []bool {
	ok := make([]bool, len(requests))
	var wg sync.WaitGroup
	for i, request := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { _ = recover() }()
			ok[i] = request()
		}()
	}
	wg.Wait()
	return ok
}

func num(v float64) *float64 { return &v }

func boolNum(b bool) *float64 {
	if b {
		return num(1)
	}
	return num(0)
}

func setIf(m map[string]float64, key string, v *float64) {
	if v != nil {
		m[key] = *v
	}
}

func cut(s string, n int) string {
	if len(s) < n {
		return s
	}
	return s[:n]
}

func at[T any](s []*T, i int) *T {
	if i >= 0 && i < len(s) {
		return s[i]
	}
	return nil
}

// ── OpenWeather (One Call 4.0) ───────────────────────────────────────────

// owmCode maps OpenWeather condition ids to the WMO codes Open-Meteo uses.
func owmCode(id int) *float64 {
	switch {
	case id >= 200 && id < 300:
		return num(95)
	case id >= 300 && id < 400:
		return num(53)
	case id == 500:
		return num(61)
	case id == 501:
		return num(63)
	case id >= 502 && id <= 504:
		return num(65)
	case id == 511 || (id >= 611 && id <= 616):
		return num(66)
	case id >= 520 && id < 600:
		return num(80)
	case id == 600:
		return num(71)
	case id == 601:
		return num(73)
	case id == 602:
		return num(75)
	case id >= 620 && id <= 622:
		return num(85)
	case id >= 700 && id < 800:
		return num(45)
	case id == 800:
		return num(0)
	case id == 801:
		return num(1)
	case id == 802:
		return num(2)
	case id == 803 || id == 804:
		return num(3)
	}
	return nil
}

type owmWeather []struct {
	ID   int    `json:"id"`
	Icon string `json:"icon"` // ends in "d" by day, "n" by night
}

func (w owmWeather) code() *float64 {
	if len(w) == 0 {
		return nil
	}
	return owmCode(w[0].ID)
}

func (w owmWeather) day() *float64 {
	if len(w) == 0 || w[0].Icon == "" {
		return nil
	}
	return boolNum(strings.HasSuffix(w[0].Icon, "d"))
}

func times(v *float64, by float64) *float64 {
	if v == nil {
		return nil
	}
	return num(math.Round(*v * by))
}

func (w *WeatherSources) openWeather(ctx context.Context, key string, lat, lon float64) *WeatherOverlay {
	q := url.Values{"lat": {fmt.Sprintf("%.4f", lat)}, "lon": {fmt.Sprintf("%.4f", lon)}, "units": {"metric"}, "appid": {key}}
	base := w.owmURL + "/data/4.0/onecall/"
	o := &WeatherOverlay{Current: map[string]float64{}}
	type record struct {
		Time     int64      `json:"dt"`
		Temp     *float64   `json:"temp"`
		Feels    *float64   `json:"feels_like"`
		Humidity *float64   `json:"humidity"`
		Wind     *float64   `json:"wind_speed"` // m/s
		WindDir  *float64   `json:"wind_deg"`
		Pop      *float64   `json:"pop"` // 0 to 1
		Weather  owmWeather `json:"weather"`
	}
	type answer struct {
		Offset int64    `json:"timezone_offset"`
		Data   []record `json:"data"`
	}
	local := func(a answer, t int64) string { return time.Unix(t+a.Offset, 0).UTC().Format("2006-01-02T15:04") }

	// shortcut: one page is 20 hours, later hours stay Open-Meteo's; follow "next" if the far hours matter.
	var h, c answer
	var d struct {
		Offset int64 `json:"timezone_offset"`
		Data   []struct {
			Time int64 `json:"dt"`
			Temp struct {
				Min *float64 `json:"min"`
				Max *float64 `json:"max"`
			} `json:"temp"`
			Pop     *float64   `json:"pop"`
			Weather owmWeather `json:"weather"`
		} `json:"data"`
	}
	ok := together(
		func() bool { return w.get(ctx, base+"timeline/1h", q, &h) },
		func() bool { return w.get(ctx, base+"timeline/1day", q, &d) },
		func() bool { return w.get(ctx, base+"current", q, &c) },
	)
	if !ok[0] || !ok[1] {
		return nil
	}
	for _, r := range h.Data {
		o.Hourly.add(local(h, r.Time), map[string]*float64{
			"temperature_2m": r.Temp, "precipitation_probability": times(r.Pop, 100), "weather_code": r.Weather.code(), "is_day": r.Weather.day(),
		})
	}

	for _, r := range d.Data {
		o.Daily.add(cut(local(answer{Offset: d.Offset}, r.Time), 10), map[string]*float64{
			"temperature_2m_max": r.Temp.Max, "temperature_2m_min": r.Temp.Min,
			"precipitation_probability_max": times(r.Pop, 100), "weather_code": r.Weather.code(),
		})
	}

	if ok[2] && len(c.Data) > 0 {
		r := c.Data[0]
		setIf(o.Current, "temperature_2m", r.Temp)
		setIf(o.Current, "apparent_temperature", r.Feels)
		setIf(o.Current, "relative_humidity_2m", r.Humidity)
		setIf(o.Current, "wind_speed_10m", times(r.Wind, 3.6))
		setIf(o.Current, "wind_direction_10m", r.WindDir)
		setIf(o.Current, "weather_code", r.Weather.code())
		setIf(o.Current, "is_day", r.Weather.day())
	}
	return o
}

// ── Microsoft (Azure Maps) ───────────────────────────────────────────────

var azureCodes = map[int]float64{
	1: 0, 2: 1, 3: 2, 4: 2, 5: 1, 6: 3, 7: 3, 8: 3, 11: 45, 12: 80, 13: 80, 14: 80, 15: 95, 16: 95, 17: 95, 18: 63,
	19: 71, 20: 71, 21: 71, 22: 73, 23: 73, 24: 66, 25: 66, 26: 66, 29: 71, 30: 0, 31: 1, 32: 1,
	33: 0, 34: 1, 35: 2, 36: 2, 37: 1, 38: 3, 39: 80, 40: 80, 41: 95, 42: 95, 43: 71, 44: 73,
}

func azureCode(icon *int) *float64 {
	if icon != nil {
		if c, ok := azureCodes[*icon]; ok {
			return num(c)
		}
	}
	return nil
}

type azureValue struct {
	Value *float64 `json:"value"`
}

func (w *WeatherSources) azure(ctx context.Context, key string, lat, lon float64) *WeatherOverlay {
	q := url.Values{"api-version": {"1.1"}, "query": {fmt.Sprintf("%.4f,%.4f", lat, lon)}, "subscription-key": {key}}
	with := func(duration string) url.Values {
		c := url.Values{"duration": {duration}}
		for k, v := range q {
			c[k] = v
		}
		return c
	}
	o := &WeatherOverlay{Current: map[string]float64{}}

	var h struct {
		Forecasts []struct {
			Date  string     `json:"date"`
			Temp  azureValue `json:"temperature"`
			Pop   *float64   `json:"precipitationProbability"`
			Icon  *int       `json:"iconCode"`
			IsDay *bool      `json:"isDaylight"`
		} `json:"forecasts"`
	}

	type half struct {
		Icon *int     `json:"iconCode"`
		Pop  *float64 `json:"precipitationProbability"`
	}
	var d struct {
		Forecasts []struct {
			Date string `json:"date"`
			Temp struct {
				Min azureValue `json:"minimum"`
				Max azureValue `json:"maximum"`
			} `json:"temperature"`
			Day   half `json:"day"`
			Night half `json:"night"`
		} `json:"forecasts"`
	}

	var c struct {
		Results []struct {
			Temp     azureValue `json:"temperature"`
			Feels    azureValue `json:"realFeelTemperature"`
			Humidity *float64   `json:"relativeHumidity"`
			Icon     *int       `json:"iconCode"`
			IsDay    *bool      `json:"isDayTime"`
			Wind     struct {
				Speed     azureValue `json:"speed"`
				Direction struct {
					Degrees *float64 `json:"degrees"`
				} `json:"direction"`
			} `json:"wind"`
		} `json:"results"`
	}
	ok := together(
		func() bool {
			u := w.azureURL + "/weather/forecast/hourly/json"
			return w.get(ctx, u, with("72"), &h) || w.get(ctx, u, with("24"), &h)
		},
		func() bool {
			u := w.azureURL + "/weather/forecast/daily/json"
			return w.get(ctx, u, with("10"), &d) || w.get(ctx, u, with("5"), &d)
		},
		func() bool { return w.get(ctx, w.azureURL+"/weather/currentConditions/json", q, &c) },
	)
	if !ok[0] || !ok[1] {
		return nil
	}
	for _, f := range h.Forecasts {
		var day *float64
		if f.IsDay != nil {
			day = boolNum(*f.IsDay)
		}
		o.Hourly.add(cut(f.Date, 16), map[string]*float64{
			"temperature_2m": f.Temp.Value, "precipitation_probability": f.Pop, "weather_code": azureCode(f.Icon), "is_day": day,
		})
	}

	for _, f := range d.Forecasts {
		pop := f.Day.Pop
		if n := f.Night.Pop; n != nil && (pop == nil || *n > *pop) {
			pop = n
		}
		o.Daily.add(cut(f.Date, 10), map[string]*float64{
			"temperature_2m_max": f.Temp.Max.Value, "temperature_2m_min": f.Temp.Min.Value,
			"precipitation_probability_max": pop, "weather_code": azureCode(f.Day.Icon),
		})
	}

	if ok[2] && len(c.Results) > 0 {
		r := c.Results[0]
		setIf(o.Current, "temperature_2m", r.Temp.Value)
		setIf(o.Current, "apparent_temperature", r.Feels.Value)
		setIf(o.Current, "relative_humidity_2m", r.Humidity)
		setIf(o.Current, "wind_speed_10m", r.Wind.Speed.Value)
		setIf(o.Current, "wind_direction_10m", r.Wind.Direction.Degrees)
		setIf(o.Current, "weather_code", azureCode(r.Icon))
		if r.IsDay != nil {
			o.Current["is_day"] = *boolNum(*r.IsDay)
		}
	}
	return o
}

// ── Foreca ───────────────────────────────────────────────────────────────

// forecaCode reads a symbol like "d421": day/night, cloudiness 0-6, precipitation 0-4, type 0 rain 1 sleet 2 snow.
func forecaCode(sym string) *float64 {
	if len(sym) != 4 {
		return nil
	}
	cloud, rate, kind := sym[1]-'0', sym[2]-'0', sym[3]-'0'
	if cloud > 6 || rate > 4 || kind > 2 {
		return nil
	}
	switch {
	case rate == 4:
		return num(95)
	case rate > 0 && kind == 1:
		return num(66)
	case rate > 0 && kind == 2:
		return num([]float64{71, 85, 73}[rate-1])
	case rate > 0:
		return num([]float64{61, 80, 63}[rate-1])
	}
	return num([]float64{0, 1, 2, 3, 3, 1, 45}[cloud])
}

func forecaDay(sym string) *float64 {
	if sym == "" {
		return nil
	}
	return boolNum(sym[0] == 'd')
}

func (w *WeatherSources) foreca(ctx context.Context, key string, lat, lon float64) *WeatherOverlay {
	loc := fmt.Sprintf("%.4f,%.4f", lon, lat) // Foreca takes longitude first
	with := func(periods string) url.Values {
		return url.Values{"token": {key}, "windunit": {"KMH"}, "periods": {periods}}
	}
	o := &WeatherOverlay{Current: map[string]float64{}}
	type point struct {
		Time     string   `json:"time"`
		Date     string   `json:"date"`
		Symbol   string   `json:"symbol"`
		Temp     *float64 `json:"temperature"`
		Feels    *float64 `json:"feelsLikeTemp"`
		Max      *float64 `json:"maxTemp"`
		Min      *float64 `json:"minTemp"`
		Pop      *float64 `json:"precipProb"`
		Humidity *float64 `json:"relHumidity"`
		Wind     *float64 `json:"windSpeed"`
		WindDir  *float64 `json:"windDir"`
	}
	var h, d struct {
		Forecast []point `json:"forecast"`
	}
	var c struct {
		Current point `json:"current"`
	}
	ok := together(
		func() bool { return w.get(ctx, w.forecaURL+"/api/v1/forecast/hourly/"+loc, with("72"), &h) },
		func() bool { return w.get(ctx, w.forecaURL+"/api/v1/forecast/daily/"+loc, with("14"), &d) },
		func() bool { return w.get(ctx, w.forecaURL+"/api/v1/current/"+loc, with("1"), &c) },
	)
	if !ok[0] || !ok[1] {
		return nil
	}
	for _, p := range h.Forecast {
		o.Hourly.add(cut(p.Time, 16), map[string]*float64{
			"temperature_2m": p.Temp, "precipitation_probability": p.Pop, "weather_code": forecaCode(p.Symbol), "is_day": forecaDay(p.Symbol),
		})
	}
	for _, p := range d.Forecast {
		o.Daily.add(cut(p.Date, 10), map[string]*float64{
			"temperature_2m_max": p.Max, "temperature_2m_min": p.Min, "precipitation_probability_max": p.Pop, "weather_code": forecaCode(p.Symbol),
		})
	}
	if ok[2] {
		r := c.Current
		setIf(o.Current, "temperature_2m", r.Temp)
		setIf(o.Current, "apparent_temperature", r.Feels)
		setIf(o.Current, "relative_humidity_2m", r.Humidity)
		setIf(o.Current, "wind_speed_10m", r.Wind)
		setIf(o.Current, "wind_direction_10m", r.WindDir)
		setIf(o.Current, "weather_code", forecaCode(r.Symbol))
		setIf(o.Current, "is_day", forecaDay(r.Symbol))
	}
	return o
}
