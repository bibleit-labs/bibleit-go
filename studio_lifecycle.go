package bibleit

import "context"

// StudioEventTarget identifies the exact workspace event revision to propose.
type StudioEventTarget struct {
	OrganizationID   string `json:"organization_id"`
	EventID          string `json:"event_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

// StudioTransitionRef correlates both the operation and its event on replay.
// An empty RequestID triggers grant-bound lookup before commit or status.
type StudioTransitionRef struct {
	StudioEventRef
	EventID string `json:"event_id"`
}

// StudioTransition binds one provider action to a channel and event revision.
type StudioTransition struct {
	StudioTransitionRef
	Kind             string `json:"kind"`
	ChannelID        string `json:"channel_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

// StudioTransitionProposal must be presented for separate user approval.
type StudioTransitionProposal struct {
	StudioTransition
	ExpiresAt int64 `json:"expires_at"`
}

// StudioTransitionApproval repeats the proposal without its expiry.
type StudioTransitionApproval struct {
	StudioTransition
	Approved bool `json:"approved"`
}

type eventTransition struct{ route, kind string }

func (t StudioEventTarget) valid() bool {
	return studioID.MatchString(t.OrganizationID) && studioID.MatchString(t.EventID) && t.ExpectedRevision > 0 && t.ExpectedRevision < 1<<53-1
}

func (a eventTransition) prepare(ctx context.Context, c *StudioTransferClient, target StudioEventTarget) (StudioTransitionProposal, error) {
	var p StudioTransitionProposal
	if !target.valid() {
		return p, errTransferInput
	}
	p, err := a.proposal(ctx, c, "prepare_event_", target)
	if err != nil {
		return StudioTransitionProposal{}, err
	}
	if p.OrganizationID != target.OrganizationID || p.EventID != target.EventID || p.ExpectedRevision != target.ExpectedRevision {
		return StudioTransitionProposal{}, errTransferResponse
	}
	return p, nil
}

// RecoverStudioEventTransition retrieves the original grant-bound proposal.
// Kind must be testing, live or complete. Lookup never renews or approves it.
func (c *StudioTransferClient) RecoverStudioEventTransition(ctx context.Context, organizationID, operationID, kind string) (StudioTransitionProposal, error) {
	for _, a := range []eventTransition{transitionTest, transitionGoLive, transitionEnd} {
		if a.kind == kind {
			return a.recover(ctx, c, organizationID, operationID)
		}
	}
	return StudioTransitionProposal{}, errTransferInput
}

func (a eventTransition) recover(ctx context.Context, c *StudioTransferClient, org, op string) (StudioTransitionProposal, error) {
	if !studioID.MatchString(org) || !studioID.MatchString(op) {
		return StudioTransitionProposal{}, errTransferInput
	}
	p, err := a.proposal(ctx, c, "recover_event_", map[string]string{"organization_id": org, "operation_id": op})
	if err != nil {
		return StudioTransitionProposal{}, err
	}
	if p.OrganizationID != org || p.OperationID != op {
		return StudioTransitionProposal{}, errTransferResponse
	}
	return p, nil
}

func (a eventTransition) proposal(ctx context.Context, c *StudioTransferClient, prefix string, input any) (StudioTransitionProposal, error) {
	var p StudioTransitionProposal
	if err := c.transferCall(ctx, prefix+a.route, input, &p, "organization_id", "event_id", "expected_revision", "operation_id", "request_id", "channel_id", "kind", "expires_at"); err != nil {
		return StudioTransitionProposal{}, err
	}
	target := StudioEventTarget{p.OrganizationID, p.EventID, p.ExpectedRevision}
	if !target.valid() || p.Kind != a.kind || !studioProviderID.MatchString(p.ChannelID) || !studioTicket.MatchString(p.RequestID) || !studioID.MatchString(p.OperationID) || p.ExpiresAt <= 0 {
		return StudioTransitionProposal{}, errTransferResponse
	}
	return p, nil
}

func (a eventTransition) commit(ctx context.Context, c *StudioTransferClient, in StudioTransitionApproval) (BroadcastOperation, error) {
	target := StudioEventTarget{in.OrganizationID, in.EventID, in.ExpectedRevision}
	if !in.Approved || in.Kind != a.kind || !target.valid() || !studioProviderID.MatchString(in.ChannelID) {
		return BroadcastOperation{}, errTransferInput
	}
	if in.RequestID == "" {
		p, err := a.recover(ctx, c, in.OrganizationID, in.OperationID)
		if err != nil {
			return BroadcastOperation{}, err
		}
		in.RequestID = p.RequestID
		if in.StudioTransition != p.StudioTransition {
			return BroadcastOperation{}, errTransferInput
		}
	}
	return c.eventOperation(ctx, a.route, a.kind, in.EventID, in.StudioEventRef, in)
}

func (a eventTransition) status(ctx context.Context, c *StudioTransferClient, ref StudioTransitionRef) (BroadcastOperation, error) {
	if !studioID.MatchString(ref.EventID) {
		return BroadcastOperation{}, errTransferInput
	}
	if ref.RequestID == "" {
		p, err := a.recover(ctx, c, ref.OrganizationID, ref.OperationID)
		if err != nil {
			return BroadcastOperation{}, err
		}
		if ref.EventID != p.EventID {
			return BroadcastOperation{}, errTransferInput
		}
		ref.RequestID = p.RequestID
	}
	return c.eventOperation(ctx, a.route, a.kind, ref.EventID, ref.StudioEventRef, nil)
}

var transitionTest = eventTransition{"test", "testing"}

// PrepareStudioEventTest proposes testing without queueing a transition.
func (c *StudioTransferClient) PrepareStudioEventTest(ctx context.Context, target StudioEventTarget) (StudioTransitionProposal, error) {
	return transitionTest.prepare(ctx, c, target)
}

// CommitStudioEventTest submits once. Check status after ErrStudioCommitUnknown.
func (c *StudioTransferClient) CommitStudioEventTest(ctx context.Context, in StudioTransitionApproval) (BroadcastOperation, error) {
	return transitionTest.commit(ctx, c, in)
}

// StudioEventTestStatus checks the original signed operation.
func (c *StudioTransferClient) StudioEventTestStatus(ctx context.Context, ref StudioTransitionRef) (BroadcastOperation, error) {
	return transitionTest.status(ctx, c, ref)
}

var transitionGoLive = eventTransition{"go_live", "live"}

// PrepareStudioEventGoLive proposes live without queueing a transition.
func (c *StudioTransferClient) PrepareStudioEventGoLive(ctx context.Context, target StudioEventTarget) (StudioTransitionProposal, error) {
	return transitionGoLive.prepare(ctx, c, target)
}

// CommitStudioEventGoLive submits once. Check status after ErrStudioCommitUnknown.
func (c *StudioTransferClient) CommitStudioEventGoLive(ctx context.Context, in StudioTransitionApproval) (BroadcastOperation, error) {
	return transitionGoLive.commit(ctx, c, in)
}

// StudioEventGoLiveStatus checks the original signed operation.
func (c *StudioTransferClient) StudioEventGoLiveStatus(ctx context.Context, ref StudioTransitionRef) (BroadcastOperation, error) {
	return transitionGoLive.status(ctx, c, ref)
}

var transitionEnd = eventTransition{"end", "complete"}

// PrepareStudioEventEnd proposes complete without queueing a transition.
func (c *StudioTransferClient) PrepareStudioEventEnd(ctx context.Context, target StudioEventTarget) (StudioTransitionProposal, error) {
	return transitionEnd.prepare(ctx, c, target)
}

// CommitStudioEventEnd submits once. Check status after ErrStudioCommitUnknown.
func (c *StudioTransferClient) CommitStudioEventEnd(ctx context.Context, in StudioTransitionApproval) (BroadcastOperation, error) {
	return transitionEnd.commit(ctx, c, in)
}

// StudioEventEndStatus checks the original signed operation.
func (c *StudioTransferClient) StudioEventEndStatus(ctx context.Context, ref StudioTransitionRef) (BroadcastOperation, error) {
	return transitionEnd.status(ctx, c, ref)
}
