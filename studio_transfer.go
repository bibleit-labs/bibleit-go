package bibleit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// StudioTransferClient calls the workspace-bound MCP bridge on the Bibleit
// website. It does not expose these protocol routes through the REST client.
type StudioTransferClient struct {
	token string
	http  *http.Client
}

// NewStudioTransferClient uses the existing delegated token without renewing it.
func NewStudioTransferClient(token string, transports ...*http.Client) (*StudioTransferClient, error) {
	if !strings.HasPrefix(token, "oa_") || len(token) <= 3 {
		return nil, errors.New("Studio transfer requires a delegated access token")
	}
	c, err := NewClient(token, transports...)
	if err != nil {
		return nil, err
	}
	return &StudioTransferClient{token: c.token, http: c.http}, nil
}

// StudioWriteIntent identifies a signed draft intent in its consented workspace.
type StudioWriteIntent struct {
	OrganizationID string `json:"organization_id"`
	RequestID      string `json:"request_id"`
}

// StudioTransfer identifies the buffer reserved under the original OAuth grant.
type StudioTransfer struct {
	StudioWriteIntent
	TransferID string `json:"transfer_id"`
}

type StudioTransferOffset struct {
	NextOffset    int `json:"next_offset"`
	ReceivedBytes int `json:"received_bytes"`
}

type StudioTransferProgress struct {
	StudioTransferOffset
	TransferID   string `json:"transfer_id"`
	PayloadBytes int    `json:"payload_bytes"`
	ChunkBytes   int    `json:"chunk_bytes"`
	Conflict     bool   `json:"conflict"`
}

type StudioTransferReceipt struct {
	ResultState string `json:"result_state"`
	Applied     bool   `json:"applied"`
	Terminal    bool   `json:"terminal"`
	Replayed    bool   `json:"replayed"`
	ID          string `json:"id,omitempty"`
	Revision    int    `json:"revision,omitempty"`
}

type studioTransferChunk struct {
	StudioTransfer
	Offset int    `json:"offset"`
	Data   []byte `json:"data_base64"`
}

type studioTransferAbort struct {
	Aborted bool `json:"aborted"`
}

var studioID = regexp.MustCompile("^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")
var studioTicket = regexp.MustCompile("^[a-zA-Z0-9_-]{1,768}$")
var errTransferInput = errors.New("invalid Studio transfer arguments")
var errTransferResponse = errors.New("invalid Studio transfer response")

// ErrStudioCommitUnknown means the caller should reconcile the original intent
// before replay. Preparing a replacement intent can create a second draft.
var ErrStudioCommitUnknown = errors.New("Studio commit outcome unknown")

func (i StudioWriteIntent) valid() bool {
	return studioID.MatchString(i.OrganizationID) && studioTicket.MatchString(i.RequestID)
}
func (t StudioTransfer) valid() bool {
	return t.StudioWriteIntent.valid() && studioID.MatchString(t.TransferID)
}

func (c *StudioTransferClient) BeginStudioTransfer(ctx context.Context, i StudioWriteIntent) (StudioTransferProgress, error) {
	if !i.valid() {
		return StudioTransferProgress{}, errTransferInput
	}
	return c.transferProgress(ctx, "begin_setup_transfer", i, "", 1024, 1024)
}

func (c *StudioTransferClient) InspectStudioTransfer(ctx context.Context, t StudioTransfer) (StudioTransferProgress, error) {
	if !t.valid() {
		return StudioTransferProgress{}, errTransferInput
	}
	return c.transferProgress(ctx, "inspect_setup_transfer", t, t.TransferID, 1024, 1024)
}

func (c *StudioTransferClient) transferProgress(ctx context.Context, op string, in any, id string, maxPayload, maxChunk int) (StudioTransferProgress, error) {
	var p StudioTransferProgress
	err := c.transferCall(ctx, op, in, &p, "next_offset", "received_bytes", "transfer_id", "payload_bytes", "chunk_bytes", "conflict")
	if err != nil {
		return StudioTransferProgress{}, err
	}
	if !studioID.MatchString(p.TransferID) || (id != "" && id != p.TransferID) || p.PayloadBytes < 2 || p.PayloadBytes > maxPayload || p.ChunkBytes < 1 || p.ChunkBytes > maxChunk || p.NextOffset < 0 || p.NextOffset != p.ReceivedBytes || p.NextOffset > p.PayloadBytes {
		return StudioTransferProgress{}, errTransferResponse
	}
	return p, nil
}

