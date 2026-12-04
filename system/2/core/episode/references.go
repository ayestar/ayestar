package episode

import (
	"fmt"
	"sort"
	"strings"
)

// id prefix length
const referencePrefixLength = 8

const PrefixLength = referencePrefixLength

// get prefix of episode id
func citationPrefix(id string) string { return id[:min(len(id), referencePrefixLength)] }

func Citation(id string, prefixShared bool) string {
	if prefixShared {
		return "episode:" + id
	}
	return "episode:" + citationPrefix(id)
}

// resolves requested potential episode ids
// returns (resolved ids, unresolved ids, error)
func ResolveIDs(requested []string, records []Episode) (map[string]string, []string, error) {
	if len(requested) == 0 {
		return nil, nil, nil
	}

	// list of official episode ids
	ids := make([]string, 0, len(records))

	// map holding if an id is official
	exact := make(map[string]bool, len(records))
	for _, record := range records {
		ids = append(ids, record.ID)
		exact[record.ID] = true
	}
	sort.Strings(ids)

	// map of refs and their resolved official ids
	resolved := make(map[string]string, len(requested))

	// lkst of unresolved refs
	missing := make([]string, 0)
	seen := make(map[string]bool, len(requested))
	for _, ref := range requested {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		if exact[ref] {
			resolved[ref] = ref
			continue
		}

		// if no exact match, find its closest neighbor
		if len(ref) >= referencePrefixLength {

			// find where this req id fits in official ids
			i := sort.SearchStrings(ids, ref)

			// if fits somewhere and it's a prefix of its neighbor
			if i < len(ids) && strings.HasPrefix(ids[i], ref) {

				// if it also matches its higher neighbor, its ambiguous (could be both)
				if i+1 < len(ids) && strings.HasPrefix(ids[i+1], ref) {
					return nil, nil, fmt.Errorf("ambiguous episode reference %q: matches %s and %s; retrieve the episodes with read_episodes and use their returned citations", ref, ids[i], ids[i+1])
				}
				resolved[ref] = ids[i]
				continue
			}
		}
		missing = append(missing, ref)
	}
	return resolved, missing, nil
}
