package bibleit

import (
	"context"
	"regexp"
	"strings"
)

// StudioSetupExport identifies the exact saved revision to download.
type StudioSetupExport struct {
	OrganizationID   string `json:"organization_id"`
	SetupID          string `json:"setup_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}

// StudioSetupDownload is a private browser link and its Unix expiration time.
type StudioSetupDownload struct {
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expires_at"`
}

var downloadTicket = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// PrepareStudioSetupDownload issues a short-lived link for the signed-in recipient.
func (c *StudioTransferClient) PrepareStudioSetupDownload(ctx context.Context, in StudioSetupExport) (StudioSetupDownload, error) {
	var out StudioSetupDownload
	if !studioID.MatchString(in.OrganizationID) || !studioID.MatchString(in.SetupID) || in.ExpectedRevision < 1 || in.ExpectedRevision > (1<<53)-1 {
		return out, errTransferInput
	}
	if err := c.transferCall(ctx, "prepare_setup_download", in, &out, "url", "expires_at"); err != nil {
		return StudioSetupDownload{}, err
	}
	ticket, ok := strings.CutPrefix(out.URL, ServerEndpoint+"/private/studio/setup-download/")
	if !ok || len(ticket) > 4096 || !downloadTicket.MatchString(ticket) || out.ExpiresAt <= 0 {
		return StudioSetupDownload{}, errTransferResponse
	}
	return out, nil
}
