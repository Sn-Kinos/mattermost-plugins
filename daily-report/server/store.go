package main

import (
	"encoding/json"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

type kvAPI interface {
	KVGet(key string) ([]byte, *model.AppError)
	KVSet(key string, value []byte) *model.AppError
	KVList(page, perPage int) ([]string, *model.AppError)
}

// Keys are "<date>/<user id>/<kind>", so a day's reports sort together.
func reportKey(date, userID string, k kind) string {
	return date + "/" + userID + "/" + string(k)
}

func splitKey(key string) (date, userID string, k kind, ok bool) {
	parts := strings.Split(key, "/")
	if len(parts) != 3 {
		return "", "", "", false
	}
	return parts[0], parts[1], kind(parts[2]), true
}

func load[T any](kv kvAPI, key string) (*T, error) {
	data, appErr := kv.KVGet(key)
	if appErr != nil {
		return nil, appErr
	}
	if data == nil {
		return nil, nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func save(kv kvAPI, key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if appErr := kv.KVSet(key, data); appErr != nil {
		return appErr
	}
	return nil
}

func allKeys(kv kvAPI) ([]string, error) {
	const perPage = 1000
	var keys []string
	for page := 0; ; page++ {
		batch, appErr := kv.KVList(page, perPage)
		if appErr != nil {
			return nil, appErr
		}
		keys = append(keys, batch...)
		if len(batch) < perPage {
			return keys, nil
		}
	}
}
