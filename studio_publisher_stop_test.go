package bibleit

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPublisherStop(t *testing.T) {
	target := StudioPublisherTarget{"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", 3}
	ref := StudioPublisherStopRef{target, "00000000-0000-4000-8000-000000000003"}
	approval := StudioPublisherStopApproval{ref, true}
	receipt := StudioPublisherStopReceipt{ref, "stopping", 4, true}
	calls := 0
	var first string
	c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		var expected any = approval
		var out any = receipt
		route := "commit_publisher_stop"
		code := 200
		switch calls {
		case 1:
			route = "prepare_publisher_stop"
			expected = target
			out = StudioPublisherStopProposal{ref, 2000000000}
		case 2:
			first = string(raw)
		case 3:
			route = "get_publisher_stop_status"
			expected = ref
		case 4:
			if string(raw) != first {
				t.Fatal("changed replay")
			}
		case 5:
			bad := receipt
			bad.PublisherID = ref.OrganizationID
			out = bad
		case 6:
			code = 412
			out = map[string]string{"error": "stale_revision"}
		case 7:
			bad := receipt
			bad.Revision++
			out = bad
		default:
			t.Fatal("unexpected retry")
		}
		wire, _ := json.Marshal(expected)
		if r.URL.Path != "/oauth/mcp/broadcast/"+route || string(raw) != string(wire) || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer oa_fixture" {
			t.Fatal("unexpected request")
		}
		if calls == 2 {
			return nil, io.ErrUnexpectedEOF
		}
		data, _ := json.Marshal(out)
		return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err = c.CommitStudioPublisherStop(ctx, StudioPublisherStopApproval{ref, false}); !errors.Is(err, errTransferInput) || calls != 0 {
		t.Fatal("missing approval accepted")
	}
	if _, err = c.PrepareStudioPublisherStop(ctx, StudioPublisherTarget{}); !errors.Is(err, errTransferInput) || calls != 0 {
		t.Fatal("invalid target accepted")
	}
	p, err := c.PrepareStudioPublisherStop(ctx, target)
	if err != nil || p.StudioPublisherStopRef != ref {
		t.Fatal(err)
	}
	if _, err = c.CommitStudioPublisherStop(ctx, approval); !errors.Is(err, ErrStudioCommitUnknown) || calls != 2 {
		t.Fatal(err)
	}
	if got, err := c.StudioPublisherStopStatus(ctx, ref); err != nil || got != receipt {
		t.Fatal(err)
	}
	if got, err := c.CommitStudioPublisherStop(ctx, approval); err != nil || got != receipt {
		t.Fatal(err)
	}
	if _, err = c.CommitStudioPublisherStop(ctx, approval); !errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal("accepted wrong publisher")
	}
	var protocol *OAuthProtocolError
	if _, err = c.CommitStudioPublisherStop(ctx, approval); !errors.As(err, &protocol) || protocol.Code != "stale_revision" || errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal(err)
	}
	if _, err = c.CommitStudioPublisherStop(ctx, approval); !errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal("accepted wrong revision")
	}
}