// AppendStudioTransfer sends exactly one chunk. Offset is measured in bytes.
func (c *StudioTransferClient) AppendStudioTransfer(ctx context.Context, t StudioTransfer, offset int, data []byte) (StudioTransferOffset, error) {
	return c.appendStudioChunk(ctx, "append_setup_transfer", t, offset, data, 1024, 1024)
}

func (c *StudioTransferClient) appendStudioChunk(ctx context.Context, op string, t StudioTransfer, offset int, data []byte, maxPayload, maxChunk int) (StudioTransferOffset, error) {
	var out StudioTransferOffset
	if !t.valid() || offset < 0 || offset >= maxPayload || len(data) == 0 || len(data) > maxChunk || len(data) > maxPayload-offset {
		return out, errTransferInput
	}
	err := c.transferCall(ctx, op, studioTransferChunk{t, offset, data}, &out, "next_offset", "received_bytes")
	if err != nil {
		return StudioTransferOffset{}, err
	}
	if out.NextOffset != offset+len(data) || out.ReceivedBytes != out.NextOffset {
		return StudioTransferOffset{}, errTransferResponse
	}
	return out, nil
}

// CommitStudioTransfer submits one commit attempt. Replay requires the same transfer.
func (c *StudioTransferClient) CommitStudioTransfer(ctx context.Context, t StudioTransfer) (StudioTransferReceipt, error) {
	var r StudioTransferReceipt
	if !t.valid() {
		return r, errTransferInput
	}
	return c.commitStudio(ctx, "commit_setup_transfer", t)
}

func (c *StudioTransferClient) commitStudio(ctx context.Context, op string, input any) (StudioTransferReceipt, error) {
	var r StudioTransferReceipt
	err := c.transferCall(ctx, op, input, &r, "result_state", "terminal", "applied", "replayed")
	if err != nil {
		return StudioTransferReceipt{}, err
	}
	valid := r.Terminal && ((r.ResultState == "applied" && r.Applied && studioID.MatchString(r.ID) && ((op == "commit_setup_transfer" || op == "commit_setup_duplicate") && r.Revision == 1 || (op == "commit_default_scene" || op == "commit_setup_save_transfer") && r.Revision >= 2 && int64(r.Revision) < 1<<53)) ||
		(!r.Applied && r.ID == "" && r.Revision == 0 && (r.ResultState == "rejected" || (r.Replayed && r.ResultState == "rejected_receipt_expired"))) ||
		(r.ResultState == "applied_receipt_expired" && r.Replayed && r.Applied && r.ID == "" && r.Revision == 0))
	if !valid {
		return StudioTransferReceipt{}, errors.Join(ErrStudioCommitUnknown, errTransferResponse)
	}
	return r, nil
}

func (c *StudioTransferClient) AbortStudioTransfer(ctx context.Context, t StudioTransfer) error {
	return c.abortStudioTransfer(ctx, "abort_setup_transfer", t)
}

func (c *StudioTransferClient) abortStudioTransfer(ctx context.Context, op string, t StudioTransfer) error {
	if !t.valid() {
		return errTransferInput
	}
	var out studioTransferAbort
	if err := c.transferCall(ctx, op, t, &out, "aborted"); err != nil {
		return err
	}
	if !out.Aborted {
		return errTransferResponse
	}
	return nil
}

