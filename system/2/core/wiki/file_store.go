package wiki

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mem/system/2/core/internal/storefile"
	"mem/system/2/core/semantic"
)

type FileStore struct {
	Directory  string
	Embeddings Embedder
	Vectors    semantic.VectorStore
}
type storedWiki struct {
	page Wiki
	path string
}

// lock a file. unlocker returned
func (s *FileStore) lock(ctx context.Context, name string, write bool) (func(), error) {
	return storefile.Lock(ctx, s.Directory, name, write)
}

// load wikis (.wiki) files
func (s *FileStore) load(ctx context.Context) (map[string]storedWiki, error) {
	entries, err := os.ReadDir(s.Directory)
	if err != nil {
		return nil, err
	}
	result := make(map[string]storedWiki)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".wiki") {
			continue
		}
		path := filepath.Join(s.Directory, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		page, err := parseFile(string(data))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		if page.UpdatedAt == "" {
			info, err := entry.Info()
			if err != nil {
				return nil, err
			}
			page.UpdatedAt = info.ModTime().UTC().Format(time.RFC3339Nano)
		}
		if _, exists := result[page.ID]; exists {
			return nil, fmt.Errorf("duplicate wiki ID: %s", page.ID)
		}
		result[page.ID] = storedWiki{page: page, path: path}
	}
	return result, nil
}

func hydrate(index map[string]storedWiki, id string) Wiki {
	page := index[id].page
	page.Links = append([]Link{}, page.Links...)
	page.Backlinks = make([]Backlink, 0)
	for i, link := range page.Links {
		_, page.Links[i].Exists = index[link.WikiID]
	}
	sourceIDs := make([]string, 0, len(index))
	for sourceID := range index {
		sourceIDs = append(sourceIDs, sourceID)
	}
	sort.Strings(sourceIDs)
	for _, sourceID := range sourceIDs {
		if sourceID == id {
			continue
		}
		source := index[sourceID].page
		sections := make([]string, 0)
		seen := make(map[string]bool)
		for _, link := range source.Links {
			if link.WikiID == id && !seen[link.SourceSectionID] {
				sections = append(sections, link.SourceSectionID)
				seen[link.SourceSectionID] = true
			}
		}
		if len(sections) > 0 {
			page.Backlinks = append(page.Backlinks, Backlink{WikiID: source.ID, Title: source.Title, SectionIDs: sections})
		}
	}
	return page
}

// unlock and load wikis
func (s *FileStore) snapshot(ctx context.Context) (map[string]storedWiki, error) {
	unlock, err := s.lock(ctx, ".lock", false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return s.load(ctx)
}

func (s *FileStore) Get(ctx context.Context, ids []string) (GetResult, error) {
	for _, id := range ids {
		if err := ValidateID(id); err != nil {
			return GetResult{}, err
		}
	}
	index, err := s.snapshot(ctx)
	if err != nil {
		return GetResult{}, err
	}
	result := GetResult{Wikis: make([]Wiki, 0)}
	if len(ids) == 0 {
		for id := range index {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	}
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, exists := index[id]; !exists {
			result.MissingIDs = append(result.MissingIDs, id)
			continue
		}
		result.Wikis = append(result.Wikis, hydrate(index, id))
	}
	return result, nil
}

func (s *FileStore) Save(ctx context.Context, change Change) (SaveResult, error) {
	result, err := s.save(ctx, change)
	if err == nil && result.Changed {
		s.WarmSearch(ctx)
	}
	return result, err
}

func (s *FileStore) save(ctx context.Context, change Change) (SaveResult, error) {
	page, err := ParseForSave(change.ID, change.Content)
	if err != nil {
		return SaveResult{}, err
	}
	unlock, err := s.lock(ctx, ".lock", true)
	if err != nil {
		return SaveResult{}, err
	}
	defer unlock()
	index, err := s.load(ctx)
	if err != nil {
		return SaveResult{}, err
	}
	previous, exists := index[page.ID]
	if exists && previous.page.Fingerprint != change.ExpectedFingerprint {
		return SaveResult{}, fmt.Errorf("%w: %s; reload it before saving", ErrConflict, page.ID)
	}
	if !exists && change.ExpectedFingerprint != "" {
		return SaveResult{}, fmt.Errorf("%w: %s no longer exists", ErrConflict, page.ID)
	}
	result := SaveResult{Created: !exists, Changed: true, ChangedSections: make([]string, 0), RemovedSections: make([]string, 0)}
	if exists && previous.page.Fingerprint == page.Fingerprint {
		result.Wiki = hydrate(index, page.ID)
		result.Changed = false
		return result, nil
	}
	oldSections := make(map[string]string)
	for _, section := range previous.page.Sections {
		oldSections[section.ID] = section.Fingerprint
	}
	newSections := make(map[string]bool)
	for _, section := range page.Sections {
		newSections[section.ID] = true
		if oldSections[section.ID] != section.Fingerprint {
			result.ChangedSections = append(result.ChangedSections, section.ID)
		}
	}
	for _, section := range previous.page.Sections {
		if !newSections[section.ID] {
			result.RemovedSections = append(result.RemovedSections, section.ID)
		}
	}
	page.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	page.CreatedAt = previous.page.CreatedAt
	if !exists {
		page.CreatedAt = page.UpdatedAt
	}
	path := previous.path
	if !exists {
		path = filepath.Join(s.Directory, page.ID+".wiki")
		if _, err := os.Stat(path); err == nil {
			return SaveResult{}, fmt.Errorf("%w: filename belongs to a different wiki ID", ErrConflict)
		} else if !errors.Is(err, os.ErrNotExist) {
			return SaveResult{}, err
		}
	}
	index[page.ID] = storedWiki{page: page, path: path}
	result.Wiki = hydrate(index, page.ID)
	if err := storefile.WriteAtomic(ctx, path, []byte(encodeFile(page))); err != nil {
		return SaveResult{}, err
	}
	return result, nil
}
