package app

import (
	"bytes"
	"context"

	"github.com/zvensmoluya/tavern-shelf/internal/importer"
	"github.com/zvensmoluya/tavern-shelf/internal/store"
	"github.com/zvensmoluya/tavern-shelf/internal/studio"
)

func (a *App) NewDraft(ctx context.Context, characterID string) (studio.Draft, error) {
	if characterID == "" {
		return a.Store.CreateDraft(ctx, studio.Blank(), nil, nil)
	}
	_, doc, raw, err := a.currentDocument(ctx, characterID)
	if err != nil {
		return studio.Draft{}, err
	}
	base := doc.Payload()
	body, err := studio.FromCard(base)
	if err != nil {
		return studio.Draft{}, err
	}
	var cover []byte
	if bytes.HasPrefix(raw, []byte("\x89PNG")) {
		cover, err = studio.NormalizeCover(raw)
		if err != nil {
			return studio.Draft{}, err
		}
	}
	return a.Store.CreateDraft(ctx, body, base, cover)
}

func (a *App) DraftArtifact(ctx context.Context, id string, version int64, format string) (studio.Artifact, error) {
	draft, err := a.Store.Draft(ctx, id, true)
	if err != nil {
		return studio.Artifact{}, err
	}
	if version != draft.Revision {
		return studio.Artifact{}, store.ErrDraftConflict
	}
	return draft.Export(format)
}

func (a *App) CollectDraft(ctx context.Context, id string, version int64) (importer.Result, error) {
	artifact, err := a.DraftArtifact(ctx, id, version, "")
	if err != nil {
		return importer.Result{}, err
	}
	return a.ImportCharacterUpload(ctx, artifact.Filename, bytes.NewReader(artifact.Raw))
}
