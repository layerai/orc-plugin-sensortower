package sensortower_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/layerai/orc-plugin-sensortower/internal/sensortower"
)

var now = time.Date(2026, 12, 17, 23, 30, 0, 0, time.FixedZone("PST", -8*3600)) // 2026-12-18 in UTC

func TestRequestURL(t *testing.T) {
	cases := map[string]struct {
		source, want string
	}{
		"top creatives": {
			"sensortower://ios/ad_intel/creatives/top?category=6014&country=US&network=TikTok&period=weekly&date=2026-12-07",
			"https://api.sensortower.com/v1/ios/ad_intel/creatives/top?category=6014&country=US&date=2026-12-07&network=TikTok&period=weekly",
		},
		"relative dates": {
			"sensortower://android/sales_report_estimates_comparison_attributes?measure=units&date=4w&end_date=yesterday",
			"https://api.sensortower.com/v1/android/sales_report_estimates_comparison_attributes?date=2026-11-20&end_date=2026-12-17&measure=units",
		},
		"store chart": {
			"sensortower://ios/ranking?category=6014&chart_type=topfreeapplications&country=US&date=today",
			"https://api.sensortower.com/v1/ios/ranking?category=6014&chart_type=topfreeapplications&country=US&date=2026-12-18",
		},
		"trailing slash": {"sensortower://unified/ad_intel/top_apps/?role=advertisers", "https://api.sensortower.com/v1/unified/ad_intel/top_apps?role=advertisers"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := sensortower.RequestURL(sensortower.DefaultBaseURL, tc.source, now)
			if err != nil || got != tc.want {
				t.Errorf("RequestURL = %q, %v\nwant %q", got, err, tc.want)
			}
		})
	}

	if got, _ := sensortower.RequestURL("http://127.0.0.1:8080/st/", "sensortower://ios/ranking", now); got != "http://127.0.0.1:8080/st/v1/ios/ranking" {
		t.Errorf("with a base URL path: %q", got)
	}
}

func TestRequestURLRefusals(t *testing.T) {
	cases := map[string]struct {
		source, problem string
	}{
		"other scheme":     {"layer://trends", "is not a sensortower:// source"},
		"no endpoint":      {"sensortower://ios", "must name a platform and an endpoint"},
		"token in source":  {"sensortower://ios/ranking?auth_token=st_123", "set the sensortower credential"},
		"bad date":         {"sensortower://ios/ranking?date=last+week", "date: must be a date"},
		"bad end date":     {"sensortower://ios/ranking?end_date=2026-13-01", "end_date: must be a date"},
		"port in platform": {"sensortower://ios:80/ranking", "must be sensortower://<platform>"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := sensortower.RequestURL(sensortower.DefaultBaseURL, tc.source, now)
			var sourceErr *sensortower.SourceError
			if !errors.As(err, &sourceErr) || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("err = %v, want %q", err, tc.problem)
			}
		})
	}

	// The token never appears in the error that refuses it.
	_, err := sensortower.RequestURL(sensortower.DefaultBaseURL, "sensortower://ios/ranking?auth_token=st_123", now)
	if strings.Contains(err.Error(), "st_123") {
		t.Errorf("the error repeats the token: %v", err)
	}
}

func TestSnapshot(t *testing.T) {
	cases := map[string]struct {
		body, want string
	}{
		"top creatives": {
			`{"count": 2, "ad_units": [
				{"id": "5f2a", "app_id": 284882215, "network": "TikTok", "creatives": [{"id": "c1", "creative_url": "https://x/c1.mp4"}]},
				{"id": "77b1", "app_id": 553834731, "network": "TikTok", "creatives": []}]}`,
			`[{"app_id":284882215,"creatives":[{"creative_url":"https://x/c1.mp4","id":"c1"}],"id":"5f2a","network":"TikTok","rank":1},
			  {"app_id":553834731,"creatives":[],"id":"77b1","network":"TikTok","rank":2}]`,
		},
		"top advertisers": {
			`{"apps": [{"app_id": 1482155847, "name": "Royal Match", "sov": 4.2}]}`,
			`[{"app_id":1482155847,"id":"1482155847","name":"Royal Match","rank":1,"sov":4.2}]`,
		},
		"store chart of IDs": {
			`{"ranking": [284882215, "com.king.candycrushsaga"]}`,
			`[{"id":"284882215","rank":1},{"id":"com.king.candycrushsaga","rank":2}]`,
		},
		"ranked estimates": {
			`[{"app_id": "com.supercell.clashroyale", "units_absolute": 120000}, {"unified_app_id": "5f1c", "units_absolute": 90000, "rank": 7}]`,
			`[{"app_id":"com.supercell.clashroyale","id":"com.supercell.clashroyale","rank":1,"units_absolute":120000},
			  {"id":"5f1c","rank":7,"unified_app_id":"5f1c","units_absolute":90000}]`,
		},
		"not a list": {
			`{"name": "Royal Match", "rating": 4.7}`,
			`{"name":"Royal Match","rating":4.7}`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := sensortower.Snapshot([]byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if a, b := canonical(t, got), canonical(t, json.RawMessage(tc.want)); a != b {
				t.Errorf("snapshot = %s\nwant       %s", a, b)
			}
		})
	}
}

func TestSnapshotRefusals(t *testing.T) {
	cases := map[string]struct {
		body, problem string
	}{
		"duplicate ids": {`{"data": [{"app_id": 1, "country": "US"}, {"app_id": 1, "country": "GB"}]}`, "items 1 and 2 share the id 1"},
		"no id":         {`{"apps": [{"name": "Royal Match"}]}`, "item 1 has none of id, app_id"},
		"not JSON":      {`<html>`, "not JSON"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := sensortower.Snapshot([]byte(tc.body)); err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("err = %v, want %q", err, tc.problem)
			}
		})
	}
}

func TestCheckResponse(t *testing.T) {
	cases := map[string]struct {
		status  int
		body    string
		message string // "" for no error
	}{
		"good":                {200, `{"apps": []}`, ""},
		"data and error key":  {200, `{"apps": [], "errors": []}`, ""},
		"unprocessable":       {422, `{"errors": [{"title": "Invalid country"}]}`, "Sensor Tower returned 422: Invalid country"},
		"unauthorized":        {401, ``, "Sensor Tower returned 401"},
		"error in a 200 body": {200, `{"error": "Invalid date"}`, "Sensor Tower returned 200: Invalid date"},
		"server error":        {503, `<html>busy</html>`, "Sensor Tower returned 503"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := sensortower.CheckResponse(tc.status, []byte(tc.body))
			switch {
			case tc.message == "" && err != nil:
				t.Errorf("err = %v, want none", err)
			case tc.message != "" && (err == nil || err.Error() != tc.message):
				t.Errorf("err = %v, want %q", err, tc.message)
			}
		})
	}
}

func canonical(t *testing.T, v any) string {
	t.Helper()

	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	data, _ = json.Marshal(out)

	return string(data)
}
