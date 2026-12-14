package bibleit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStudioEventLifecycle(t *testing.T) {
	testEventFlow(t, "create", BroadcastEventInput{Title: "Fixture", Description: "Private", Privacy: "private", ScheduledStart: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}, (*StudioTransferClient).PrepareStudioEventCreate, (*StudioTransferClient).CommitStudioEventCreate, (*StudioTransferClient).StudioEventCreateStatus)
	testEventFlow(t, "attach", "provider_id", (*StudioTransferClient).PrepareStudioEventAttach, (*StudioTransferClient).CommitStudioEventAttach, (*StudioTransferClient).StudioEventAttachStatus)
}

func testEventFlow[T BroadcastEventInput | string](t *testing.T, kind string, payload T,
	prepare func(*StudioTransferClient, context.Context, string, T) (StudioEventProposal[T], error),
	commit func(*StudioTransferClient, context.Context, StudioEventApproval[T]) (BroadcastOperation, error),
	status func(*StudioTransferClient, context.Context, StudioEventRef) (BroadcastOperation, error)) {
	t.Helper()
	const org = "00000000-0000-4000-8000-000000000001"
	const op = "00000000-0000-4000-8000-000000000002"
	const event = "00000000-0000-4000-8000-000000000003"
	ref := StudioEventRef{StudioWriteIntent{org, "signed_request"}, op}
	approval := StudioEventApproval[T]{ref, "channel", payload, false}
	reply := BroadcastOperation{ID: op, EventID: event, Kind: kind, Phase: "broadcast", State: "uncertain"}
	routes := []string{"prepare_event_" + kind, "commit_event_" + kind, "get_event_" + kind + "_status", "commit_event_" + kind, "commit_event_" + kind, "get_event_" + kind + "_status"}
	n := 0
	var first string
	c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if n >= len(routes) || r.Method != "POST" || r.URL.String() != ServerEndpoint+"/oauth/mcp/broadcast/"+routes[n] || r.Header.Get("Authorization") != "Bearer oa_fixture" {
			t.Fatal("unexpected call", n)
		}
		n++
		b, _ := io.ReadAll(r.Body)
		var expected, body any
		expected = approval
		body = reply
		switch n {
		case 1:
			expected = eventPreparation[T]{org, payload}
			body = StudioEventProposal[T]{ref, kind, "channel", payload, 2000000000}
		case 2:
			first = string(b)
		case 3, 6:
			expected = ref.StudioWriteIntent
		case 4:
			if string(b) != first {
				t.Fatal("changed replay")
			}
		case 5:
			reply.ID = event
			body = reply
		}
		want, _ := json.Marshal(expected)
		if string(want) != string(b) {
			t.Fatalf("incorrect %s body at %d", kind, n)
		}
		if n == 2 {
			return nil, io.ErrUnexpectedEOF
		}
		encoded, _ := json.Marshal(body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(encoded)))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	p, err := prepare(c, ctx, org, payload)
	if err != nil || p.StudioEventRef != ref {
		t.Fatal("prepare", err)
	}
	if _, err = commit(c, ctx, approval); !errors.Is(err, errTransferInput) || n != 1 {
		t.Fatal("unapproved commit")
	}
	approval.Approved = true
	if _, err = commit(c, ctx, approval); !errors.Is(err, ErrStudioCommitUnknown) || n != 2 {
		t.Fatal("lost response", err)
	}
	if v, err := status(c, ctx, ref); err != nil || v != reply {
		t.Fatal("status", err)
	}
	if v, err := commit(c, ctx, approval); err != nil || v != reply {
		t.Fatal("replay", err)
	}
	if _, err = commit(c, ctx, approval); !errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal("accepted mismatched commit")
	}
	if _, err = status(c, ctx, ref); !errors.Is(err, errTransferResponse) {
		t.Fatal("accepted mismatched status")
	}
}

func TestEventProposalRejectsChangedTarget(t *testing.T) {
	const org = "00000000-0000-4000-8000-000000000001"
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"organization_id":"` + org + `","channel_id":"channel","kind":"attach","payload":"other","operation_id":"00000000-0000-4000-8000-000000000002","request_id":"signed_request","expires_at":2000000000}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	client, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: transport})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.PrepareStudioEventAttach(t.Context(), org, "original"); !errors.Is(err, errTransferResponse) {
		t.Fatal("accepted changed attachment")
	}
	if _, err := client.PrepareStudioEventAttach(t.Context(), org, "https://example.test/"); !errors.Is(err, errTransferInput) {
		t.Fatal("accepted URL")
	}
}
