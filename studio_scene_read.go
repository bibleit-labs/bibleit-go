package bibleit

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// StudioScene describes a saved scene. Enabled is the saved selection state.
type StudioScene struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// StudioSetupScenes preserves document order, including disabled scenes.
type StudioSetupScenes struct {
	ID             string        `json:"id"`
	OrganizationID string        `json:"organization_id"`
	Revision       int64         `json:"revision"`
	DefaultSceneID string        `json:"default_scene_id"`
	Scenes         []StudioScene `json:"scenes"`
}

// GetStudioSetupScenes inspects a saved Setup using workspace read consent.
func (c *StudioTransferClient) GetStudioSetupScenes(ctx context.Context, org, setup string) (StudioSetupScenes, error) {
	var zero StudioSetupScenes
	if !studioID.MatchString(org) || !studioID.MatchString(setup) {
		return zero, errTransferInput
	}
	var raw json.RawMessage
	if err := c.transferCall(ctx, "get_setup_scenes", map[string]string{"organization_id": org, "setup_id": setup}, &raw, "id", "organization_id", "revision", "default_scene_id", "scenes"); err != nil {
		return zero, err
	}
	var w struct {
		ID             string `json:"id"`
		OrganizationID string `json:"organization_id"`
		Revision       int64  `json:"revision"`
		DefaultSceneID string `json:"default_scene_id"`
		Scenes         []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Enabled *bool  `json:"enabled"`
		} `json:"scenes"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !utf8.Valid(raw) || dec.Decode(&w) != nil || w.ID != setup || w.OrganizationID != org || w.Revision < 1 || w.Revision > (1<<53)-1 || len(w.Scenes) < 1 || len(w.Scenes) > 32 {
		return zero, errTransferResponse
	}
	out := StudioSetupScenes{ID: w.ID, OrganizationID: w.OrganizationID, Revision: w.Revision, DefaultSceneID: w.DefaultSceneID, Scenes: make([]StudioScene, 0, len(w.Scenes))}
	seen := make(map[string]bool, len(w.Scenes))
	for _, s := range w.Scenes {
		if !sceneID.MatchString(s.ID) || seen[s.ID] || s.Enabled == nil || len(s.Name) > 160 || strings.TrimSpace(s.Name) == "" || strings.IndexFunc(s.Name, unicode.IsControl) >= 0 {
			return zero, errTransferResponse
		}
		seen[s.ID] = true
		out.Scenes = append(out.Scenes, StudioScene{ID: s.ID, Name: s.Name, Enabled: *s.Enabled})
	}
	if !seen[w.DefaultSceneID] {
		return zero, errTransferResponse
	}
	return out, nil
}
