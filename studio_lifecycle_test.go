package bibleit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStudioEventTransitions(t *testing.T) {
	for _, tc := range []struct {
		action, kind string
		prepare      func(*StudioTransferClient, context.Context, StudioEventTarget) (StudioTransitionProposal, error)
		commit       func(*StudioTransferClient, context.Context, StudioTransitionApproval) (BroadcastOperation, error)
		status       func(*StudioTransferClient, context.Context, StudioTransitionRef) (BroadcastOperation, error)
	}{
		{"test", "testing", (*StudioTransferClient).PrepareStudioEventTest, (*StudioTransferClient).CommitStudioEventTest, (*StudioTransferClient).StudioEventTestStatus},
		{"go_live", "live", (*StudioTransferClient).PrepareStudioEventGoLive, (*StudioTransferClient).CommitStudioEventGoLive, (*StudioTransferClient).StudioEventGoLiveStatus},
		{"end", "complete", (*StudioTransferClient).PrepareStudioEventEnd, (*StudioTransferClient).CommitStudioEventEnd, (*StudioTransferClient).StudioEventEndStatus},
	} {
		t.Run(tc.action, func(t *testing.T) {
			ctx := t.Context()
			const org = "00000000-0000-4000-8000-000000000001"
			const event = "00000000-0000-4000-8000-000000000002"
			const op = "00000000-0000-4000-8000-000000000003"
			target := StudioEventTarget{org, event, 3}
			ref := StudioTransitionRef{StudioEventRef{StudioWriteIntent{org, "signed_request"}, op}, event}
			p := StudioTransitionProposal{StudioTransition{ref, tc.kind, "channel", 3}, 2000000000}
			reply := BroadcastOperation{ID: op, EventID: event, Kind: tc.kind, Phase: "transition", State: "uncertain"}
			calls := 0
			var first string
			c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				raw, _ := io.ReadAll(r.Body)
				var body any = reply
				route := "commit_event_" + tc.action
				switch calls {
				case 1, 7:
					route = "prepare_event_" + tc.action
					body = p
					if calls == 7 {
						bad := p
						bad.ExpectedRevision++
						body = bad
					}
				case 2:
					first = string(raw)
					var fields map[string]any
					if json.Unmarshal(raw, &fields) != nil || len(fields) != 8 || fields["approved"] != true || fields["kind"] != tc.kind || fields["event_id"] != event || fields["operation_id"] != op || fields["organization_id"] != org || fields["expected_revision"] != float64(3) || fields["channel_id"] != "channel" || fields["request_id"] != "signed_request" {
						t.Fatal("commit must echo the exact signed proposal without expiry")
					}
				case 3, 6:
					route = "get_event_" + tc.action + "_status"
					expected, _ := json.Marshal(ref.StudioWriteIntent)
					if string(raw) != string(expected) {
						t.Fatal("unexpected lookup fields")
					}
				case 4, 5:
					if string(raw) != first {
						t.Fatal("changed replay")
					}
				default:
					t.Fatal("unexpected retry")
				}
				if r.Method != "POST" || r.URL.Path != "/oauth/mcp/broadcast/"+route || r.Header.Get("Authorization") != "Bearer oa_fixture" {
					t.Fatal("incorrect request")
				}
				if calls == 2 {
					return nil, io.ErrUnexpectedEOF
				}
				data, _ := json.Marshal(body)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			got, err := tc.prepare(c, ctx, target)
			if err != nil || got != p {
				t.Fatal("proposal", err)
			}
			in := StudioTransitionApproval{StudioTransition: got.StudioTransition}
			if _, err = tc.commit(c, ctx, in); !errors.Is(err, errTransferInput) {
				t.Fatal("approval required")
			}
			in.Approved = true
			if _, err = tc.commit(c, ctx, in); !errors.Is(err, ErrStudioCommitUnknown) {
				t.Fatal("lost response", err)
			}
			if v, err := tc.status(c, ctx, ref); err != nil || v != reply {
				t.Fatal("status", err)
			}
			if v, err := tc.commit(c, ctx, in); err != nil || v != reply {
				t.Fatal("replay", err)
			}
			reply.EventID = op
			if _, err = tc.commit(c, ctx, in); !errors.Is(err, ErrStudioCommitUnknown) {
				t.Fatal("wrong commit target")
			}
			if _, err = tc.status(c, ctx, ref); !errors.Is(err, errTransferResponse) {
				t.Fatal("wrong status target")
			}
			if _, err = tc.prepare(c, ctx, target); !errors.Is(err, errTransferResponse) {
				t.Fatal("wrong revision")
			}
		})
	}
}
