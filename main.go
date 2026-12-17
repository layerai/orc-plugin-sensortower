//go:build wasip1

// Command orc-plugin-sensortower is the ORC feed plugin for Sensor Tower. It
// resolves sensortower:// sources with Sensor Tower's API, sending every
// request through orc, which enforces the hosts and adds the API token the
// user approved as the auth_token parameter.
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o plugin.wasm .
package main

import (
	"errors"
	"strconv"
	"time"

	"github.com/layerai/orc/sdk"

	"github.com/layerai/orc-plugin-sensortower/internal/sensortower"
)

// Version is this plugin's version.
const Version = "0.0.0" // x-release-please-version

// hosts are the hosts the plugin calls. testHosts adds a local server for
// tests.
var hosts = append([]string{"api.sensortower.com"}, testHosts...)

func init() {
	sdk.Register(sdk.Plugin{
		Description: sdk.Description{
			Name:    "sensortower",
			Version: Version,
			Types:   []string{"feed"},
			Feed:    &sdk.FeedInfo{Schemes: []string{sensortower.Scheme}},
			Permissions: sdk.Permissions{
				Hosts: hosts,
				Credentials: []sdk.Credential{{
					Name:        "sensortower",
					Description: "A Sensor Tower API token, from Account Settings in Sensor Tower",
					Query:       sensortower.TokenParam,
				}},
			},
			Config: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"base_url": map[string]any{"type": "string", "description": "Another Sensor Tower API, instead of " + sensortower.DefaultBaseURL},
				},
			},
		},
		Feed: feed{},
	})
}

func main() {}

type feed struct{}

func (feed) Resolve(req sdk.FeedRequest) (any, error) {
	base := sensortower.DefaultBaseURL
	if v, ok := sdk.Config("base_url"); ok && v != "" {
		base = v
	}

	url, err := sensortower.RequestURL(base, req.Source, time.Now())
	if err != nil {
		return nil, sdk.Errorf(sdk.CodeInvalidInput, "%v", err)
	}

	resp, err := sdk.HTTP(sdk.HTTPRequest{
		Method:     "GET",
		URL:        url,
		Headers:    map[string]string{"Accept": "application/json", "User-Agent": "orc-plugin-sensortower/" + Version},
		Credential: "sensortower",
	})
	if err != nil {
		return nil, err
	}

	if err := sensortower.CheckResponse(resp.Status, resp.Body); err != nil {
		return nil, protocolError(resp, err)
	}

	snapshot, err := sensortower.Snapshot(resp.Body)
	if err != nil {
		return nil, sdk.Errorf(sdk.CodeRejected, "%v", err)
	}

	return snapshot, nil
}

// protocolError gives an API error orc's code for it, so orc retries what
// can succeed later and reports the rest. orc names the feed.
func protocolError(resp *sdk.HTTPResponse, err error) error {
	e := sdk.Errorf(sdk.CodeUnavailable, "%v", err)

	var apiErr *sensortower.APIError
	if !errors.As(err, &apiErr) {
		return e
	}

	switch status := apiErr.Status; {
	case status == 401:
		e.Code = sdk.CodeUnauthorized
		e.Message += ": check the token in ORC_CREDENTIAL_SENSORTOWER"
	case status == 403:
		e.Code = sdk.CodeForbidden
		e.Message += ": the token's plan may not include this endpoint, platform or country"
	case status == 404:
		e.Code = sdk.CodeNotFound
	case status == 400 || status == 422:
		e.Code = sdk.CodeRejected
	case status == 429:
		e.Code, e.Retryable = sdk.CodeRateLimited, true
		if seconds, err := strconv.Atoi(resp.Headers["retry-after"]); err == nil && seconds > 0 {
			e.RetryAfterMS = seconds * 1000
		}
	case status >= 500:
		e.Retryable = true
	case status >= 200 && status <= 299:
		e.Code = sdk.CodeRejected
	}

	return e
}
