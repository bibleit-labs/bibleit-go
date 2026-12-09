package bibleit

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"
)

// StudioSetupDuplicate identifies the source revision and exact UTF-8 copy name.
type StudioSetupDuplicate struct {
	OrganizationID   string `json:"organization_id"`
	SetupID          string `json:"setup_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	Name             string `json:"name"`
}

// StudioTargetWriteIntent identifies the signed request to use for commit, status and replay.
type StudioTargetWriteIntent struct {
	RequestID string `json:"request_id"`
	ExpiresAt int64  `json:"expires_at"`
}

func validDuplicateName(name string) bool {
	return len(name) <= 160 && utf8.ValidString(name) && strings.TrimSpace(name) != "" && strings.IndexFunc(name, unicode.IsControl) < 0
}

// PrepareStudioSetupDuplicate signs one copy request in the selected workspace.
func (c *StudioTransferClient) PrepareStudioSetupDuplicate(ctx context.Context, input StudioSetupDuplicate) (StudioTargetWriteIntent, error) {
	if !studioID.MatchString(input.OrganizationID) || !studioID.MatchString(input.SetupID) || input.ExpectedRevision < 1 || input.ExpectedRevision > (1<<53)-2 || !validDuplicateName(input.Name) {
		return StudioTargetWriteIntent{}, errTransferInput
	}
	return c.prepareTargetWrite(ctx, "prepare_setup_duplicate", input)
}

func (c *StudioTransferClient) prepareTargetWrite(ctx context.Context, route string, input any) (StudioTargetWriteIntent, error) {
	var p StudioTargetWriteIntent
	if err := c.transferCall(ctx, route, input, &p, "request_id", "expires_at"); err != nil {
		return StudioTargetWriteIntent{}, err
	}
	if !studioTicket.MatchString(p.RequestID) || p.ExpiresAt <= 0 || p.ExpiresAt > (1<<53)-1 {
		return StudioTargetWriteIntent{}, errTransferResponse
	}
	return p, nil
}

// CommitStudioSetupDuplicate submits the original signed request once.
// After an uncertain response, check status and replay with the same ticket and name.
func (c *StudioTransferClient) CommitStudioSetupDuplicate(ctx context.Context, intent StudioWriteIntent, name string) (StudioTransferReceipt, error) {
	if !intent.valid() || !validDuplicateName(name) {
		return StudioTransferReceipt{}, errTransferInput
	}
	return c.commitStudio(ctx, "commit_setup_duplicate", struct {
		StudioWriteIntent
		Name string `json:"name"`
	}{intent, name})
}

// StudioSetupDuplicateStatus reconciles a request under the issuing grant.
func (c *StudioTransferClient) StudioSetupDuplicateStatus(ctx context.Context, intent StudioWriteIntent) (StudioWriteStatus, error) {
	return c.studioStatus(ctx, "get_setup_duplicate_status", intent)
}
