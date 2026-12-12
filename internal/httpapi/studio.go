package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/zvensmoluya/tavern-shelf/internal/app"
	"github.com/zvensmoluya/tavern-shelf/internal/importer"
	"github.com/zvensmoluya/tavern-shelf/internal/store"
	"github.com/zvensmoluya/tavern-shelf/internal/studio"
)

func draftError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrDraftConflict):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, errors.New("找不到此草稿或封面"))
	default:
		writeError(w, http.StatusUnprocessableEntity, err)
	}
}

func draftBody(w http.ResponseWriter, r *http.Request, body any) bool {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, app.MaxUploadSize))
	dec.DisallowUnknownFields()
	if media != "application/json" || dec.Decode(body) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, errors.New("无效的草稿数据或超过 64 MiB 上限"))
		return false
	}
	return true
}

func writeWorldbookResult(w http.ResponseWriter, result importer.Result, err error) {
	var review *app.WorldbookReview
	switch {
	case errors.As(err, &review):
		writeJSON(w, http.StatusOK, map[string]any{"review": review})
	case errors.Is(err, store.ErrNotFound):
		writeStoreError(w, err)
	case err != nil:
		draftError(w, err)
	default:
		status := http.StatusCreated
		if result.Duplicate {
			status = http.StatusOK
		}
		writeJSON(w, status, map[string]any{"id": result.Resource.ID, "name": result.Name, "duplicate": result.Duplicate})
	}
}

func registerStudio(mux *http.ServeMux, a *app.App) {
	mux.HandleFunc("GET /api/studio/materials/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		m, err := a.Material(r.Context(), r.PathValue("kind"), r.PathValue("id"), r.URL.Query().Get("original") == "true")
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, errors.New("找不到这份素材，请重新选择"))
				return
			}
			draftError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, m)
	})
	mux.HandleFunc("GET /api/drafts", func(w http.ResponseWriter, r *http.Request) {
		list, err := a.Store.Drafts(r.Context())
		if err != nil {
			draftError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /api/drafts", func(w http.ResponseWriter, r *http.Request) {
		var req app.DraftRequest
		if !draftBody(w, r, &req) {
			return
		}
		draft, err := a.NewDraft(r.Context(), req)
		if err != nil {
			draftError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, draft)
	})
	mux.HandleFunc("GET /api/drafts/{id}", func(w http.ResponseWriter, r *http.Request) {
		d, err := a.Store.Draft(r.Context(), r.PathValue("id"), false)
		if err != nil {
			draftError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, d)
	})
	mux.HandleFunc("GET /api/drafts/{id}/cover", func(w http.ResponseWriter, r *http.Request) {
		cover, err := a.Store.DraftCover(r.Context(), r.PathValue("id"))
		if err != nil {
			draftError(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(cover)
	})
	versioned := func(pattern string, handle func(http.ResponseWriter, *http.Request, string, int64) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			rev, err := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
			if err != nil || rev < 1 {
				writeError(w, http.StatusBadRequest, errors.New("缺少草稿版本"))
				return
			}
			if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, errors.New("需要 JSON 请求"))
				return
			}
			if err := handle(w, r, r.PathValue("id"), rev); err != nil {
				draftError(w, err)
			}
		})
	}
	versioned("PUT /api/drafts/{id}", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
		var body studio.Manuscript
		if !draftBody(w, r, &body) {
			return nil
		}
		meta, err := a.Store.SaveDraft(r.Context(), id, rev, body)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, meta)
		return nil
	})
	versioned("DELETE /api/drafts/{id}", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
		if err := a.Store.DeleteDraft(r.Context(), id, rev); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	for _, method := range []string{"PUT", "DELETE"} {
		versioned(method+" /api/drafts/{id}/cover", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
			var cover []byte
			if r.Method == http.MethodPut {
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, app.MaxUploadSize))
				if err != nil {
					return errors.New("无法读取封面或超过 64 MiB 上限")
				}
				cover, err = studio.NormalizeCover(raw)
				if err != nil {
					return err
				}
			}
			meta, err := a.Store.SetDraftCover(r.Context(), id, rev, cover)
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, meta)
			return nil
		})
	}
	versioned("GET /api/drafts/{id}/export", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
		artifact, err := a.DraftArtifact(r.Context(), id, rev, r.URL.Query().Get("format"))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": artifact.Filename}))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(artifact.Raw)
		return nil
	})
	versioned("POST /api/drafts/{id}/worldbook", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
		var req struct {
			Name         string `json:"name"`
			Indexes      []int  `json:"indexes"`
			Confirmation string `json:"confirmation"`
		}
		if !draftBody(w, r, &req) {
			return nil
		}
		result, err := a.DraftWorldbook(r.Context(), id, rev, req.Name, req.Indexes, req.Confirmation)
		writeWorldbookResult(w, result, err)
		return nil
	})
	versioned("POST /api/drafts/{id}/collect", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
		result, err := a.CollectDraft(r.Context(), id, rev)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": result.Character.ID, "name": result.Name, "duplicate": result.Duplicate})
		return nil
	})
	versioned("POST /api/drafts/{id}/transfer", func(w http.ResponseWriter, r *http.Request, id string, rev int64) error {
		artifact, err := a.DraftArtifact(r.Context(), id, rev, "")
		if err != nil {
			return err
		}
		session, err := a.Transfers.CreatePreview(artifact.Name, artifact.Filename, artifact.Raw)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusCreated, session)
		return nil
	})
}
