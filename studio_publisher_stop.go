package bibleit

import (
	"context"
	"errors"
)

// StudioPublisherTarget identifies the exact local output revision to stop.
type StudioPublisherTarget struct {
	OrganizationID   string `json:"organization_id"`
	PublisherID      string `json:"publisher_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

func (t StudioPublisherTarget) valid() bool {
	return studioID.MatchString(t.OrganizationID) && studioID.MatchString(t.PublisherID) && t.ExpectedRevision > 0 && t.ExpectedRevision < 1<<53-1
}

// StudioPublisherStopRef binds lookup and replay to the original proposal.
type StudioPublisherStopRef struct {
	StudioPublisherTarget
	OperationID string `json:"operation_id"`
}

// StudioPublisherStopProposal expires at the given Unix time for first use.
type StudioPublisherStopProposal struct {
	StudioPublisherStopRef
	ExpiresAt int64 `json:"expires_at"`
}

// StudioPublisherStopApproval requires explicit confirmation of the output interruption.
type StudioPublisherStopApproval struct {
	StudioPublisherStopRef
	Approved bool `json:"approved"`
}

// StudioPublisherStopReceipt is the original acknowledgement. Inspect the
// publisher separately to confirm worker exit, even after a successful replay.
type StudioPublisherStopReceipt struct {
	StudioPublisherStopRef
	State    string `json:"state"`
	Revision int64  `json:"revision"`
	Replayed bool   `json:"replayed"`
}

// PrepareStudioPublisherStop signs a proposal without interrupting the publisher.
func (c *StudioTransferClient) PrepareStudioPublisherStop(ctx context.Context, target StudioPublisherTarget) (StudioPublisherStopProposal, error) {
	var p StudioPublisherStopProposal
	if !target.valid() {
		return p, errTransferInput
	}
	if err := c.transferCall(ctx, "prepare_publisher_stop", target, &p, "organization_id", "publisher_id", "expected_revision", "operation_id", "expires_at"); err != nil {
		return StudioPublisherStopProposal{}, err
	}
	if p.StudioPublisherTarget != target || !studioID.MatchString(p.OperationID) || p.ExpiresAt <= 0 {
		return StudioPublisherStopProposal{}, errTransferResponse
	}
	return p, nil
}

// CommitStudioPublisherStop submits once. On ErrStudioCommitUnknown, check
// StudioPublisherStopStatus before considering replay of the exact approval.
func (c *StudioTransferClient) CommitStudioPublisherStop(ctx context.Context, in StudioPublisherStopApproval) (StudioPublisherStopReceipt, error) {
	if !in.Approved {
		return StudioPublisherStopReceipt{}, errTransferInput
	}
	return c.publisherStopReceipt(ctx, in.StudioPublisherStopRef, true)
}

// StudioPublisherStopStatus reads the original receipt without requesting a stop.
func (c *StudioTransferClient) StudioPublisherStopStatus(ctx context.Context, ref StudioPublisherStopRef) (StudioPublisherStopReceipt, error) {
	return c.publisherStopReceipt(ctx, ref, false)
}

func (c *StudioTransferClient) publisherStopReceipt(ctx context.Context, ref StudioPublisherStopRef, commit bool) (StudioPublisherStopReceipt, error) {
	var out StudioPublisherStopReceipt
	if !ref.valid() || !studioID.MatchString(ref.OperationID) {
		return out, errTransferInput
	}
	route := "get_publisher_stop_status"
	var input any = ref
	if commit {
		route = "commit_publisher_stop"
		input = StudioPublisherStopApproval{StudioPublisherStopRef: ref, Approved: true}
	}
	if err := c.transferCall(ctx, route, input, &out, "organization_id", "publisher_id", "expected_revision", "operation_id", "state", "revision", "replayed"); err != nil {
		return StudioPublisherStopReceipt{}, err
	}
	if out.StudioPublisherStopRef != ref || out.Revision != ref.ExpectedRevision+1 || (out.State != "stopping" && out.State != "stopped") || (!commit && !out.Replayed) {
		if commit {
			return StudioPublisherStopReceipt{}, errors.Join(ErrStudioCommitUnknown, errTransferResponse)
		}
		return StudioPublisherStopReceipt{}, errTransferResponse
	}
	return out, nil
}
