package bibleit

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPrepareStudioSetupDownload(t *testing.T) {
	in := StudioSetupExport{"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", 3}
	prefix := ServerEndpoint + "/private/studio/setup-download/"
	for _, tc := range []struct {
		url   string
		valid bool
	}{{prefix + "a_B-c", true}, {"https://example.test/private/studio/setup-download/t", false}, {prefix + "../x", false}, {prefix + "t?next=x", false}, {prefix + "t#x", false}, {prefix + "%2f", false}, {prefix, false}, {prefix + strings.Repeat("a", 4097), false}} {
		c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var got StudioSetupExport
			if r.Method != "POST" || r.URL.Path != "/oauth/mcp/broadcast/prepare_setup_download" || r.Header.Get("Authorization") != "Bearer oa_fixture" || json.NewDecoder(r.Body).Decode(&got) != nil || got != in {
				t.Fatal("unexpected bridge request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"url":%q,"expires_at":123}`, tc.url)))}, nil
		})})
		if err != nil {
			t.Fatal(err)
		}
		out, err := c.PrepareStudioSetupDownload(t.Context(), in)
		if (err == nil) != tc.valid || tc.valid && out.URL != tc.url || !tc.valid && out.URL != "" {
			t.Fatal("unexpected download result")
		}
	}
}
