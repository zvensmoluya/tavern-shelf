package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zvensmoluya/tavern-shelf/internal/importer"
	"github.com/zvensmoluya/tavern-shelf/internal/library"
	"github.com/zvensmoluya/tavern-shelf/internal/resource"
)

type WorldbookReview struct {
	Fields []string `json:"fields"`
	Token  string   `json:"token"`
}

func (r *WorldbookReview) Error() string {
	return "部分设置仅保存在内嵌世界书原始数据中，请确认后另存"
}

func (a *App) CopyWorldbook(ctx context.Context, id, name, confirmation string) (importer.Result, error) {
	c, doc, _, err := a.cardDocument(ctx, id, false)
	if err != nil {
		return importer.Result{}, err
	}
	book, err := doc.EmbeddedWorldbook()
	if err != nil {
		return importer.Result{}, err
	}
	origins := library.WorldbookOrigins{c.ID: {Name: c.Name, Filename: c.SourceFilename}}
	return a.saveWorldbook(ctx, book, name, confirmation, origins)
}

func (a *App) saveWorldbook(ctx context.Context, book []byte, name, confirmation string, origins library.WorldbookOrigins) (importer.Result, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 120 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return importer.Result{}, errors.New("请输入 1 至 120 个字符的书名")
	}
	raw, warnings, err := resource.StandaloneWorldbook(book, name)
	if err != nil {
		return importer.Result{}, err
	}
	if int64(len(raw)) > MaxUploadSize {
		return importer.Result{}, errors.New("另存后的独立世界书超过 64 MiB")
	}
	if len(warnings) > 0 || confirmation != "" {
		token := fmt.Sprintf("%x", sha256.Sum256(raw))
		if confirmation != token {
			if len(warnings) == 0 {
				return importer.Result{}, errors.New("世界书内容已更新，请重新打开另存表单")
			}
			return importer.Result{}, &WorldbookReview{Fields: warnings, Token: token}
		}
	}
	// Keep the user-facing title separate from Windows filename constraints.
	stem := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	stem = strings.TrimRight(stem, ". ")
	if len(stem) > 160 || !filepath.IsLocal(stem+".json") || stem == "" {
		stem = fmt.Sprintf("worldbook-%x", sha256.Sum256(raw))[:22]
	}
	return a.importReader(ctx, stem+".json", bytes.NewReader(raw), MaxUploadSize, ErrUploadTooLarge, "worldbook-", false, origins)
}
