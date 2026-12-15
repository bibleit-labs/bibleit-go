package bibleit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// StudioEventRef correlates a signed request with the operation announced at preparation.
type StudioEventRef struct {
	StudioWriteIntent
	OperationID string `json:"operation_id"`
}

// StudioEventProposal describes the exact change to present for a separate approval.
// Retain RequestID privately until reconciliation is complete.
type StudioEventProposal[T BroadcastEventInput | string] struct {
	StudioEventRef
	Kind      string `json:"kind"`
	ChannelID string `json:"channel_id"`
	Payload   T      `json:"payload"`
	ExpiresAt int64  `json:"expires_at"`
}

// StudioEventApproval must repeat the proposal and carry an explicit user decision.
type StudioEventApproval[T BroadcastEventInput | string] struct {
	StudioEventRef
	ChannelID string `json:"channel_id"`
	Payload   T      `json:"payload"`
	Approved  bool   `json:"approved"`
}

var studioProviderID = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var studioOperationCode = regexp.MustCompile("^[a-z0-9_]{1,64}$")

func validEventPayload(payload any) bool {
	switch v := payload.(type) {
	case string:
		return studioProviderID.MatchString(v)
	case BroadcastEventInput:
		data, err := json.Marshal(v)
		return err == nil && len(data) <= 3072 && strings.TrimSpace(v.Title) != "" && utf8.RuneCountInString(v.Title) <= 100 &&
			!v.ScheduledStart.IsZero() && v.Privacy.Valid() && len(v.Tags) <= 250
	}
	return false
}

type eventPreparation[T any] struct {
	OrganizationID string `json:"organization_id"`
	Payload        T      `json:"payload"`
}

func prepareEvent[T BroadcastEventInput | string](ctx context.Context, c *StudioTransferClient, org, kind string, payload T) (StudioEventProposal[T], error) {
	var zero, out StudioEventProposal[T]
	if !studioID.MatchString(org) || !validEventPayload(payload) {
		return zero, errTransferInput
	}
	if err := c.transferCall(ctx, "prepare_event_"+kind, eventPreparation[T]{org, payload}, &out, "request_id", "operation_id", "organization_id", "kind", "channel_id", "payload", "expires_at"); err != nil {
		return zero, err
	}
	sent, _ := json.Marshal(payload)
	received, err := json.Marshal(out.Payload)
	if err != nil || !bytes.Equal(sent, received) || out.OrganizationID != org || out.Kind != kind || !studioTicket.MatchString(out.RequestID) || !studioID.MatchString(out.OperationID) || !studioProviderID.MatchString(out.ChannelID) || out.ExpiresAt <= 0 {
		return zero, errTransferResponse
	}
	return out, nil
}

// PrepareStudioEventCreate requests a proposal without queueing provider work.
func (c *StudioTransferClient) PrepareStudioEventCreate(ctx context.Context, org string, input BroadcastEventInput) (StudioEventProposal[BroadcastEventInput], error) {
	return prepareEvent(ctx, c, org, "create", input)
}

// PrepareStudioEventAttach proposes linking one existing YouTube broadcast.
func (c *StudioTransferClient) PrepareStudioEventAttach(ctx context.Context, org, providerID string) (StudioEventProposal[string], error) {
	return prepareEvent(ctx, c, org, "attach", providerID)
}

func (c *StudioTransferClient) eventOperation(ctx context.Context, action, kind, eventID string, ref StudioEventRef, approval any) (BroadcastOperation, error) {
	var out BroadcastOperation
	if !studioID.MatchString(ref.OrganizationID) || !studioTicket.MatchString(ref.RequestID) || !studioID.MatchString(ref.OperationID) {
		return out, errTransferInput
	}
	route, input := "get_event_"+action+"_status", any(ref.StudioWriteIntent)
	if approval != nil {
		route, input = "commit_event_"+action, approval
	}
	if err := c.transferCall(ctx, route, input, &out, "id", "event_id", "kind", "phase", "state"); err != nil {
		return BroadcastOperation{}, err
	}
	validState := false
	switch out.State {
	case "queued", "running", "uncertain", "succeeded", "failed":
		validState = true
	}
	if !validState || (eventID != "" && out.EventID != eventID) || out.Kind != kind || out.ID != ref.OperationID || !studioID.MatchString(out.EventID) || !studioOperationCode.MatchString(out.Phase) || (out.LastError != nil && *out.LastError != "" && !studioOperationCode.MatchString(*out.LastError)) {
		if approval != nil {
			return BroadcastOperation{}, errors.Join(ErrStudioCommitUnknown, errTransferResponse)
		}
		return BroadcastOperation{}, errTransferResponse
	}
	return out, nil
}

func commitEvent[T BroadcastEventInput | string](ctx context.Context, c *StudioTransferClient, kind string, in StudioEventApproval[T]) (BroadcastOperation, error) {
	if !in.Approved || !studioProviderID.MatchString(in.ChannelID) || !validEventPayload(in.Payload) {
		return BroadcastOperation{}, errTransferInput
	}
	return c.eventOperation(ctx, kind, kind, "", in.StudioEventRef, in)
}

// CommitStudioEventCreate submits once. Reconcile ErrStudioCommitUnknown before replay.
func (c *StudioTransferClient) CommitStudioEventCreate(ctx context.Context, in StudioEventApproval[BroadcastEventInput]) (BroadcastOperation, error) {
	return commitEvent(ctx, c, "create", in)
}

// CommitStudioEventAttach submits once. Queue acceptance does not prove provider success.
func (c *StudioTransferClient) CommitStudioEventAttach(ctx context.Context, in StudioEventApproval[string]) (BroadcastOperation, error) {
	return commitEvent(ctx, c, "attach", in)
}

// StudioEventCreateStatus reads the original signed creation operation.
func (c *StudioTransferClient) StudioEventCreateStatus(ctx context.Context, ref StudioEventRef) (BroadcastOperation, error) {
	return c.eventOperation(ctx, "create", "create", "", ref, nil)
}

// StudioEventAttachStatus reads the original signed attachment operation.
func (c *StudioTransferClient) StudioEventAttachStatus(ctx context.Context, ref StudioEventRef) (BroadcastOperation, error) {
	return c.eventOperation(ctx, "attach", "attach", "", ref, nil)
}
