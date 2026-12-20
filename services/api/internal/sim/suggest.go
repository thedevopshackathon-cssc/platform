package sim

import "strings"

// closestWords returns the candidates that look like a mistyped word: a small edit distance, or the word is the start of the
// candidate. The best match comes first.
func closestWords(word string, candidates []string) []string {
	type scored struct {
		name  string
		score int
	}

	var found []scored

	for _, candidate := range candidates {
		distance := editDistance(strings.ToLower(word), candidate)
		limit := 2
		if len(candidate) <= 4 {
			limit = 1
		}

		switch {
		case distance <= limit:
			found = append(found, scored{candidate, distance})
		case len(word) >= 2 && strings.HasPrefix(candidate, strings.ToLower(word)):
			found = append(found, scored{candidate, limit + 1})
		}
	}

	// Step 2: the closest first, ties in the order the candidates were given.
	for outer := 1; outer < len(found); outer++ {
		for inner := outer; inner > 0 && found[inner].score < found[inner-1].score; inner-- {
			found[inner], found[inner-1] = found[inner-1], found[inner]
		}
	}

	names := make([]string, 0, len(found))
	for _, item := range found {
		names = append(names, item.name)
	}

	return names
}

// editDistance counts the single letter changes between two words, where swapping two neighbours counts as one change.
func editDistance(left string, right string) int {
	first, second := []rune(left), []rune(right)
	rows := make([][]int, len(first)+1)

	for row := range rows {
		rows[row] = make([]int, len(second)+1)
		rows[row][0] = row
	}

	for column := 0; column <= len(second); column++ {
		rows[0][column] = column
	}

	for row := 1; row <= len(first); row++ {
		for column := 1; column <= len(second); column++ {
			cost := 1
			if first[row-1] == second[column-1] {
				cost = 0
			}

			best := min(rows[row-1][column]+1, rows[row][column-1]+1, rows[row-1][column-1]+cost)
			if row > 1 && column > 1 && first[row-1] == second[column-2] && first[row-2] == second[column-1] {
				best = min(best, rows[row-2][column-2]+1)
			}

			rows[row][column] = best
		}
	}

	return rows[len(first)][len(second)]
}

// didYouMean writes the "Did you mean this?" block of a command line tool, or nothing when no word is close.
func didYouMean(word string, candidates []string) string {
	close := closestWords(word, candidates)
	if len(close) == 0 {
		return ""
	}

	return "\nDid you mean this?\n\t" + strings.Join(close, "\n\t") + "\n"
}
