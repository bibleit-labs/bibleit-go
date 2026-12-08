package bibleit

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestStudioDefaultSceneLostReply(t *testing.T) {
	const org = "00000000-0000-4000-8000-000000000001"
	const setup = "00000000-0000-4000-8000-000000000002"
	paths := []string{"prepare_default_scene", "commit_default_scene", "get_default_scene_status", "commit_default_scene"}
	args := []map[string]any{{"organization_id": org, "setup_id": setup, "expected_revision": float64(4), "scene_id": "intro"}, {"organization_id": org, "request_id": "ticket", "scene_id": "intro"}, {"organization_id": org, "request_id": "ticket"}, {"organization_id": org, "request_id": "ticket", "scene_id": "intro"}}
	replies := []string{`{"request_id":"ticket","expires_at":100}`, "", `{"result_state":"applied","applied":true,"terminal":true}`, `{"id":"` + setup + `","revision":5,"result_state":"applied","applied":true,"terminal":true,"replayed":true}`}
	n := 0
	c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if n >= len(paths) || r.Method != "POST" || r.URL.String() != ServerEndpoint+"/oauth/mcp/broadcast/"+paths[n] || r.Header.Get("Authorization") != "Bearer oa_fixture" {
			t.Fatal("unexpected SDK request")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || !reflect.DeepEqual(body, args[n]) {
			t.Fatal("edit arguments changed")
		}
		reply := replies[n]
		n++
		if reply == "" {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	edit := StudioDefaultSceneEdit{org, setup, 4, "intro"}
	for _, invalid := range []StudioDefaultSceneEdit{{org, setup, 0, "intro"}, {org, setup, 1 << 53, "intro"}, {org, setup, 4, "a/b"}} {
		if _, err := c.PrepareStudioDefaultScene(t.Context(), invalid); err == nil {
			t.Fatal("invalid edit accepted")
		}
	}
	p, err := c.PrepareStudioDefaultScene(t.Context(), edit)
	if err != nil {
		t.Fatal(err)
	}
	i := StudioWriteIntent{org, p.RequestID}
	if _, err = c.CommitStudioDefaultScene(t.Context(), i, "intro"); !errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal("missing uncertainty")
	}
	s, err := c.StudioDefaultSceneStatus(t.Context(), i)
	if err != nil || !s.Applied {
		t.Fatal("status mismatch", err)
	}
	receipt, err := c.CommitStudioDefaultScene(t.Context(), i, "intro")
	if err != nil || !receipt.Replayed || receipt.ID != setup || receipt.Revision != 5 || n != 4 {
		t.Fatal("invalid replay", err)
	}
}
