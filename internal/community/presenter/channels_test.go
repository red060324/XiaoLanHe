package presenter

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPostChannels(t *testing.T) {
	for _, tt := range []struct {
		body    string
		valid   bool
		id      int64
		missing bool
	}{
		{`{}`, true, 0, true}, {`{"gameId":"7"}`, true, 7, true}, {`{"channelKeys":[]}`, true, 0, false},
		{`{"channelKeys":["official:2","game:7"]}`, true, 7, false},
		{`{"channelKeys":["game:7","game:7"]}`, false, 0, false},
		{`{"channelKeys":["game:1","game:2","game:3"]}`, false, 0, false},
		{`{"channelKeys":["game:0"]}`, false, 0, false}, {`{"channelKeys":["game:07"]}`, false, 0, false},
		{`{"channelKeys":["other:1"]}`, false, 0, false},
		{`{"channelKeys":["game:7"],"gameId":"6"}`, false, 0, false},
	} {
		var r PostRequest
		if err := json.Unmarshal([]byte(tt.body), &r); err != nil {
			t.Fatal(err)
		}
		r.Title = "test"
		r.Content = "test #test"
		r.Topics = []string{"＃排位#", "排位", "Test", "test"}
		d, e := r.Draft()
		if e == nil {
			d, e = d.Normalize()
		}
		if (e == nil) != tt.valid {
			t.Errorf("%s %v", tt.body, e)
			continue
		}
		if tt.valid && (d.GameID != tt.id || (d.ChannelKeys == nil) != tt.missing || d.Content != r.Content || !reflect.DeepEqual(d.Topics, []string{"排位", "Test"})) {
			t.Errorf("%s %+v", tt.body, d)
		}
	}
	for _, topics := range [][]string{{strings.Repeat("字", 25)}, {"a", "b", "c", "d", "e", "f"}, {"###"}, {"a\u007fb"}} {
		d, _ := (PostRequest{Title: "t", Content: "c", Topics: topics}).Draft()
		if _, e := d.Normalize(); e == nil {
			t.Errorf("accepted %v", topics)
		}
	}
}

func TestTopicBoundariesAndPlainText(t *testing.T) {
	for _, names := range [][]string{nil, {"一", "二", "三", "四", strings.Repeat("界", 24)}} {
		d, err := (PostRequest{Title: "标题", Content: "test #test", Topics: names}).Draft()
		if err != nil {
			t.Fatal(err)
		}
		d, err = d.Normalize()
		if err != nil || len(d.Topics) != len(names) || d.Content != "test #test" {
			t.Fatalf("%+v %v", d, err)
		}
	}
}
