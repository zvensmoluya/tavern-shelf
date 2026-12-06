package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zvensmoluya/tavern-shelf/internal/card"
	"github.com/zvensmoluya/tavern-shelf/internal/connector"
	"github.com/zvensmoluya/tavern-shelf/internal/importer"
	"github.com/zvensmoluya/tavern-shelf/internal/library"
	"github.com/zvensmoluya/tavern-shelf/internal/manifest"
	"github.com/zvensmoluya/tavern-shelf/internal/paths"
	"github.com/zvensmoluya/tavern-shelf/internal/resource"
	"github.com/zvensmoluya/tavern-shelf/internal/scanner"
	"github.com/zvensmoluya/tavern-shelf/internal/store"
	"github.com/zvensmoluya/tavern-shelf/internal/transfer"
)

type App struct {
	Paths        paths.Paths
	Store        *store.Store
	Scanner      *scanner.Scanner
	Importer     *importer.Importer
	Transfers    *transfer.Server
	Connector    *connector.Service
	logger       *slog.Logger
	inboxMu      sync.Mutex
	runCtx       context.Context
	cancel       context.CancelFunc
	workWG       sync.WaitGroup
	stableFor    time.Duration
	onLibraryHit func()
	editMu       sync.Mutex
	scanMu       sync.RWMutex
	oneShotScan  OneShotScanStatus
}

type Options struct {
	// TransferBindHost limits the QR listener to one address. Empty serves the LAN.
	TransferBindHost string
	DataDir          string
	ScanInterval     time.Duration
	StableFor        time.Duration
	RetryAfter       time.Duration
	Logger           *slog.Logger
	OnLibraryHit     func()
}

