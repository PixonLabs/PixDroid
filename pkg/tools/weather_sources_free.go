package tools

// Free services without a ForecastWatch rank in the Middle East, asked after the ranked ones.

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// ── WeatherAPI.com ───────────────────────────────────────────────────────

// weatherAPICodes maps WeatherAPI condition codes, by the first code of each range, to WMO codes.
var weatherAPICodes = []struct {
	from int
	wmo  float64
}{
	{1000, 0}, {1003, 2}, {1006, 3}, {1030, 45}, {1063, 80}, {1066, 71}, {1069, 66}, {1087, 95}, {1114, 73}, {1117, 75},
	{1135, 45}, {1150, 53}, {1168, 66}, {1180, 61}, {1186, 63}, {1192, 65}, {1198, 66}, {1210, 71}, {1216, 73}, {1222, 75},
	{1237, 66}, {1240, 80}, {1243, 82}, {1249, 66}, {1255, 85}, {1261, 66}, {1273, 95},
}

type weatherAPICondition struct {
	Code int `json:"code"`
}

func (c weatherAPICondition) wmo() *float64 {
	var out *float64
	for _, r := range weatherAPICodes {
		if c.Code >= r.from && c.Code <= 1282 {
			out = num(r.wmo)
		}
	}
	return out
}

func (w *WeatherSources) weatherAPI(ctx context.Context, key string, lat, lon float64) *WeatherOverlay {
	q := url.Values{"key": {key}, "q": {fmt.Sprintf("%.4f,%.4f", lat, lon)}, "days": {"3"}}
	type now struct {
		Time      string              `json:"time"`
		Temp      *float64            `json:"temp_c"`
		Feels     *float64            `json:"feelslike_c"`
		Humidity  *float64            `json:"humidity"`
		Wind      *float64            `json:"wind_kph"`
		WindDir   *float64            `json:"wind_degree"`
		IsDay     *float64            `json:"is_day"`
		Rain      *float64            `json:"chance_of_rain"`
		Condition weatherAPICondition `json:"condition"`
	}
	var a struct {
		Current  now `json:"current"`
		Forecast struct {
			Days []struct {
				Date string `json:"date"`
				Day  struct {
					Max       *float64            `json:"maxtemp_c"`
					Min       *float64            `json:"mintemp_c"`
					Rain      *float64            `json:"daily_chance_of_rain"`
					Condition weatherAPICondition `json:"condition"`
				} `json:"day"`
				Hours []now `json:"hour"`
			} `json:"forecastday"`
		} `json:"forecast"`
	}
	if !w.get(ctx, w.weatherAPIURL+"/v1/forecast.json", q, &a) {
		return nil
	}
	o := &WeatherOverlay{Current: map[string]float64{}}
	for _, d := range a.Forecast.Days {
		o.Daily.add(d.Date, map[string]*float64{
			"temperature_2m_max": d.Day.Max, "temperature_2m_min": d.Day.Min,
			"precipitation_probability_max": d.Day.Rain, "weather_code": d.Day.Condition.wmo(),
		})
		for _, h := range d.Hours {
			o.Hourly.add(strings.Replace(h.Time, " ", "T", 1), map[string]*float64{
				"temperature_2m": h.Temp, "precipitation_probability": h.Rain, "weather_code": h.Condition.wmo(), "is_day": h.IsDay,
			})
		}
	}
	c := a.Current
	setIf(o.Current, "temperature_2m", c.Temp)
	setIf(o.Current, "apparent_temperature", c.Feels)
	setIf(o.Current, "relative_humidity_2m", c.Humidity)
	setIf(o.Current, "wind_speed_10m", c.Wind)
	setIf(o.Current, "wind_direction_10m", c.WindDir)
	setIf(o.Current, "is_day", c.IsDay)
	setIf(o.Current, "weather_code", c.Condition.wmo())
	return o
}

// ── Visual Crossing ──────────────────────────────────────────────────────

func visualCrossingCode(icon string) *float64 {
	switch {
	case icon == "":
		return nil
	case strings.Contains(icon, "thunder"):
		return num(95)
	case strings.Contains(icon, "snow"):
		return num(73)
	case strings.Contains(icon, "showers"):
		return num(80)
	case strings.Contains(icon, "rain"):
		return num(63)
	case strings.Contains(icon, "fog"):
		return num(45)
	case strings.HasPrefix(icon, "partly-cloudy"):
		return num(2)
	case icon == "cloudy":
		return num(3)
	}
	return num(0) // clear, wind
}

func iconDay(icon string) *float64 {
	switch {
	case strings.HasSuffix(icon, "-day"):
		return num(1)
	case strings.HasSuffix(icon, "-night"):
		return num(0)
	}
	return nil
}

