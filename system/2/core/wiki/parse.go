// stuff for parsing MD. AI generated. im not dealing with that
package wiki

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

const topLabel = "(Top)"

var (
	definitionPattern = regexp.MustCompile(`(?m)^[ \t]{0,3}\[\^([^\]\n]+)\]:[ \t]*(.*)$`)
	citationPattern   = regexp.MustCompile(`\[\^([^\]\n]+)\]`)
	episodePattern    = regexp.MustCompile(`^episode:([A-Za-z0-9_-]+)(?:\s|$)`)
	linkPattern       = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)
)

type heading struct {
	label      string
	start, end int
}

func fingerprint(value string) string {
	hash := sha256.Sum256([]byte(value))
	return "sha256:" + hex.EncodeToString(hash[:])
}

// Parse interprets editable Markdown. Storage metadata and derived backlinks
// are deliberately outside its content fingerprint and searchable sections.
// AI generated no way id implement a MD parser by hand
func Parse(id, content string) (Wiki, error) {
	if err := ValidateID(id); err != nil {
		return Wiki{}, err
	}
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n")) + "\n"
	source := []byte(content)
	document := goldmark.DefaultParser().Parse(text.NewReader(source))
	title, ok := document.FirstChild().(*ast.Heading)
	if !ok || title.Level != 1 || !strings.HasPrefix(content, "# ") {
		return Wiki{}, errors.New("wiki content must begin with # Title followed by a lead; omit frontmatter")
	}
	titleText := strings.TrimSpace(string(title.Text(source)))
	if titleText == "" {
		return Wiki{}, errors.New("wiki title is required")
	}
	_, leadStart := headingBounds(title, source)
	headings := make([]heading, 0)
	seen := map[string]bool{strings.ToLower(topLabel): true}
	for node := title.NextSibling(); node != nil; node = node.NextSibling() {
		h, ok := node.(*ast.Heading)
		if !ok {
			continue
		}
		if h.Level == 1 {
			return Wiki{}, errors.New("a wiki has exactly one # title")
		}
		if h.Level != 2 {
			continue
		} // Nested headings remain part of their parent section.
		label := strings.TrimSpace(string(h.Text(source)))
		key := strings.ToLower(label)
		if label == "" || seen[key] {
			return Wiki{}, fmt.Errorf("section labels must be nonempty and unique: %q", label)
		}
		seen[key] = true
		start, end := headingBounds(h, source)
		headings = append(headings, heading{label: label, start: start, end: end})
	}
	for i, h := range headings {
		if !strings.EqualFold(h.label, "Backlinks") {
			continue
		}
		end := len(content)
		if i+1 < len(headings) {
			end = headings[i+1].start
		}
		return Parse(id, content[:h.start]+content[end:])
	}
	leadEnd := len(content)
	if len(headings) > 0 {
		leadEnd = headings[0].start
	}
	lead := strings.TrimSpace(sectionText(content[leadStart:leadEnd]))
	if lead == "" {
		return Wiki{}, errors.New("wiki lead is required before the first section")
	}
	page := Wiki{ID: id, Title: titleText, Content: content, Fingerprint: fingerprint(content), Sections: make([]Section, 0), EpisodeIDs: make([]string, 0), Links: make([]Link, 0), Backlinks: make([]Backlink, 0)}
	addSection := func(label, body string) {
		page.Sections = append(page.Sections, Section{ID: id + ":" + label, Label: label, Text: sectionText(body), Fingerprint: fingerprint(titleText + "\n" + label + "\n" + sectionText(body))})
	}
	addSection(topLabel, lead)
	for i, h := range headings {
		if strings.EqualFold(h.label, "References") {
			continue
		}
		end := len(content)
		if i+1 < len(headings) {
			end = headings[i+1].start
		}
		addSection(h.label, content[h.end:end])
	}
	episodes, definitions, err := citations(prose(source))
	if err != nil {
		return Wiki{}, err
	}
	page.EpisodeIDs = episodes
	for i := range page.Sections {
		section := &page.Sections[i]
		masked := prose([]byte(section.Text))
		for _, ref := range citationPattern.FindAllSubmatchIndex(masked, -1) {
			if escaped(masked, ref[0]) {
				continue
			}
			label := string(masked[ref[2]:ref[3]])
			if section.Citations == nil {
				section.Citations = make(map[string]string)
			}
			section.Citations[label] = strings.TrimSpace(definitions[strings.ToLower(strings.TrimSpace(label))])
		}
		for _, match := range linkPattern.FindAllSubmatchIndex(masked, -1) {
			if escaped(masked, match[0]) {
				continue
			}
			value := string(masked[match[2]:match[3]])
			target, label, hasLabel := strings.Cut(value, "|")
			base, fragment, _ := strings.Cut(strings.TrimSpace(target), "#")
			if base == "" {
				base = id
			}
			if err := ValidateID(base); err != nil {
				return Wiki{}, fmt.Errorf("invalid wiki link %q: %w", value, err)
			}
			if !hasLabel {
				label = target
			}
			page.Links = append(page.Links, Link{WikiID: base, Label: strings.TrimSpace(label), TargetSection: strings.TrimSpace(fragment), SourceSectionID: section.ID})
		}
	}
	return page, nil
}