func Open(options Options) (*App, error) {
	if options.Logger == nil {
		options.Logger = slog.Default()
	}
	p, err := paths.New(options.DataDir)
	if err != nil {
		return nil, err
	}
	if err := p.Ensure(); err != nil {
		return nil, err
	}
	s, err := store.Open(p.Database)
	if err != nil {
		return nil, err
	}
	inboxes, err := s.InboxDirectories(context.Background())
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	if len(inboxes) == 0 {
		inboxes = []string{p.Inbox}
		if err := s.ReplaceInboxDirectories(context.Background(), inboxes); err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	if options.StableFor <= 0 {
		options.StableFor = 2 * time.Second
	}
	imp := importer.New(p, s)
	scan := scanner.New(scanner.Config{
		Inboxes: inboxes, ManagedInbox: p.Inbox, Interval: options.ScanInterval, StableFor: options.StableFor,
		RetryAfter: options.RetryAfter, Import: imp, Logger: options.Logger,
		OnLibraryHit: options.OnLibraryHit,
	})
	runCtx, cancel := context.WithCancel(context.Background())
	result := &App{
		Paths: p, Store: s, Scanner: scan, Importer: imp, logger: options.Logger,
		runCtx: runCtx, cancel: cancel, stableFor: options.StableFor, onLibraryHit: options.OnLibraryHit,
	}
	result.Transfers = transfer.NewServer(options.TransferBindHost, result.resolveTransferSource)
	result.Connector, err = connector.Open(filepath.Join(p.AppData, "connector.json"))
	if err != nil {
		cancel()
		_ = s.Close()
		return nil, err
	}
	if err := result.backfillManifests(context.Background()); err != nil {
		cancel()
		_ = s.Close()
		return nil, err
	}
	return result, nil
}

func (a *App) Close() error {
	a.cancel()
	a.workWG.Wait()
	transferErr := a.Transfers.Close()
	storeErr := a.Store.Close()
	if transferErr != nil {
		return transferErr
	}
	return storeErr
}

func (a *App) Inboxes() []string { return a.Scanner.Inboxes() }

func (a *App) InboxMode(directory string) string {
	if samePath(directory, a.Paths.Inbox) {
		return "move"
	}
	return "copy"
}

func (a *App) AddInbox(ctx context.Context, directory string) error {
	a.inboxMu.Lock()
	defer a.inboxMu.Unlock()
	directory, err := a.validateInbox(directory)
	if err != nil {
		return err
	}
	directories := a.Inboxes()
	for _, existing := range directories {
		if samePath(existing, directory) {
			return nil
		}
	}
	directories = append(directories, directory)
	if err := a.Store.ReplaceInboxDirectories(ctx, directories); err != nil {
		return err
	}
	a.Scanner.SetInboxes(directories)
	return nil
}

func (a *App) RemoveInbox(ctx context.Context, directory string) error {
	a.inboxMu.Lock()
	defer a.inboxMu.Unlock()
	directory, err := filepath.Abs(strings.TrimSpace(directory))
	if err != nil {
		return fmt.Errorf("resolve Inbox directory: %w", err)
	}
	directories := a.Inboxes()
	if len(directories) <= 1 {
		return errors.New("at least one Inbox directory is required")
	}
	next := make([]string, 0, len(directories)-1)
	found := false
	for _, existing := range directories {
		if samePath(existing, directory) {
			found = true
			continue
		}
		next = append(next, existing)
	}
	if !found {
		return errors.New("Inbox directory is not configured")
	}
	if err := a.Store.ReplaceInboxDirectories(ctx, next); err != nil {
		return err
	}
	a.Scanner.SetInboxes(next)
	return nil
}

func (a *App) HasInbox(directory string) bool {
	abs, err := filepath.Abs(strings.TrimSpace(directory))
	if err != nil {
		return false
	}
	for _, existing := range a.Inboxes() {
		if samePath(existing, abs) {
			return true
		}
	}
	return false
}

func (a *App) validateInbox(directory string) (string, error) {
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return "", errors.New("Inbox directory is required")
	}
	abs, err := filepath.Abs(directory)
	if err != nil {
		return "", fmt.Errorf("resolve Inbox directory: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("inspect Inbox directory: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("Inbox path must be a directory")
	}
	if samePath(abs, a.Paths.Root) || isSameOrWithin(a.Paths.Library, abs) || isSameOrWithin(a.Paths.AppData, abs) || isSameOrWithin(a.Paths.Trash, abs) {
		return "", errors.New("managed Library, AppData, and Trash paths cannot be used as Inbox directories")
	}
	return filepath.Clean(abs), nil
}

func (a *App) List(ctx context.Context) ([]library.Character, error) {
	characters, err := a.Store.List(ctx)
	if err != nil {
		return nil, err
	}
	organizations, err := a.Store.CharacterOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	for index := range characters {
		organization := organizations[characters[index].ID]
		characters[index].Favorite = organization.Favorite
		characters[index].Note = organization.Note
		characters[index].CollectionIDs = organization.CollectionIDs
		if characters[index].CollectionIDs == nil {
			characters[index].CollectionIDs = []string{}
		}
		enrich(&characters[index])
	}
	return characters, nil
}

func (a *App) Get(ctx context.Context, id string) (library.Character, error) {
	character, err := a.Store.Get(ctx, id)
	if err != nil {
		return library.Character{}, err
	}
	organization, err := a.Store.CharacterOrganization(ctx, id)
	if err != nil {
		return library.Character{}, err
	}
	character.Favorite = organization.Favorite
	character.Note = organization.Note
	character.CollectionIDs = organization.CollectionIDs
	enrich(&character)
	return character, nil
}

func (a *App) ListResources(ctx context.Context, kind string) ([]library.Resource, error) {
	resources, err := a.Store.ListResources(ctx, kind)
	if err != nil {
		return nil, err
	}
	for index := range resources {
		enrichResource(&resources[index])
	}
	return resources, nil
}

func (a *App) GetResource(ctx context.Context, id string) (library.Resource, error) {
	item, err := a.Store.GetResource(ctx, id)
	if err != nil {
		return library.Resource{}, err
	}
	if item.Kind == library.ResourcePreset && (item.Preset == nil || item.Preset.SchemaVersion < manifest.PresetSchemaVersion) {
		parsed, err := resource.RebuildPreset(a.Paths.Library, item.SourceRelPath, item.SourceHash, item.Name)
		if err != nil {
			return library.Resource{}, err
		}
		item.Preset, item.Description = parsed.Preset, parsed.Description
		if err := a.Store.UpdatePreset(ctx, item); err != nil {
			return library.Resource{}, err
		}
	}
	enrichResource(&item)
	return item, nil
}

func (a *App) SourcePath(ctx context.Context, id string) (library.Character, string, error) {
	character, err := a.Store.Get(ctx, id)
	if err != nil {
		return library.Character{}, "", err
	}
	path := filepath.Join(a.Paths.Library, character.SourceRelPath)
	if !isWithin(a.Paths.Library, path) {
		return library.Character{}, "", errors.New("stored source path escapes the managed Library")
	}
	return character, path, nil
}

func (a *App) ResourceSourcePath(ctx context.Context, id string) (library.Resource, string, error) {
	resource, err := a.Store.GetResource(ctx, id)
	if err != nil {
		return library.Resource{}, "", err
	}
	path := filepath.Join(a.Paths.Library, resource.SourceRelPath)
	if !isWithin(a.Paths.Library, path) {
		return library.Resource{}, "", errors.New("stored resource source path escapes the managed Library")
	}
	return resource, path, nil
}

func (a *App) resolveTransferSource(ctx context.Context, kind, id string) (transfer.Source, error) {
	switch kind {
	case "character":
		character, path, err := a.PlayablePath(ctx, id)
		if err != nil {
			return transfer.Source{}, err
		}
		source := transfer.Source{
			Kind: kind, ID: character.ID, Name: character.Name, Filename: character.SourceFilename,
			Path: path, Size: character.SourceSize, SHA256: character.SourceHash,
		}
		return source, nil
	case library.ResourceWorldbook, library.ResourcePreset:
		resource, path, err := a.ResourceSourcePath(ctx, id)
		if err != nil {
			return transfer.Source{}, err
		}
		if resource.Kind != kind {
			return transfer.Source{}, store.ErrNotFound
		}
		return transfer.Source{
			Kind: resource.Kind, ID: resource.ID, Name: resource.Name, Subtype: resource.Subtype,
			Filename: resource.SourceFilename, Path: path, Size: resource.SourceSize, SHA256: resource.SourceHash,
		}, nil
	default:
		return transfer.Source{}, errors.New("unsupported transfer resource kind")
	}
}

// Delete moves a character's managed source to Shelf's Trash before removing
// its database row. Nothing outside the managed Library can be touched.
func (a *App) Delete(ctx context.Context, id string) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	character, source, err := a.SourcePath(ctx, id)
	if err != nil {
		return err
	}
	managedDir := filepath.Dir(source)
	if filepath.Base(managedDir) != character.ID || !isWithin(a.Paths.Library, managedDir) {
		return errors.New("refusing to delete an unexpected managed source path")
	}
	trashDir := filepath.Join(a.Paths.Trash, fmt.Sprintf("%s-%d", character.ID, time.Now().UnixNano()))
	if err := os.Rename(managedDir, trashDir); err != nil {
		return fmt.Errorf("move character to Shelf Trash: %w", err)
	}
	metadata := trashMetadata{GroupID: character.GroupID, GroupReason: character.GroupReason, ImportedAt: character.ImportedAt, Kind: "character", Name: character.Name, SourceFilename: character.SourceFilename, DeletedAt: time.Now().UTC()}
	if character.Personal != nil {
		metadata.Edits = &character.Personal.Edits
	}
	if err := writeTrashMetadata(trashDir, metadata); err != nil {
		_ = os.Rename(trashDir, managedDir)
		return err
	}
	if err := a.Store.Delete(ctx, id); err != nil {
		_ = os.Remove(filepath.Join(trashDir, trashMetadataFilename))
		if restoreErr := os.Rename(trashDir, managedDir); restoreErr != nil {
			return fmt.Errorf("delete database row: %v; restore source: %w", err, restoreErr)
		}
		return err
	}
	return nil
}

