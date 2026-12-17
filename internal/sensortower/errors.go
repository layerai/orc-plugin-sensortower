package sensortower

import (
	"encoding/json"
	"fmt"
	"strings"
)

// APIError is a response Sensor Tower answered with an error status, or with
// an error in a 200 body.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("Sensor Tower returned %d", e.Status)
	}

	return fmt.Sprintf("Sensor Tower returned %d: %s", e.Status, e.Message)
}

// CheckResponse returns an *APIError for an error status, or for a 200 body
// that holds only an error, and nil for a good response.
func CheckResponse(status int, body []byte) error {
	message := errorMessage(body)
	if status < 200 || status > 299 || message != "" {
		return &APIError{Status: status, Message: message}
	}

	return nil
}

// errorMessage reads Sensor Tower's error bodies: {"errors": [{"title"}]} or
// {"error": "..."}. A body with anything else in it is not an error.
func errorMessage(body []byte) string {
	var shape struct {
		Error  any `json:"error"`
		Errors []struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(body, &keys) != nil || json.Unmarshal(body, &shape) != nil {
		return ""
	}

	_, hasError := keys["error"]
	_, hasErrors := keys["errors"]
	if !hasError && !hasErrors {
		return ""
	}
	// Data next to an error key is a response, not an error.
	for key := range keys {
		if key != "error" && key != "errors" {
			return ""
		}
	}

	var parts []string
	if s, ok := shape.Error.(string); ok && s != "" {
		parts = append(parts, s)
	}
	for _, e := range shape.Errors {
		switch {
		case e.Title != "" && e.Detail != "":
			parts = append(parts, e.Title+": "+e.Detail)
		case e.Title != "":
			parts = append(parts, e.Title)
		case e.Detail != "":
			parts = append(parts, e.Detail)
		}
	}
	if len(parts) == 0 {
		return "an error with no message"
	}

	return strings.Join(parts, "; ")
}
