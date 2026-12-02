package semantic

import "sort"

const MinimumSimilarity = 0.30
const RankWeight = 1.1
const rankFusionConstant = 60

// AddRanks adds a reciprocal-rank contribution for each qualifying match.
func AddRanks[T any](matches []T, weight float64, score func(T) float64, add func(*T, float64)) {
	sort.Slice(matches, func(i, j int) bool { return score(matches[i]) > score(matches[j]) })
	rank := 1
	for i := range matches {
		current := score(matches[i])
		if current == 0 {
			break
		}
		if i > 0 && current != score(matches[i-1]) {
			rank = i + 1
		}
		add(&matches[i], weight/float64(rankFusionConstant+rank))
	}
}

func Cosine(a, b []float32) float64 {
	var product float64
	for i, value := range a {
		product += float64(value) * float64(b[i])
	}
	return min(1, max(-1, product))
}
