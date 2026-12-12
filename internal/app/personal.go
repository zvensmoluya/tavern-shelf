package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
	"github.com/zvensmoluya/tavern-shelf/internal/library"
	"github.com/zvensmoluya/tavern-shelf/internal/store"
)

var ErrEditConflict = store.ErrEditConflict

type Editor struct {
	Fields   []card.EditField `json:"fields"`
	CanAdd   bool             `json:"canAdd"`
	Edits    card.Edits       `json:"edits"`
	Revision string           `json:"revision"`
}

func editVersion(c library.Character) string {
	if c.Personal != nil {
		return c.Personal.Hash
	}
	return c.SourceHash
}

func openEditSource(c library.Character, path string) (*card.EditDocument, error) {
	raw, err := readEditSource(c, path)
	if err != nil {
		return nil, err
	}
	return card.OpenEditor(raw)
}

func readEditSource(c library.Character, path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open card for editing: %w", err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, card.MaxSourceSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > card.MaxSourceSize || fmt.Sprintf("%x", sha256.Sum256(raw)) != c.SourceHash {
		return nil, errors.New("原件大小或校验值异常，无法编辑")
	}
	return raw, nil
}

func (a *App) cardDocument(ctx context.Context, id string, original bool) (library.Character, *card.EditDocument, []byte, error) {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	c, path, err := a.SourcePath(ctx, id)
	if err != nil {
		return c, nil, nil, err
	}
	raw, err := readEditSource(c, path)
	if err != nil {
		return c, nil, nil, err
	}
	doc, err := card.OpenEditor(raw)
	if err == nil && !original && c.Personal != nil {
		raw, err = doc.Render(c.Personal.Edits)
		if err != nil {
			return c, nil, nil, err
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != c.Personal.Hash {
			return c, nil, nil, errors.New("个人修订未通过完整性校验")
		}
		doc, err = card.OpenEditor(raw)
	}
	return c, doc, raw, err
}

func (a *App) Editor(ctx context.Context, id string) (Editor, error) {
	c, path, err := a.SourcePath(ctx, id)
	if err != nil {
		return Editor{}, err
	}
	doc, err := openEditSource(c, path)
	if err != nil {
		return Editor{}, err
	}
	result := Editor{Fields: doc.Fields(), CanAdd: doc.CanAdd(), Revision: editVersion(c)}
	if c.Personal != nil {
		result.Edits = c.Personal.Edits
	}
	return result, nil
}

func (a *App) SavePersonal(ctx context.Context, id, version string, edits card.Edits) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	c, path, err := a.SourcePath(ctx, id)
	if err != nil {
		return err
	}
	if editVersion(c) != version {
		return ErrEditConflict
	}
	if edits.Empty() {
		return a.Store.SetPersonal(ctx, id, version, nil)
	}
	doc, err := openEditSource(c, path)
	if err != nil {
		return err
	}
	raw, err := doc.Render(edits)
	if err != nil {
		return err
	}
	var parsed card.Character
	if bytes.HasPrefix(raw, []byte("\x89PNG")) {
		parsed, err = card.ParsePNG(bytes.NewReader(raw))
	} else {
		parsed, err = card.ParseJSON(bytes.NewReader(raw))
	}
	if err != nil {
		return fmt.Errorf("verify edited card: %w", err)
	}
	parsed.Manifest.Character.Name = c.Name
	revision := &library.PersonalRevision{Edits: edits, Hash: fmt.Sprintf("%x", sha256.Sum256(raw)), Size: int64(len(raw)), Manifest: parsed.Manifest}
	return a.Store.SetPersonal(ctx, id, version, revision)
}

func (a *App) restorePersonal(ctx context.Context, id string, edits card.Edits) error {
	c, err := a.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	if c.Personal != nil {
		if reflect.DeepEqual(c.Personal.Edits, edits) {
			return nil
		}
		return errors.New("库里已有不同的个人修订，已保留双方数据")
	}
	return a.SavePersonal(ctx, id, c.SourceHash, edits)
}

// PlayablePath materializes a disposable transfer file. The transfer server
// verifies the session digest again before serving a later request.
func (a *App) PlayablePath(ctx context.Context, id string) (library.Character, string, error) {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	c, path, err := a.SourcePath(ctx, id)
	if err != nil || c.Personal == nil {
		return c, path, err
	}
	target := filepath.Join(filepath.Dir(path), "playable.card")
	if f, err := os.Open(target); err == nil {
		digest := sha256.New()
		size, readErr := io.Copy(digest, io.LimitReader(f, card.MaxSourceSize+1))
		_ = f.Close()
		if readErr == nil && size == c.Personal.Size && fmt.Sprintf("%x", digest.Sum(nil)) == c.Personal.Hash {
			c.SourceHash = c.Personal.Hash
			c.SourceSize = c.Personal.Size
			return c, target, nil
		}
	}
	doc, err := openEditSource(c, path)
	if err != nil {
		return c, "", err
	}
	raw, err := doc.Render(c.Personal.Edits)
	if err != nil {
		return c, "", err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != c.Personal.Hash {
		return c, "", errors.New("个人修订未通过完整性校验")
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "playable-*.tmp")
	if err != nil {
		return c, "", err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(raw)
	closeErr := temp.Close()
	if err != nil {
		return c, "", err
	}
	if closeErr != nil {
		return c, "", closeErr
	}
	if err = os.Rename(temp.Name(), target); err != nil {
		return c, "", fmt.Errorf("prepare edited card for transfer: %w", err)
	}
	c.SourceHash = c.Personal.Hash
	c.SourceSize = c.Personal.Size
	return c, target, nil
}
