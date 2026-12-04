package wiki

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"mem/system/2/core/semantic"
)

type Embedder = semantic.Embedder

type Pages map[string]Wiki

func (pages Pages) Get(ids []string) (GetResult, error) {
	for _, id := range ids {
		if err := ValidateID(id); err != nil {
			return GetResult{}, err
		}
	}
	result := GetResult{Wikis: make([]Wiki, 0)}
	if len(ids) == 0 {
		for id := range pages {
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
		if _, exists := pages[id]; !exists {
			result.MissingIDs = append(result.MissingIDs, id)
			continue
		}
		result.Wikis = append(result.Wikis, pages.Hydrate(id))
	}
	return result, nil
}

func (pages Pages) Apply(change Change, now time.Time) (Wiki, SaveResult, error) {
	page, err := ParseForSave(change.ID, change.Content)
	if err != nil {
		return Wiki{}, SaveResult{}, err
	}
	previous, exists := pages[page.ID]
	if exists && previous.Fingerprint != change.ExpectedFingerprint {
		return Wiki{}, SaveResult{}, fmt.Errorf("%w: %s; reload it before saving", ErrConflict, page.ID)
	}
	if !exists && change.ExpectedFingerprint != "" {
		return Wiki{}, SaveResult{}, fmt.Errorf("%w: %s no longer exists", ErrConflict, page.ID)
	}
	result := SaveResult{Created: !exists, Changed: true, ChangedSections: make([]string, 0), RemovedSections: make([]string, 0)}
	if exists && previous.Fingerprint == page.Fingerprint {
		result.Wiki = pages.Hydrate(page.ID)
		result.Changed = false
		return previous, result, nil
	}
	oldSections := make(map[string]string)
	for _, section := range previous.Sections {
		oldSections[section.ID] = section.Fingerprint
	}
	newSections := make(map[string]bool)
	for _, section := range page.Sections {
		newSections[section.ID] = true
		if oldSections[section.ID] != section.Fingerprint {
			result.ChangedSections = append(result.ChangedSections, section.ID)
		}
	}
	for _, section := range previous.Sections {
		if !newSections[section.ID] {
			result.RemovedSections = append(result.RemovedSections, section.ID)
		}
	}
	page.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	page.CreatedAt = previous.CreatedAt
	if !exists {
		page.CreatedAt = page.UpdatedAt
	}
	pages[page.ID] = page
	result.Wiki = pages.Hydrate(page.ID)
	return page, result, nil
}

func (pages Pages) Hydrate(id string) Wiki {
	page := pages[id]
	page.Links = append([]Link{}, page.Links...)
	page.Backlinks = make([]Backlink, 0)
	for i, link := range page.Links {
		_, page.Links[i].Exists = pages[link.WikiID]
	}
	sourceIDs := make([]string, 0, len(pages))
	for sourceID := range pages {
		sourceIDs = append(sourceIDs, sourceID)
	}
	sort.Strings(sourceIDs)
	for _, sourceID := range sourceIDs {
		if sourceID == id {
			continue
		}
		source := pages[sourceID]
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

func (pages Pages) SectionTexts() map[string]string {
	texts := make(map[string]string)
	for _, page := range pages {
		for _, section := range page.Sections {
			texts[section.Fingerprint] = page.Title + "\n" + section.Label + "\n" + strings.TrimSpace(searchText(section.Text))
		}
	}
	return texts
}
