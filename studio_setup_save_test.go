package bibleit

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestStudioSetupSaveUploadAndUncertainCommit(t *testing.T) {
	const org = "00000000-0000-4000-8000-000000000001"
	const setup = "00000000-0000-4000-8000-000000000002"
	const buffer = "00000000-0000-4000-8000-000000000003"
	document := bytes.Repeat([]byte("abcd"), 769)
	digest := sha256.Sum256(document)
	intent := StudioWriteIntent{org, "ticket"}
	transfer := StudioTransfer{intent, buffer}
	base := map[string]any{"organization_id": org, "request_id": "ticket"}
	ref := map[string]any{"organization_id": org, "request_id": "ticket", "transfer_id": buffer}
	progress := `{"transfer_id":"` + buffer + `","payload_bytes":3076,"chunk_bytes":3072,"conflict":false,"next_offset":0,"received_bytes":0}`
	steps := []struct {
		path  string
		args  map[string]any
		reply string
	}{
		{"prepare_setup_save", map[string]any{"organization_id": org, "setup_id": setup, "expected_revision": float64(4), "payload_bytes": float64(len(document)), "payload_sha256": hex.EncodeToString(digest[:])}, `{"request_id":"ticket","expires_at":100}`},
		{"begin_setup_save_transfer", base, progress}, {"inspect_setup_save_transfer", ref, progress},
		{"append_setup_save_transfer", map[string]any{"organization_id": org, "request_id": "ticket", "transfer_id": buffer, "offset": float64(0), "data_base64": base64.StdEncoding.EncodeToString(document[:3072])}, `{"next_offset":3072,"received_bytes":3072}`},
		{"append_setup_save_transfer", map[string]any{"organization_id": org, "request_id": "ticket", "transfer_id": buffer, "offset": float64(3072), "data_base64": base64.StdEncoding.EncodeToString(document[3072:])}, `{"next_offset":3076,"received_bytes":3076}`},
		{"commit_setup_save_transfer", ref, ""}, {"get_setup_save_status", base, `{"result_state":"applied","applied":true,"terminal":true}`},
		{"commit_setup_save_transfer", ref, `{"id":"` + setup + `","revision":5,"result_state":"applied","applied":true,"terminal":true,"replayed":true}`},
		{"abort_setup_save_transfer", ref, `{"aborted":true}`},
	}
	index := 0
	c, err := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if index >= len(steps) {
			t.Fatal("unexpected extra request")
		}
		step := steps[index]
		index++
		var args map[string]any
		if r.Method != "POST" || r.URL.String() != ServerEndpoint+"/oauth/mcp/broadcast/"+step.path || r.Header.Get("Authorization") != "Bearer oa_fixture" || json.NewDecoder(r.Body).Decode(&args) != nil || !reflect.DeepEqual(step.args, args) {
			t.Fatalf("incorrect %s request", step.path)
		}
		if step.reply == "" {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(step.reply))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err = c.AppendStudioSetupSave(ctx, transfer, 0, document); err == nil {
		t.Fatal("accepted oversized chunk")
	}
	if _, err = c.PrepareStudioSetupSave(ctx, org, setup, 0, document); err == nil {
		t.Fatal("accepted invalid revision")
	}
	p, err := c.PrepareStudioSetupSave(ctx, org, setup, 4, document)
	if err != nil || p.RequestID != intent.RequestID {
		t.Fatal(p, err)
	}
	if _, err = c.BeginStudioSetupSave(ctx, intent); err != nil {
		t.Fatal(err)
	}
	if _, err = c.InspectStudioSetupSave(ctx, transfer); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(document); i += 3072 {
		if _, err = c.AppendStudioSetupSave(ctx, transfer, i, document[i:min(len(document), i+3072)]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = c.CommitStudioSetupSave(ctx, transfer); !errors.Is(err, ErrStudioCommitUnknown) {
		t.Fatal(err)
	}
	s, err := c.StudioSetupSaveStatus(ctx, intent)
	if err != nil || !s.Applied {
		t.Fatal(s, err)
	}
	receipt, err := c.CommitStudioSetupSave(ctx, transfer)
	if err != nil || !receipt.Replayed || receipt.Revision != 5 || receipt.ID != setup {
		t.Fatal(receipt, err)
	}
	if err = c.AbortStudioSetupSave(ctx, transfer); err != nil || index != len(steps) {
		t.Fatal(index, err)
	}
}
