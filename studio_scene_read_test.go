package bibleit

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStudioSceneInspection(t *testing.T) {
	const org = "00000000-0000-4000-8000-000000000001"
	const setup = "00000000-0000-4000-8000-000000000002"
	rows := make([]StudioScene, 32)
	for i := range rows {
		rows[i] = StudioScene{fmt.Sprintf("scene-%d", i), strings.Repeat("<", 160), i != 0}
	}
	v := StudioSetupScenes{setup, org, 3, "scene-1", rows}
	full, _ := json.Marshal(v)
	if len(full) <= 8192 {
		t.Fatal("fixture must exercise the larger read bound")
	}
	small := `{"id":"` + setup + `","organization_id":"` + org + `","revision":2,"default_scene_id":"x","scenes":[{"id":"x","enabled":false,"name":"X"}]}`
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"maximum", string(full), true}, {"disabled", small, true}, {"wrong workspace", strings.Replace(small, org, setup, 1), false}, {"wrong setup", strings.Replace(small, setup, org, 1), false}, {"missing state", strings.Replace(small, `"enabled":false,`, "", 1), false}, {"unknown nested field", strings.Replace(small, `"enabled"`, `"sources":[],"enabled"`, 1), false}, {"unknown default", strings.Replace(small, `"default_scene_id":"x"`, `"default_scene_id":"missing"`, 1), false}, {"duplicate scene", strings.Replace(small, `"scenes":[`, `"scenes":[{"id":"x","enabled":true,"name":"Other"},`, 1), false}, {"too large", small + strings.Repeat(" ", 65536), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, e := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var args map[string]string
				if r.Method != "POST" || r.URL.Path != "/oauth/mcp/broadcast/get_setup_scenes" || r.Header.Get("Authorization") != "Bearer oa_fixture" || json.NewDecoder(r.Body).Decode(&args) != nil || len(args) != 2 || args["organization_id"] != org || args["setup_id"] != setup {
					t.Fatal("wrong request")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})})
			if e != nil {
				t.Fatal(e)
			}
			out, e := c.GetStudioSetupScenes(t.Context(), org, setup)
			if (e == nil) != tc.valid {
				t.Fatalf("unexpected result %v", e)
			}
			if tc.valid && (out.Scenes[0].Enabled || out.ID != setup || out.Scenes[0].ID != "x" && out.Scenes[0].ID != "scene-0") {
				t.Fatal("scene projection changed")
			}
		})
	}
}
