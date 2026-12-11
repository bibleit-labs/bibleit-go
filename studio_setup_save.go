package bibleit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

const maxSetupSaveBytes = 1 << 20
const maxSetupSaveChunk = 3072

// PrepareStudioSetupSave binds an existing Setup revision to the exact upload bytes.
func (c *StudioTransferClient) PrepareStudioSetupSave(ctx context.Context, org, setup string, revision int64, document []byte) (StudioTargetWriteIntent, error) {
	if !studioID.MatchString(org) || !studioID.MatchString(setup) || revision < 1 || revision > (1<<53)-2 || len(document) < 2 || len(document) > maxSetupSaveBytes {
		return StudioTargetWriteIntent{}, errTransferInput
	}
	digest := sha256.Sum256(document)
	input := struct {
		studioPrepareInput
		SetupID          string `json:"setup_id"`
		ExpectedRevision int64  `json:"expected_revision"`
	}{studioPrepareInput{org, len(document), hex.EncodeToString(digest[:])}, setup, revision}
	return c.prepareTargetWrite(ctx, "prepare_setup_save", input)
}

// BeginStudioSetupSave reserves a buffer under the original signed intent.
func (c *StudioTransferClient) BeginStudioSetupSave(ctx context.Context, i StudioWriteIntent) (StudioTransferProgress, error) {
	if !i.valid() {
		return StudioTransferProgress{}, errTransferInput
	}
	return c.transferProgress(ctx, "begin_setup_save_transfer", i, "", maxSetupSaveBytes, maxSetupSaveChunk)
}

// InspectStudioSetupSave returns the next byte offset for the original upload.
func (c *StudioTransferClient) InspectStudioSetupSave(ctx context.Context, t StudioTransfer) (StudioTransferProgress, error) {
	if !t.valid() {
		return StudioTransferProgress{}, errTransferInput
	}
	return c.transferProgress(ctx, "inspect_setup_save_transfer", t, t.TransferID, maxSetupSaveBytes, maxSetupSaveChunk)
}

// AppendStudioSetupSave sends a chunk at its exact byte offset.
func (c *StudioTransferClient) AppendStudioSetupSave(ctx context.Context, t StudioTransfer, offset int, data []byte) (StudioTransferOffset, error) {
	return c.appendStudioChunk(ctx, "append_setup_save_transfer", t, offset, data, maxSetupSaveBytes, maxSetupSaveChunk)
}

// CommitStudioSetupSave makes one commit attempt. Reconcile an unknown outcome
// with StudioSetupSaveStatus before replaying the original transfer.
func (c *StudioTransferClient) CommitStudioSetupSave(ctx context.Context, t StudioTransfer) (StudioTransferReceipt, error) {
	if !t.valid() {
		return StudioTransferReceipt{}, errTransferInput
	}
	return c.commitStudio(ctx, "commit_setup_save_transfer", t)
}

// StudioSetupSaveStatus reads the original signed intent's receipt.
func (c *StudioTransferClient) StudioSetupSaveStatus(ctx context.Context, i StudioWriteIntent) (StudioWriteStatus, error) {
	return c.studioStatus(ctx, "get_setup_save_status", i)
}

// AbortStudioSetupSave discards the upload buffer.
func (c *StudioTransferClient) AbortStudioSetupSave(ctx context.Context, t StudioTransfer) error {
	return c.abortStudioTransfer(ctx, "abort_setup_save_transfer", t)
}