// ParseForSave enforces the current authored format. Parse remains able to read
// older stored pages, so tightening the write contract does not hide evidence.
func ParseForSave(id, content string) (Wiki, error) {
	page, err := Parse(id, content)
	if err != nil {
		return Wiki{}, err
	}
	source := []byte(page.Content)
	document := goldmark.DefaultParser().Parse(text.NewReader(source))
	referencesEnd := -1
	for node := document.FirstChild(); node != nil; node = node.NextSibling() {
		h, ok := node.(*ast.Heading)
		if !ok || h.Level != 2 {
			continue
		}
		if referencesEnd >= 0 {
			return Wiki{}, errors.New("## References must be the final section; put content sections before it")
		}
		if strings.EqualFold(strings.TrimSpace(string(h.Text(source))), "References") {
			_, referencesEnd = headingBounds(h, source)
		}
	}
	if referencesEnd < 0 {
		return Wiki{}, errors.New("wiki requires a final ## References section; put inline citation definitions under that heading")
	}
	for _, match := range definitionPattern.FindAllIndex(prose(source), -1) {
		if match[0] < referencesEnd {
			return Wiki{}, errors.New("all footnote definitions must be under the final ## References heading")
		}
	}
	return page, nil
}

func headingBounds(h *ast.Heading, source []byte) (int, int) {
	first := h.Lines().At(0)
	last := h.Lines().At(h.Lines().Len() - 1)
	start := bytes.LastIndexByte(source[:first.Start], '\n') + 1
	end := lineEnd(source, last.Start)
	if !strings.HasPrefix(strings.TrimSpace(string(source[start:end])), "#") {
		end = lineEnd(source, end)
	} // Setext section.
	return start, end
}

func lineEnd(source []byte, start int) int {
	if offset := bytes.IndexByte(source[start:], '\n'); offset >= 0 {
		return start + offset + 1
	}
	return len(source)
}

