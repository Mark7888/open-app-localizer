package resolve

// SimilarityThreshold is how similar two values must be for a removed and
// an added key to be a "rename + change" candidate (SPEC §12.3).
const SimilarityThreshold = 0.9

// maxCompare bounds the edit distance work: longer values are only
// compared for equality.
const maxCompare = 2000

// Similarity is 1 minus the Levenshtein distance between a and b divided
// by the length of the longer one, counted in runes: 1 for equal strings,
// 0 for nothing in common.
func Similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	n := max(len(ra), len(rb))
	if len(ra) > maxCompare || len(rb) > maxCompare {
		return 0
	}
	return 1 - float64(distance(ra, rb))/float64(n)
}

// distance is the Levenshtein distance, with two rows of memory.
func distance(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
