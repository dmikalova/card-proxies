package labels

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Card is a card of the collection that a label holds.
type Card struct {
	Name   string
	Type   string
	Cost   *int
	Copies int
}

// Part is one range of a label after the split, with its copies.
type Part struct {
	Name   string
	Range  string
	Copies int
}

// Split replaces each cost range of a label with a type that holds more than
// max_copies copies with ranges by the first letter of the card name, such
// as "2 A-H" and "2 I-Z". The parts hold about the same number of copies.
// It gives every range of the labels with a type, with its copies.
func (c *Config) Split(cards []Card) []Part {
	var parts []Part
	for i := range c.Labels {
		l := &c.Labels[i]
		if l.Type == "" {
			continue
		}
		var ranges []string
		for _, r := range l.Ranges {
			match, ok := costRange(r)
			if !ok {
				ranges = append(ranges, r)
				parts = append(parts, Part{Name: l.Name, Range: r})
				continue
			}
			var in []Card
			for _, card := range cards {
				if strings.EqualFold(card.Type, l.Type) && match(card.Cost) {
					in = append(in, card)
				}
			}
			for _, p := range splitRange(r, in, c.MaxCopies) {
				ranges = append(ranges, p.Range)
				parts = append(parts, Part{Name: l.Name, Range: p.Range, Copies: p.Copies})
			}
		}
		l.Ranges = ranges
	}
	return parts
}

// costRange gives the costs that a range such as "2", "7+", "1-2" or "X/0"
// holds. X/0 holds the X costs and cost 0. A range of letters is not a cost
// range.
func costRange(r string) (func(*int) bool, bool) {
	if r == "X/0" {
		return func(c *int) bool { return c == nil || *c == 0 }, true
	}
	if n, ok := strings.CutSuffix(r, "+"); ok {
		low, err := strconv.Atoi(n)
		return func(c *int) bool { return c != nil && *c >= low }, err == nil
	}
	lo, hi, found := strings.Cut(r, "-")
	if !found {
		hi = lo
	}
	low, err1 := strconv.Atoi(lo)
	high, err2 := strconv.Atoi(hi)
	if err1 != nil || err2 != nil {
		return nil, false
	}
	return func(c *int) bool { return c != nil && *c >= low && *c <= high }, true
}

// splitRange splits the cards of a range into the fewest parts of at most
// maxCopies copies each, by the first letter of the name, with the most even
// parts. A part covers every letter up to the next part, so that a new card
// has a box.
func splitRange(r string, cards []Card, maxCopies int) []Part {
	byLetter := map[rune]int{}
	total := 0
	for _, c := range cards {
		byLetter[firstLetter(c.Name)] += c.Copies
		total += c.Copies
	}
	var letters []rune
	for l := 'A'; l <= 'Z'; l++ {
		if byLetter[l] > 0 {
			letters = append(letters, l)
		}
	}
	k := 1
	if maxCopies > 0 {
		k = max(1, int(math.Ceil(float64(total)/float64(maxCopies))))
	}
	k = min(k, max(1, len(letters)))
	if k == 1 {
		return []Part{{Range: r, Copies: total}}
	}
	starts := evenStarts(letters, byLetter, k)
	parts := make([]Part, k)
	for i, s := range starts {
		from, to := letters[s], 'Z'
		if i == 0 {
			from = 'A'
		}
		end := len(letters)
		if i+1 < k {
			end = starts[i+1]
			to = letters[end] - 1
		}
		n := 0
		for _, l := range letters[s:end] {
			n += byLetter[l]
		}
		text := fmt.Sprintf("%s %c-%c", r, from, to)
		if from == to {
			text = fmt.Sprintf("%s %c", r, from)
		}
		parts[i] = Part{Range: text, Copies: n}
	}
	return parts
}

// evenStarts gives the index of the first letter of each of k parts, so that
// the largest part is as small as it can be.
func evenStarts(letters []rune, byLetter map[rune]int, k int) []int {
	n := len(letters)
	sum := make([]int, n+1)
	for i, l := range letters {
		sum[i+1] = sum[i] + byLetter[l]
	}
	// best[j][i] is the smallest largest part of the first i letters in j
	// parts, and cut[j][i] is where its last part starts.
	best := make([][]int, k+1)
	cut := make([][]int, k+1)
	for j := range best {
		best[j] = make([]int, n+1)
		cut[j] = make([]int, n+1)
		for i := range best[j] {
			best[j][i] = math.MaxInt
		}
	}
	best[0][0] = 0
	for j := 1; j <= k; j++ {
		for i := j; i <= n; i++ {
			for s := j - 1; s < i; s++ {
				if best[j-1][s] == math.MaxInt {
					continue
				}
				if v := max(best[j-1][s], sum[i]-sum[s]); v < best[j][i] {
					best[j][i], cut[j][i] = v, s
				}
			}
		}
	}
	starts := make([]int, k)
	for j, i := k, n; j > 0; j-- {
		starts[j-1] = cut[j][i]
		i = cut[j][i]
	}
	return starts
}

// firstLetter is the first letter of the name, upper case. A name that starts
// with a digit, such as "13 Treasures of Britain", sorts with A.
func firstLetter(name string) rune {
	for _, r := range name {
		if unicode.IsLetter(r) {
			r = unicode.ToUpper(r)
			if r >= 'A' && r <= 'Z' {
				return r
			}
			return 'A'
		}
		if unicode.IsDigit(r) {
			return 'A'
		}
	}
	return 'A'
}
