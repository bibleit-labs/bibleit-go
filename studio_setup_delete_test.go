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

const deleteOrg = "00000000-0000-4000-8000-000000000001"
const deleteID = "00000000-0000-4000-8000-000000000002"

func TestStudioSetupDeleteLostReply(t *testing.T) {
	target := StudioSetupDelete{OrganizationID: deleteOrg, SetupID: deleteID, ExpectedRevision: 4}
	intent := StudioWriteIntent{OrganizationID: deleteOrg, RequestID: "original"}
	prepare := map[string]any{"organization_id": deleteOrg, "setup_id": deleteID, "expected_revision": float64(4)}
	commit := map[string]any{"organization_id": deleteOrg, "setup_id": deleteID, "expected_revision": float64(4), "request_id": "original"}
	steps := []struct {
		route    string
		body     map[string]any
		response string
	}{
		{"prepare_setup_delete", prepare, `{"request_id":"original","expires_at":100}`},
		{"commit_setup_delete", commit, ""},
		{"get_setup_delete_status", map[string]any{"organization_id": deleteOrg, "request_id": "original"}, `{"result_state":"deleted","applied":true,"terminal":true}`},
		{"commit_setup_delete", commit, `{"id":"` + deleteID + `","deleted_revision":4,"result_state":"deleted","applied":true,"terminal":true,"replayed":true}`},
	}
	c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if len(steps) == 0 {
			t.Fatal("unexpected extra request")
		}
		step := steps[0]
		steps = steps[1:]
		if r.Method != http.MethodPost || r.URL.String() != ServerEndpoint+"/oauth/mcp/broadcast/"+step.route || r.Header.Get("Authorization") != "Bearer oa_fixture" {
			t.Fatalf("unexpected request to %s", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !reflect.DeepEqual(body, step.body) {
			t.Fatalf("incorrect body for %s", step.route)
		}
		if step.response == "" {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(step.response))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []StudioSetupDelete{{"", deleteID, 4}, {deleteOrg, "bad", 4}, {deleteOrg, deleteID, 0}, {deleteOrg, deleteID, (1 << 53) - 1}} {
		if _, err := c.PrepareStudioSetupDelete(t.Context(), invalid); !errors.Is(err, errTransferInput) {
			t.Fatal("invalid prepare", err)
		}
		if _, err := c.CommitStudioSetupDelete(t.Context(), invalid, intent.RequestID); !errors.Is(err, errTransferInput) {
			t.Fatal("invalid commit", err)
		}
	}
	if _, err := c.CommitStudioSetupDelete(t.Context(), target, ""); !errors.Is(err, errTransferInput) {
		t.Fatal("invalid intent", err)
	}
	prepared, err := c.PrepareStudioSetupDelete(t.Context(), target)
	if err != nil || prepared.RequestID != intent.RequestID {
		t.Fatal("prepare", err)
	}
	if _, err := c.CommitStudioSetupDelete(t.Context(), target, prepared.RequestID); !errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal("expected uncertain outcome", err)
	}
	status, err := c.StudioSetupDeleteStatus(t.Context(), intent)
	if err != nil || !status.Applied || status.ResultState != "deleted" {
		t.Fatal("status", err)
	}
	r, err := c.CommitStudioSetupDelete(t.Context(), target, prepared.RequestID)
	if err != nil || !r.Replayed || r.ID != deleteID || r.DeletedRevision != 4 || len(steps) != 0 {
		t.Fatal("replay", err)
	}
}

func TestStudioSetupDeleteReceiptValidation(t *testing.T) {
	target := StudioSetupDelete{deleteOrg, deleteID, 4}
	for _, tc := range []struct {
		name, reply string
		valid       bool
	}{
		{"deleted", `{"id":"` + deleteID + `","deleted_revision":4,"result_state":"deleted","applied":true,"terminal":true,"replayed":false}`, true},
		{"wrong target", `{"id":"` + deleteOrg + `","deleted_revision":4,"result_state":"deleted","applied":true,"terminal":true,"replayed":false}`, false},
		{"wrong revision", `{"id":"` + deleteID + `","deleted_revision":3,"result_state":"deleted","applied":true,"terminal":true,"replayed":false}`, false},
		{"rejected", `{"result_state":"rejected","applied":false,"terminal":true,"replayed":false}`, true},
		{"compacted", `{"result_state":"applied_receipt_expired","applied":true,"terminal":true,"replayed":true}`, true},
		{"inconsistent", `{"result_state":"applied_receipt_expired","applied":true,"terminal":true,"replayed":false}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.reply))}, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.CommitStudioSetupDelete(t.Context(), target, "original")
			if (tc.valid && err != nil) || (!tc.valid && !errors.Is(err, ErrStudioCommitUnknown)) {
				t.Fatal("unexpected outcome", err)
			}
		})
	}
}
