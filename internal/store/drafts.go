package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zvensmoluya/tavern-shelf/internal/studio"
)

var ErrDraftConflict = errors.New("草稿已在其他窗口修改或删除，未覆盖对方的内容")

func (s *Store) CreateDraft(ctx context.Context, body studio.Manuscript, base, cover []byte) (studio.Draft, error) {
	meta := studio.Summary{ID: rand.Text(), Name: body.Name, Revision: 1, Updated: time.Now().UTC(), HasCover: len(cover) > 0, Copied: len(base) > 0}
	raw, err := json.Marshal(body)
	if err != nil {
		return studio.Draft{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO studio_drafts(id,revision,updated,name,manuscript,base,cover) VALUES(?,1,?,?,?,?,?)`,
		meta.ID, meta.Updated.Format(time.RFC3339Nano), meta.Name, raw, base, cover)
	if err != nil {
		return studio.Draft{}, fmt.Errorf("create draft: %w", err)
	}
	return studio.Draft{Summary: meta, Body: body}, nil
}

const draftMeta = "id,revision,updated,name,cover IS NOT NULL,base IS NOT NULL"

func readDraftMeta(row interface{ Scan(...any) error }, extra ...any) (studio.Summary, error) {
	var meta studio.Summary
	var updated string
	args := []any{&meta.ID, &meta.Revision, &updated, &meta.Name, &meta.HasCover, &meta.Copied}
	err := row.Scan(append(args, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return meta, ErrNotFound
	}
	if err != nil {
		return meta, fmt.Errorf("read draft: %w", err)
	}
	meta.Updated, err = time.Parse(time.RFC3339Nano, updated)
	return meta, err
}

func (s *Store) Drafts(ctx context.Context) ([]studio.Summary, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+draftMeta+" FROM studio_drafts ORDER BY updated DESC")
	if err != nil {
		return nil, fmt.Errorf("list drafts: %w", err)
	}
	defer rows.Close()
	list := []studio.Summary{}
	for rows.Next() {
		item, err := readDraftMeta(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *Store) Draft(ctx context.Context, id string, withAssets bool) (studio.Draft, error) {
	var d studio.Draft
	var raw []byte
	cols := ",manuscript"
	args := []any{&raw}
	if withAssets {
		cols += ",base,cover"
		args = append(args, &d.Base, &d.Cover)
	}
	row := s.db.QueryRowContext(ctx, "SELECT "+draftMeta+cols+" FROM studio_drafts WHERE id=?", id)
	meta, err := readDraftMeta(row, args...)
	if err != nil {
		return d, err
	}
	d.Summary = meta
	// A missing field marks a pre-split draft. An explicitly blank name is
	// intentional and must not resurrect the nickname from a remix's base.
	var saved struct {
		studio.Manuscript
		CharacterName *string `json:"characterName"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return d, fmt.Errorf("decode draft: %w", err)
	}
	d.Body = saved.Manuscript
	if saved.CharacterName != nil {
		d.Body.CharacterName = *saved.CharacterName
		return d, nil
	}
	d.Body.CharacterName = d.Body.Name
	if meta.Copied {
		base := d.Base
		if !withAssets {
			if err := s.db.QueryRowContext(ctx, "SELECT base FROM studio_drafts WHERE id=?", id).Scan(&base); err != nil {
				return d, fmt.Errorf("read legacy draft base: %w", err)
			}
		}
		var card struct {
			Data struct {
				Nickname string `json:"nickname"`
			} `json:"data"`
		}
		if json.Unmarshal(base, &card) == nil && strings.TrimSpace(card.Data.Nickname) != "" {
			d.Body.CharacterName = card.Data.Nickname
		}
	}
	return d, nil
}

func (s *Store) DraftCover(ctx context.Context, id string) ([]byte, error) {
	var cover []byte
	err := s.db.QueryRowContext(ctx, "SELECT cover FROM studio_drafts WHERE id=? AND cover IS NOT NULL", id).Scan(&cover)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return cover, err
}

func (s *Store) updateDraft(ctx context.Context, id string, revision int64, columns string, args ...any) (studio.Summary, error) {
	args = append(args, time.Now().UTC().Format(time.RFC3339Nano), id, revision)
	row := s.db.QueryRowContext(ctx, "UPDATE studio_drafts SET "+columns+",updated=?,revision=revision+1 WHERE id=? AND revision=? RETURNING "+draftMeta, args...)
	meta, err := readDraftMeta(row)
	if errors.Is(err, ErrNotFound) {
		return meta, ErrDraftConflict
	}
	return meta, err
}

func (s *Store) SaveDraft(ctx context.Context, id string, revision int64, body studio.Manuscript) (studio.Summary, error) {
	if body.Entries == nil || len(body.Openings) == 0 || body.Styles == nil || body.Tags == nil {
		return studio.Summary{}, errors.New("草稿不完整，未保存")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return studio.Summary{}, err
	}
	return s.updateDraft(ctx, id, revision, "name=?,manuscript=?", body.Name, raw)
}

func (s *Store) SetDraftCover(ctx context.Context, id string, revision int64, cover []byte) (studio.Summary, error) {
	return s.updateDraft(ctx, id, revision, "cover=?", cover)
}

func (s *Store) DeleteDraft(ctx context.Context, id string, revision int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM studio_drafts WHERE id=? AND revision=?", id, revision)
	if err != nil {
		return fmt.Errorf("delete draft: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrDraftConflict
	}
	return nil
}
