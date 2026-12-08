package bibleit

import (
	"context"
	"regexp"
)

// StudioDefaultSceneEdit pins one draft revision and its proposed default scene.
type StudioDefaultSceneEdit struct {
	OrganizationID   string `json:"organization_id"`
	SetupID          string `json:"setup_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	SceneID          string `json:"scene_id"`
}

// StudioDefaultSceneIntent is a short-lived ticket for the approved edit.
type StudioDefaultSceneIntent struct {
	RequestID string `json:"request_id"`
	ExpiresAt int64  `json:"expires_at"`
}

var sceneID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")

func (c *StudioTransferClient) PrepareStudioDefaultScene(ctx context.Context, edit StudioDefaultSceneEdit) (StudioDefaultSceneIntent, error) {
	var p StudioDefaultSceneIntent
	if !studioID.MatchString(edit.OrganizationID) || !studioID.MatchString(edit.SetupID) || !sceneID.MatchString(edit.SceneID) || edit.ExpectedRevision < 1 || edit.ExpectedRevision > (1<<53)-2 {
		return p, errTransferInput
	}
	if err := c.transferCall(ctx, "prepare_default_scene", edit, &p, "request_id", "expires_at"); err != nil {
		return StudioDefaultSceneIntent{}, err
	}
	if !studioTicket.MatchString(p.RequestID) || p.ExpiresAt <= 0 || p.ExpiresAt > (1<<53)-1 {
		return StudioDefaultSceneIntent{}, errTransferResponse
	}
	return p, nil
}

// CommitStudioDefaultScene attempts the same signed edit once. After a lost reply,
// inspect its status and explicitly replay with the original ticket and scene.
func (c *StudioTransferClient) CommitStudioDefaultScene(ctx context.Context, i StudioWriteIntent, scene string) (StudioTransferReceipt, error) {
	if !i.valid() || !sceneID.MatchString(scene) {
		return StudioTransferReceipt{}, errTransferInput
	}
	return c.commitStudio(ctx, "commit_default_scene", struct {
		StudioWriteIntent
		SceneID string `json:"scene_id"`
	}{i, scene})
}

func (c *StudioTransferClient) StudioDefaultSceneStatus(ctx context.Context, i StudioWriteIntent) (StudioWriteStatus, error) {
	return c.studioStatus(ctx, "get_default_scene_status", i)
}