func (a *App) DeleteResource(ctx context.Context, id string) error {
	resource, source, err := a.ResourceSourcePath(ctx, id)
	if err != nil {
		return err
	}
	managedDir := filepath.Dir(source)
	if filepath.Base(managedDir) != resource.ID || !isWithin(a.Paths.Library, managedDir) {
		return errors.New("refusing to delete an unexpected managed resource path")
	}
	trashDir := filepath.Join(a.Paths.Trash, fmt.Sprintf("%s-%d", resource.ID, time.Now().UnixNano()))
	if err := os.Rename(managedDir, trashDir); err != nil {
		return fmt.Errorf("move resource to Shelf Trash: %w", err)
	}
	metadata := trashMetadata{Origins: resource.Origins, ImportedAt: resource.ImportedAt, Kind: resource.Kind, Name: resource.Name, SourceFilename: resource.SourceFilename, DeletedAt: time.Now().UTC()}
	if err := writeTrashMetadata(trashDir, metadata); err != nil {
		_ = os.Rename(trashDir, managedDir)
		return err
	}
	if err := a.Store.DeleteResource(ctx, id); err != nil {
		_ = os.Remove(filepath.Join(trashDir, trashMetadataFilename))
		if restoreErr := os.Rename(trashDir, managedDir); restoreErr != nil {
			return fmt.Errorf("delete resource database row: %v; restore source: %w", err, restoreErr)
		}
		return err
	}
	return nil
}