func (c *StudioTransferClient) transferCall(ctx context.Context, op string, input, out any, required ...string) error {
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ServerEndpoint+"/oauth/mcp/broadcast/"+op, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	uncertain := func(err error) error {
		if op == "commit_publisher_stop" || op == "commit_setup_transfer" || op == "commit_setup_duplicate" || op == "commit_default_scene" || op == "commit_setup_save_transfer" || op == "commit_setup_delete" || strings.HasPrefix(op, "commit_event_") {
			return errors.Join(ErrStudioCommitUnknown, err)
		}
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return uncertain(err)
	}
	defer res.Body.Close()
	limit := 8192
	if op == "get_setup_scenes" {
		// JSON escaping can expand each of the 32 bounded scene names.
		limit = 64 << 10
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(limit+1)))
	if err != nil {
		return uncertain(err)
	}
	if res.StatusCode != http.StatusOK {
		e := &OAuthProtocolError{Status: res.StatusCode, Header: res.Header.Clone()}
		var msg struct {
			Code string `json:"error"`
		}
		if json.Unmarshal(body, &msg) == nil && studioErrorCodes[msg.Code] {
			e.Code = msg.Code
		}
		if res.StatusCode >= 500 {
			return uncertain(e)
		}
		return e
	}
	var fields map[string]json.RawMessage
	if len(body) > limit || json.Unmarshal(body, &fields) != nil {
		return uncertain(errTransferResponse)
	}
	for _, k := range required {
		v := fields[k]
		if len(v) == 0 || string(v) == "null" {
			return uncertain(errTransferResponse)
		}
	}
	if err = json.Unmarshal(body, out); err != nil {
		return uncertain(errTransferResponse)
	}
	return nil
}

var studioErrorCodes = map[string]bool{"invalid_request": true, "invalid_token": true, "insufficient_scope": true, "access_denied": true, "not_found": true, "rate_limited": true, "temporarily_unavailable": true, "request_mismatch": true, "unknown_after_recovery": true, "invalid_offset": true, "incomplete_upload": true, "chunk_conflict": true, "request_expired": true, "outcome_unknown": true, "event_conflict": true, "stale_revision": true}

type StudioPreparedIntent struct {
	RequestID string `json:"request_id"`
	InputHash string `json:"input_hash"`
	ExpiresAt int64  `json:"expires_at"`
}

type StudioWriteStatus struct {
	ResultState string `json:"result_state"`
	Applied     bool   `json:"applied"`
	Terminal    bool   `json:"terminal"`
}

type studioPrepareInput struct {
	OrganizationID string `json:"organization_id"`
	PayloadBytes   int    `json:"payload_bytes"`
	PayloadSHA256  string `json:"payload_sha256"`
}

// PrepareStudioTransfer signs the length and digest of the supplied draft bytes.
// The returned InputHash identifies the intent and is distinct from the payload digest.
func (c *StudioTransferClient) PrepareStudioTransfer(ctx context.Context, org string, payload []byte) (StudioPreparedIntent, error) {
	var p StudioPreparedIntent
	if !studioID.MatchString(org) || len(payload) < 2 || len(payload) > 1024 {
		return p, errTransferInput
	}
	digest := sha256.Sum256(payload)
	err := c.transferCall(ctx, "prepare_setup_write", studioPrepareInput{org, len(payload), hex.EncodeToString(digest[:])}, &p, "request_id", "input_hash", "expires_at")
	if err != nil {
		return StudioPreparedIntent{}, err
	}
	if _, err := hex.DecodeString(p.InputHash); err != nil || len(p.InputHash) != 64 || strings.ToLower(p.InputHash) != p.InputHash || p.ExpiresAt <= 0 || !studioTicket.MatchString(p.RequestID) {
		return StudioPreparedIntent{}, errTransferResponse
	}
	return p, nil
}

func (c *StudioTransferClient) StudioTransferStatus(ctx context.Context, i StudioWriteIntent) (StudioWriteStatus, error) {
	return c.studioStatus(ctx, "get_setup_write_status", i)
}

func (c *StudioTransferClient) studioStatus(ctx context.Context, op string, i StudioWriteIntent) (StudioWriteStatus, error) {
	var s StudioWriteStatus
	if !i.valid() {
		return s, errTransferInput
	}
	if err := c.transferCall(ctx, op, i, &s, "result_state", "applied", "terminal"); err != nil {
		return StudioWriteStatus{}, err
	}
	successState := "applied"
	if op == "get_setup_delete_status" {
		successState = "deleted"
	}
	switch s.ResultState {
	case "not_seen":
		if !s.Applied && !s.Terminal {
			return s, nil
		}
	case successState, "applied_receipt_expired":
		if s.Applied && s.Terminal {
			return s, nil
		}
	case "request_expired", "rejected", "rejected_receipt_expired":
		if !s.Applied && s.Terminal {
			return s, nil
		}
	}
	return StudioWriteStatus{}, errTransferResponse
}
