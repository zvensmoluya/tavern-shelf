package app

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/zvensmoluya/tavern-shelf/internal/importer"
	"github.com/zvensmoluya/tavern-shelf/internal/library"
	"github.com/zvensmoluya/tavern-shelf/internal/resource"
	"github.com/zvensmoluya/tavern-shelf/internal/store"
	"github.com/zvensmoluya/tavern-shelf/internal/studio"
)

type DraftRequest struct {
	CharacterID string        `json:"characterId"`
	Original    bool          `json:"original"`
	Parts       *studio.Parts `json:"parts"`
}

func (a *App) NewDraft(ctx context.Context, req DraftRequest) (studio.Draft, error) {
	if req.CharacterID == "" {
		if req.Parts != nil || req.Original {
			return studio.Draft{}, errors.New("请选择二创来源")
		}
		return a.Store.CreateDraft(ctx, studio.Blank(), nil, nil)
	}
	c, doc, raw, err := a.cardDocument(ctx, req.CharacterID, req.Original)
	if err != nil {
		return studio.Draft{}, err
	}
	parts := studio.FullCard()
	if req.Parts != nil {
		parts = *req.Parts
	}
	body, base, err := studio.Remix(doc.Payload(), c.ID, !req.Original && c.Personal != nil, parts)
	if err != nil {
		return studio.Draft{}, err
	}
	var cover []byte
	if body.Remix.Name == "" {
		body.Remix.Name = c.Name
	}
	if parts.Cover && bytes.HasPrefix(raw, []byte("\x89PNG")) {
		cover, err = studio.NormalizeCover(raw)
		if err != nil {
			return studio.Draft{}, err
		}
	}
	return a.Store.CreateDraft(ctx, body, base, cover)
}

func (a *App) Material(ctx context.Context, kind, id string, original bool) (studio.Material, error) {
	switch kind {
	case "character":
		c, doc, _, err := a.cardDocument(ctx, id, original)
		if err != nil {
			return studio.Material{}, err
		}
		m, err := studio.CardMaterial(doc.Payload())
		m.Personal = !original && c.Personal != nil
		if m.Name == "" {
			m.Name = c.Name
		}
		return m, err
	case "draft":
		d, err := a.Store.Draft(ctx, id, true)
		if err != nil {
			return studio.Material{}, err
		}
		return d.Material()
	case "worldbook":
		r, err := a.Store.GetResource(ctx, id)
		if err != nil {
			return studio.Material{}, err
		}
		if r.Kind != library.ResourceWorldbook {
			return studio.Material{}, errors.New("请选择独立世界书")
		}
		raw, err := resource.ReadManaged(a.Paths.Library, r.SourceRelPath, r.SourceHash)
		if err != nil {
			return studio.Material{}, err
		}
		book, warnings, err := resource.EmbeddedWorldbook(raw)
		if err != nil {
			return studio.Material{}, err
		}
		m, err := studio.BookMaterial(book)
		m.Warnings = append(m.Warnings, warnings...)
		m.Name = r.Name
		return m, err
	default:
		return studio.Material{}, errors.New("不支持的素材类型")
	}
}

func (a *App) DraftWorldbook(ctx context.Context, id string, revision int64, name string, indexes []int, confirmation string) (importer.Result, error) {
	d, err := a.Store.Draft(ctx, id, true)
	if err != nil {
		return importer.Result{}, err
	}
	if d.Revision != revision {
		return importer.Result{}, store.ErrDraftConflict
	}
	book, err := d.SelectedBook(strings.TrimSpace(name), indexes)
	if err != nil {
		return importer.Result{}, err
	}
	return a.saveWorldbook(ctx, book, name, confirmation, nil)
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