func enrich(character *library.Character) {
	character.SourceURL = "/api/characters/" + character.ID + "/source"
	if character.SourceIsImage {
		character.AvatarURL = character.SourceURL
	}
}

func enrichResource(resource *library.Resource) {
	resource.SourceURL = "/api/resources/" + resource.ID + "/source"
}

func (a *App) backfillManifests(ctx context.Context) error {
	characters, err := a.Store.List(ctx)
	if err != nil {
		return fmt.Errorf("list characters for content manifest migration: %w", err)
	}
	for _, character := range characters {
		if revision := character.Personal; revision != nil && revision.Manifest.Empty() {
			if err := a.SavePersonal(ctx, character.ID, revision.Hash, revision.Edits); err != nil {
				return fmt.Errorf("rebuild personal manifest: %w", err)
			}
		}
		if !character.Manifest.Empty() && character.GroupID != "" {
			continue
		}
		path := filepath.Join(a.Paths.Library, character.SourceRelPath)
		if !isWithin(a.Paths.Library, path) {
			a.logger.Warn("skip manifest migration for unsafe source path", "character", character.ID)
			continue
		}
		parsed, err := card.ParseFileWithName(path, character.SourceFilename)
		if err != nil {
			a.logger.Warn("could not rebuild character content manifest", "character", character.ID, "error", err)
			continue
		}
		character.CoverHash = parsed.CoverHash
		character.ContentHash, character.IdentityKey = parsed.ContentHash, parsed.IdentityKey
		if err := a.Store.RebuildIdentity(ctx, character); err != nil {
			return fmt.Errorf("rebuild character identity: %w", err)
		}
		if err := a.Store.UpdateParsed(ctx, library.Character{
			ID: character.ID, Name: parsed.Name, Creator: parsed.Creator,
			Spec: parsed.Spec, SpecVersion: parsed.SpecVersion, Tags: parsed.Tags,
			HasWorldbook: parsed.HasWorldbook, HasRegex: parsed.HasRegex,
			HasExtensions: parsed.HasExtensions, HasInteractive: parsed.HasInteractive,
			SourceFormat: parsed.SourceFormat, SourceIsImage: parsed.SourceIsImage,
			Manifest: parsed.Manifest,
		}); err != nil {
			return fmt.Errorf("save rebuilt content manifest for %q: %w", character.ID, err)
		}
	}
	return nil
}

func isWithin(parent, child string) bool {
	return paths.IsWithin(parent, child)
}

func isSameOrWithin(parent, child string) bool {
	return paths.IsSameOrWithin(parent, child)
}

func samePath(left, right string) bool {
	return paths.Same(left, right)
}