func (w *WeatherSources) visualCrossing(ctx context.Context, key string, lat, lon float64) *WeatherOverlay {
	q := url.Values{"key": {key}, "unitGroup": {"metric"}, "include": {"days,hours,current"}}
	type point struct {
		Time     string   `json:"datetime"`
		Temp     *float64 `json:"temp"`
		Feels    *float64 `json:"feelslike"`
		Max      *float64 `json:"tempmax"`
		Min      *float64 `json:"tempmin"`
		Pop      *float64 `json:"precipprob"`
		Humidity *float64 `json:"humidity"`
		Wind     *float64 `json:"windspeed"`
		WindDir  *float64 `json:"winddir"`
		Icon     string   `json:"icon"`
		Hours    []point  `json:"hours"`
	}
	var a struct {
		Days    []point `json:"days"`
		Current point   `json:"currentConditions"`
	}
	// Two days ahead keeps a refresh at about 72 of the 1,000 free records.
	u := fmt.Sprintf("%s/VisualCrossingWebServices/rest/services/timeline/%.4f,%.4f/next2days", w.visualCrossingURL, lat, lon)
	if !w.get(ctx, u, q, &a) {
		return nil
	}
	o := &WeatherOverlay{Current: map[string]float64{}}
	for _, d := range a.Days {
		o.Daily.add(d.Time, map[string]*float64{
			"temperature_2m_max": d.Max, "temperature_2m_min": d.Min, "precipitation_probability_max": d.Pop, "weather_code": visualCrossingCode(d.Icon),
		})
		for _, h := range d.Hours {
			o.Hourly.add(d.Time+"T"+cut(h.Time, 5), map[string]*float64{
				"temperature_2m": h.Temp, "precipitation_probability": h.Pop, "weather_code": visualCrossingCode(h.Icon), "is_day": iconDay(h.Icon),
			})
		}
	}
	c := a.Current
	setIf(o.Current, "temperature_2m", c.Temp)
	setIf(o.Current, "apparent_temperature", c.Feels)
	setIf(o.Current, "relative_humidity_2m", c.Humidity)
	setIf(o.Current, "wind_speed_10m", c.Wind)
	setIf(o.Current, "wind_direction_10m", c.WindDir)
	setIf(o.Current, "weather_code", visualCrossingCode(c.Icon))
	setIf(o.Current, "is_day", iconDay(c.Icon))
	return o
}

// ── Tomorrow.io ──────────────────────────────────────────────────────────

var tomorrowCodes = map[int]float64{
	1000: 0, 1100: 1, 1101: 2, 1102: 3, 1001: 3, 2000: 45, 2100: 45, 4000: 53, 4001: 63, 4200: 61, 4201: 65,
	5000: 73, 5001: 71, 5100: 71, 5101: 75, 6000: 66, 6001: 66, 6200: 66, 6201: 67, 7000: 66, 7101: 67, 7102: 66, 8000: 95,
}

func tomorrowCode(c *int) *float64 {
	if c != nil {
		if v, ok := tomorrowCodes[*c]; ok {
			return num(v)
		}
	}
	return nil
}

func (w *WeatherSources) tomorrow(ctx context.Context, key string, lat, lon float64) *WeatherOverlay {
	// timezone=auto gives the place's local times, which is what the overlay is matched on.
	q := url.Values{
		"apikey": {key}, "location": {fmt.Sprintf("%.4f,%.4f", lat, lon)}, "timesteps": {"1h,1d"}, "units": {"metric"}, "timezone": {"auto"},
		"fields":  {"temperature,temperatureApparent,temperatureMax,temperatureMin,precipitationProbability,weatherCode,humidity,windSpeed,windDirection"},
		"endTime": {time.Now().Add(96 * time.Hour).UTC().Format(time.RFC3339)},
	}
	var a struct {
		Data struct {
			Timelines []struct {
				Step      string `json:"timestep"`
				Intervals []struct {
					Start  string `json:"startTime"`
					Values struct {
						Temp     *float64 `json:"temperature"`
						Feels    *float64 `json:"temperatureApparent"`
						Max      *float64 `json:"temperatureMax"`
						Min      *float64 `json:"temperatureMin"`
						Pop      *float64 `json:"precipitationProbability"`
						Code     *int     `json:"weatherCode"`
						Humidity *float64 `json:"humidity"`
						Wind     *float64 `json:"windSpeed"` // m/s
						WindDir  *float64 `json:"windDirection"`
					} `json:"values"`
				} `json:"intervals"`
			} `json:"timelines"`
		} `json:"data"`
	}
	if !w.get(ctx, w.tomorrowURL+"/v4/timelines", q, &a) {
		return nil
	}
	o := &WeatherOverlay{Current: map[string]float64{}}
	for _, line := range a.Data.Timelines {
		for i, p := range line.Intervals {
			v := p.Values
			switch line.Step {
			case "1d":
				o.Daily.add(cut(p.Start, 10), map[string]*float64{
					"temperature_2m_max": v.Max, "temperature_2m_min": v.Min, "precipitation_probability_max": v.Pop, "weather_code": tomorrowCode(v.Code),
				})
			case "1h":
				o.Hourly.add(cut(p.Start, 16), map[string]*float64{
					"temperature_2m": v.Temp, "precipitation_probability": v.Pop, "weather_code": tomorrowCode(v.Code),
				})
				if i == 0 { // the running hour is the current weather
					setIf(o.Current, "temperature_2m", v.Temp)
					setIf(o.Current, "apparent_temperature", v.Feels)
					setIf(o.Current, "relative_humidity_2m", v.Humidity)
					setIf(o.Current, "wind_speed_10m", times(v.Wind, 3.6))
					setIf(o.Current, "wind_direction_10m", v.WindDir)
					setIf(o.Current, "weather_code", tomorrowCode(v.Code))
				}
			}
		}
	}
	return o
}
