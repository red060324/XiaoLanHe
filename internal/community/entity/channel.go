package entity

import (
	"strconv"
	"strings"
)

type Channel struct {
	Key        string `json:"key"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	IconURL    string `json:"iconUrl"`
	Enabled    bool   `json:"enabled"`
	Followed   bool   `json:"followed"`
	PostCount  int64  `json:"postCount"`
	ReplyCount int64  `json:"replyCount"`
}

type Topic struct {
	Name     string `json:"name"`
	Official bool   `json:"official"`
	Count    int64  `json:"count"`
}

func ParseChannel(key string) (kind string, id int64, err error) {
	kind, raw, _ := strings.Cut(key, ":")
	id, err = strconv.ParseInt(raw, 10, 64)
	if (kind != "game" && kind != "official") || err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return "", 0, ErrInvalid
	}
	return
}
func GameKey(id int64) string { return "game:" + strconv.FormatInt(id, 10) }
func FirstGame(keys []string) (int64, error) {
	if len(keys) > 2 || len(keys) == 2 && keys[0] == keys[1] {
		return 0, ErrInvalid
	}
	var game int64
	for _, key := range keys {
		kind, id, err := ParseChannel(key)
		if err != nil {
			return 0, err
		}
		if kind == "game" && game == 0 {
			game = id
		}
	}
	return game, nil
}
