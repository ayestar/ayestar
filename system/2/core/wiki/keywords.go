package wiki

import (
	"slices"
	"strings"
	"unicode"
)

type keyword struct {
	text  string
	words []string
}

func searchKeywords(input []string) []keyword {
	var keywords []keyword
	seen := make(map[string]bool)
	for _, literal := range input {
		literal = strings.TrimSpace(literal)
		key := strings.ToLower(literal)
		words := searchWords(literal)
		if len(words) > 0 && !seen[key] {
			keywords = append(keywords, keyword{text: literal, words: words})
			seen[key] = true
		}
	}
	return keywords
}

func scoreKeywords(id string, title []string, section Section, keywords []keyword) (int, []string) {
	if section.Label != topLabel {
		id, title = "", nil
	}
	label := searchWords(section.Label)
	body := searchWords(searchText(section.Text))
	var score int
	matched := []string{}
	for _, term := range keywords {
		titleCount := occurrences(title, term.words)
		if strings.EqualFold(id, term.text) {
			titleCount = max(titleCount, 1)
		}
		points := 5*titleCount + 3*occurrences(label, term.words) + occurrences(body, term.words)
		if points > 0 {
			score += points
			matched = append(matched, term.text)
		}
	}
	return score, matched
}

func searchWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_'
	})
}

func occurrences(words, phrase []string) int {
	count := 0
	for i := 0; i+len(phrase) <= len(words); i++ {
		if slices.Equal(words[i:i+len(phrase)], phrase) {
			count++
		}
	}
	return count
}

func searchText(text string) string {
	text = citationPattern.ReplaceAllString(text, " ")
	return linkPattern.ReplaceAllStringFunc(text, func(link string) string {
		target, label, found := strings.Cut(link[2:len(link)-2], "|")
		if found {
			return label
		}
		return target
	})
}