// Mask code and HTML while retaining offsets and newlines for references/links.
func prose(source []byte) []byte {
	masked := append([]byte(nil), source...)
	clear := func(start, end int) {
		for i := start; i < end; i++ {
			if masked[i] != '\n' {
				masked[i] = ' '
			}
		}
	}
	document := goldmark.DefaultParser().Parse(text.NewReader(source))
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
			for i := 0; i < node.Lines().Len(); i++ {
				segment := node.Lines().At(i)
				clear(segment.Start, segment.Stop)
			}
			if block, ok := node.(*ast.HTMLBlock); ok && block.HasClosure() {
				clear(block.ClosureLine.Start, block.ClosureLine.Stop)
			}
			return ast.WalkSkipChildren, nil
		case *ast.CodeSpan:
			for child := n.FirstChild(); child != nil; child = child.NextSibling() {
				if t, ok := child.(*ast.Text); ok {
					clear(t.Segment.Start, t.Segment.Stop)
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.RawHTML:
			for i := 0; i < n.Segments.Len(); i++ {
				segment := n.Segments.At(i)
				clear(segment.Start, segment.Stop)
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return masked
}

func escaped(source []byte, offset int) bool {
	slashes := 0
	for i := offset - 1; i >= 0 && source[i] == '\\'; i-- {
		slashes++
	}
	return slashes%2 == 1
}

func citations(source []byte) ([]string, map[string]string, error) {
	definitions := make(map[string]string)
	for _, match := range definitionPattern.FindAllSubmatchIndex(source, -1) {
		label := strings.ToLower(strings.TrimSpace(string(source[match[2]:match[3]])))
		if _, exists := definitions[label]; exists {
			return nil, nil, fmt.Errorf("duplicate footnote definition: %s", label)
		}
		definitions[label] = string(source[match[4]:match[5]])
		for i := match[0]; i < match[1]; i++ {
			source[i] = ' '
		}
	}
	result := make([]string, 0)
	seen := make(map[string]bool)
	for _, match := range citationPattern.FindAllSubmatchIndex(source, -1) {
		if escaped(source, match[0]) {
			continue
		}
		label := strings.ToLower(strings.TrimSpace(string(source[match[2]:match[3]])))
		definition, exists := definitions[label]
		if !exists {
			return nil, nil, fmt.Errorf("missing footnote definition: %s", label)
		}
		if m := episodePattern.FindStringSubmatch(strings.TrimSpace(definition)); len(m) > 0 && !seen[m[1]] {
			result = append(result, m[1])
			seen[m[1]] = true
		}
	}
	return result, definitions, nil
}

// CanonicalEpisodeReferences expands validated citation prefixes in footnote
// definitions only. Prose, examples in code, and unrelated references stay intact.
func CanonicalEpisodeReferences(content string, resolved map[string]string) string {
	masked := prose([]byte(content))
	definitions := definitionPattern.FindAllSubmatchIndex(masked, -1)
	for i := len(definitions) - 1; i >= 0; i-- {
		definition := definitions[i]
		value := string(masked[definition[4]:definition[5]])
		trimmed := strings.TrimLeft(value, " \t")
		episode := episodePattern.FindStringSubmatchIndex(trimmed)
		if episode == nil {
			continue
		}
		ref := trimmed[episode[2]:episode[3]]
		id, ok := resolved[ref]
		if !ok || id == ref {
			continue
		}
		start := definition[4] + len(value) - len(trimmed) + episode[2]
		end := definition[4] + len(value) - len(trimmed) + episode[3]
		content = content[:start] + id + content[end:]
	}
	return content
}

func parseFile(source string) (Wiki, error) {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	if !strings.HasPrefix(source, "---\n") {
		return Wiki{}, errors.New("wiki file requires id frontmatter")
	}
	header, content, found := strings.Cut(source[4:], "\n---\n")
	if !found {
		return Wiki{}, errors.New("unclosed wiki frontmatter")
	}
	fields := make(map[string]string)
	for _, line := range strings.Split(header, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if _, duplicate := fields[key]; !ok || duplicate || value == "" {
			return Wiki{}, errors.New("invalid wiki frontmatter")
		}
		switch key {
		case "id":
		case "created_at", "updated_at":
			if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
				return Wiki{}, err
			}
		default:
			return Wiki{}, fmt.Errorf("unknown wiki frontmatter field %q", key)
		}
		fields[key] = value
	}
	page, err := Parse(fields["id"], content)
	page.CreatedAt, page.UpdatedAt = fields["created_at"], fields["updated_at"]
	return page, err
}

func encodeFile(page Wiki) string {
	header := "---\nid: " + page.ID
	if page.CreatedAt != "" {
		header += "\ncreated_at: " + page.CreatedAt
	}
	if page.UpdatedAt != "" {
		header += "\nupdated_at: " + page.UpdatedAt
	}
	return header + "\n---\n\n" + page.Content
}

// Footnote definitions are provenance, even on a page without a References heading.
func sectionText(body string) string {
	source := []byte(body)
	masked := prose(source)
	for _, match := range definitionPattern.FindAllIndex(masked, -1) {
		for i := match[0]; i < match[1]; i++ {
			source[i] = ' '
		}
	}
	return strings.TrimSpace(string(source))
}
