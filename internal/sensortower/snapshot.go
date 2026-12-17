package sensortower

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// listKeys are the keys Sensor Tower wraps its lists in: ad units for
// creatives, apps for advertisers and publishers, ranking for store charts,
// and data for ranked estimates.
var listKeys = []string{"ad_units", "apps", "ranking", "data", "publishers"}

// idKeys name an item, tried in order: an ad unit's id, then an app's.
var idKeys = []string{"id", "app_id", "unified_app_id", "publisher_id"}

// Snapshot turns a response into a feed snapshot. A list, at the top or in
// one of Sensor Tower's list keys, becomes a list of items, each with its
// Sensor Tower fields, a string id and its 1-based rank in the response,
// so feed.<name>#<id> selects one. Any other response is the snapshot as is.
func Snapshot(body []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()

	var data any
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("the response is not JSON: %w", err)
	}

	list, ok := findList(data)
	if !ok {
		return data, nil
	}

	items := make([]map[string]any, 0, len(list))
	seen := map[string]int{}
	for i, entry := range list {
		item, err := toItem(entry, i)
		if err != nil {
			return nil, err
		}

		id := item["id"].(string)
		if first, dup := seen[id]; dup {
			return nil, fmt.Errorf("items %d and %d share the id %s: narrow the source to one country, platform or network, so each item appears once", first+1, i+1, id)
		}
		seen[id] = i

		items = append(items, item)
	}

	return items, nil
}

func findList(data any) ([]any, bool) {
	if list, ok := data.([]any); ok {
		return list, true
	}

	obj, ok := data.(map[string]any)
	if !ok {
		return nil, false
	}

	for _, key := range listKeys {
		if list, ok := obj[key].([]any); ok {
			return list, true
		}
	}

	return nil, false
}

func toItem(entry any, i int) (map[string]any, error) {
	rank := json.Number(fmt.Sprint(i + 1))

	switch v := entry.(type) {
	case string, json.Number:
		// A chart lists app IDs alone.
		return map[string]any{"id": fmt.Sprint(v), "rank": rank}, nil

	case map[string]any:
		id, ok := itemID(v)
		if !ok {
			return nil, fmt.Errorf("item %d has none of %s to identify it", i+1, strings.Join(idKeys, ", "))
		}

		item := make(map[string]any, len(v)+2)
		for key, value := range v {
			item[key] = value
		}
		item["id"] = id
		if _, has := v["rank"]; !has {
			item["rank"] = rank
		}

		return item, nil
	}

	return nil, fmt.Errorf("item %d is %T, not an app ID or an object", i+1, entry)
}

func itemID(v map[string]any) (string, bool) {
	for _, key := range idKeys {
		switch id := v[key].(type) {
		case string:
			if id != "" {
				return id, true
			}
		case json.Number:
			return id.String(), true
		}
	}

	return "", false
}
