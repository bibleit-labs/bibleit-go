package bibleit

import (
	"context"
	"errors"
)

// StudioSetupDelete identifies the workspace, Setup and revision confirmed for deletion.
type StudioSetupDelete struct {
	OrganizationID   string `json:"organization_id"`
	SetupID          string `json:"setup_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

// StudioSetupDeleteReceipt records the outcome of an explicitly confirmed deletion.
type StudioSetupDeleteReceipt struct {
	ResultState     string `json:"result_state"`
	Terminal        bool   `json:"terminal"`
	Applied         bool   `json:"applied"`
	Replayed        bool   `json:"replayed"`
	ID              string `json:"id,omitempty"`
	DeletedRevision int64  `json:"deleted_revision,omitempty"`
}

func (d StudioSetupDelete) valid() bool {
	return studioID.MatchString(d.OrganizationID) && studioID.MatchString(d.SetupID) &&
		d.ExpectedRevision >= 1 && d.ExpectedRevision <= (1<<53)-2
}

// PrepareStudioSetupDelete obtains an intent bound to the exact target and current grant.
func (c *StudioTransferClient) PrepareStudioSetupDelete(ctx context.Context, target StudioSetupDelete) (StudioTargetWriteIntent, error) {
	if !target.valid() {
		return StudioTargetWriteIntent{}, errTransferInput
	}
	return c.prepareTargetWrite(ctx, "prepare_setup_delete", target)
}

// CommitStudioSetupDelete submits the original signed intent and confirmed target once.
// After ErrStudioCommitUnknown, check status before explicitly replaying the same request.
func (c *StudioTransferClient) CommitStudioSetupDelete(ctx context.Context, target StudioSetupDelete, requestID string) (StudioSetupDeleteReceipt, error) {
	if !target.valid() || !studioTicket.MatchString(requestID) {
		return StudioSetupDeleteReceipt{}, errTransferInput
	}
	input := struct {
		StudioSetupDelete
		RequestID string `json:"request_id"`
	}{target, requestID}
	var r StudioSetupDeleteReceipt
	if err := c.transferCall(ctx, "commit_setup_delete", input, &r, "result_state", "terminal", "applied", "replayed"); err != nil {
		return StudioSetupDeleteReceipt{}, err
	}
	if r.Terminal {
		switch r.ResultState {
		case "deleted":
			if r.Applied && r.ID == target.SetupID && r.DeletedRevision == target.ExpectedRevision {
				return r, nil
			}
		case "rejected", "rejected_receipt_expired", "applied_receipt_expired":
			if r.ID == "" && r.DeletedRevision == 0 && (r.ResultState == "rejected" || r.Replayed) &&
				r.Applied == (r.ResultState == "applied_receipt_expired") {
				return r, nil
			}
		}
	}
	return StudioSetupDeleteReceipt{}, errors.Join(ErrStudioCommitUnknown, errTransferResponse)
}

// StudioSetupDeleteStatus reconciles a deletion even after the confirmed Setup is gone.
func (c *StudioTransferClient) StudioSetupDeleteStatus(ctx context.Context, intent StudioWriteIntent) (StudioWriteStatus, error) {
	return c.studioStatus(ctx, "get_setup_delete_status", intent)
}
