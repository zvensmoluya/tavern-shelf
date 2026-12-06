package library

import (
	"time"

	"github.com/zvensmoluya/tavern-shelf/internal/manifest"
)

const (
	ResourceWorldbook = "worldbook"
	ResourcePreset    = "preset"
)

type WorldbookOrigin struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
}
type WorldbookOrigins map[string]WorldbookOrigin

type Resource struct {
	Origins        WorldbookOrigins        `json:"origins,omitempty"`
	ID             string                  `json:"id"`
	SourceHash     string                  `json:"sourceHash"`
	Kind           string                  `json:"kind"`
	Subtype        string                  `json:"subtype,omitempty"`
	Name           string                  `json:"name"`
	Description    string                  `json:"description,omitempty"`
	SourceFilename string                  `json:"sourceFilename"`
	SourceRelPath  string                  `json:"-"`
	SourceSize     int64                   `json:"sourceSize"`
	ImportedAt     time.Time               `json:"importedAt"`
	SourceURL      string                  `json:"sourceUrl"`
	Worldbook      *manifest.CharacterBook `json:"worldbook,omitempty"`
	Preset         *manifest.Preset        `json:"preset,omitempty"`
}
