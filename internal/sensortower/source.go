// Package sensortower turns feed sources into Sensor Tower API requests and
// their responses into feed snapshots. It holds no I/O, so it runs and is
// tested outside WebAssembly.
package sensortower

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Scheme is the URI scheme the plugin resolves.
const Scheme = "sensortower://"

// TokenParam is the query parameter that carries the API token. orc adds it
// to each request; a source must not.
const TokenParam = "auth_token"

// DefaultBaseURL is Sensor Tower's API.
const DefaultBaseURL = "https://api.sensortower.com"

// dateParams are the parameters whose values may be relative dates.
var dateParams = []string{"date", "start_date", "end_date"}

// SourceError is a source the plugin cannot map to a request.
type SourceError struct{ Msg string }

func (e *SourceError) Error() string { return e.Msg }

func sourceErrorf(format string, args ...any) error {
	return &SourceError{Msg: fmt.Sprintf(format, args...)}
}

// RequestURL maps a source to the API request that resolves it:
//
//	sensortower://ios/ad_intel/creatives/top?country=US&date=7d
//	GET {base}/v1/ios/ad_intel/creatives/top?country=US&date=2026-12-10
//
// The first segment is the platform (ios, android, unified) or any other top
// segment of the API; the rest of the path and the parameters pass through as
// Sensor Tower documents them. Relative dates resolve against now, in UTC.
func RequestURL(baseURL, source string, now time.Time) (string, error) {
	rest, ok := strings.CutPrefix(source, Scheme)
	if !ok {
		return "", sourceErrorf("%s is not a %s source", Redact(source), Scheme)
	}
	shown := Redact(source)

	u, err := url.Parse("x://" + rest)
	if err != nil {
		return "", sourceErrorf("%s: %v", shown, err)
	}
	path := strings.Trim(u.Path, "/")
	if u.Host == "" || path == "" {
		return "", sourceErrorf("%s must name a platform and an endpoint, such as %sios/ad_intel/creatives/top", shown, Scheme)
	}
	if u.User != nil || u.Port() != "" || u.Fragment != "" {
		return "", sourceErrorf("%s must be %s<platform>/<endpoint>?<parameters>", shown, Scheme)
	}

	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", sourceErrorf("%s: %v", shown, err)
	}
	if query.Has(TokenParam) {
		return "", sourceErrorf("%s holds an %s: remove it, and set the sensortower credential instead (ORC_CREDENTIAL_SENSORTOWER), so the token stays out of the project and orc.lock", shown, TokenParam)
	}

	for _, name := range dateParams {
		value := query.Get(name)
		if value == "" {
			continue
		}
		date, err := ResolveDate(value, now)
		if err != nil {
			return "", sourceErrorf("%s: %s: %v", shown, name, err)
		}
		query.Set(name, date)
	}

	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" {
		return "", sourceErrorf("base URL %q is not a URL", baseURL)
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/v1/" + u.Host + "/" + path
	base.RawQuery = query.Encode()

	return base.String(), nil
}

var tokenValue = regexp.MustCompile(`(?i)(` + TokenParam + `=)[^&#]*`)

// Redact hides an API token pasted into a source, for showing the source in
// an error.
func Redact(source string) string {
	return tokenValue.ReplaceAllString(source, "${1}REDACTED")
}

var relative = regexp.MustCompile(`^(\d+)([dw])$`)

// ResolveDate returns a date parameter as YYYY-MM-DD: an absolute date as is,
// or today, yesterday, Nd (N days ago) or Nw (N weeks ago), in UTC.
func ResolveDate(value string, now time.Time) (string, error) {
	today := now.UTC()

	switch value {
	case "today":
		return today.Format(time.DateOnly), nil
	case "yesterday":
		return today.AddDate(0, 0, -1).Format(time.DateOnly), nil
	}

	if m := relative.FindStringSubmatch(value); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return "", err
		}
		if m[2] == "w" {
			n *= 7
		}
		return today.AddDate(0, 0, -n).Format(time.DateOnly), nil
	}

	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return "", errors.New("must be a date (2026-12-01), today, yesterday, or a number of days or weeks ago (7d, 4w)")
	}

	return value, nil
}
