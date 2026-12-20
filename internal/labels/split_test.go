package labels

import (
	"slices"
	"testing"
)

//go:fix inline
func TestCostRange(t *testing.T) {
	for _, tc := range []struct {
		r    string
		cost *int
		want bool
	}{
		{"2", new(2), true},
		{"2", new(3), false},
		{"7+", new(9), true},
		{"7+", nil, false},
		{"1-2", new(2), true},
		{"1-2", new(3), false},
		{"X/0", nil, true},
		{"X/0", new(0), true},
		{"X/0", new(1), false},
	} {
		match, ok := costRange(tc.r)
		if !ok || match(tc.cost) != tc.want {
			t.Errorf(
				"costRange(%q) of %v = %v, want %v",
				tc.r,
				tc.cost,
				ok && match(tc.cost),
				tc.want,
			)
		}
	}
	if _, ok := costRange("A-D"); ok {
		t.Error("A-D is a cost range")
	}
}

func TestSplit(t *testing.T) {
	cards := []Card{
		{Name: "Apprentice", Type: "Minion", Cost: new(2), Copies: 40},
		{Name: "Brute", Type: "Minion", Cost: new(2), Copies: 40},
		{Name: "Knight", Type: "Minion", Cost: new(2), Copies: 40},
		{Name: "Sage", Type: "Minion", Cost: new(2), Copies: 40},
		{Name: "Wolf", Type: "Minion", Cost: new(3), Copies: 10},
		{Name: "Blink", Type: "Magic", Cost: new(2), Copies: 90},
	}
	cfg := &Config{MaxCopies: 100, Labels: []Label{
		{Name: "Minions", Type: "Minion", Ranges: []string{"2", "3"}},
		{Name: "Sites", Ranges: []string{"A-M", "N-Z"}},
	}}
	parts := cfg.Split(cards)
	if want := []string{"2 A-J", "2 K-Z", "3"}; !slices.Equal(cfg.Labels[0].Ranges, want) {
		t.Errorf("Minions ranges = %q, want %q", cfg.Labels[0].Ranges, want)
	}
	if want := []string{"A-M", "N-Z"}; !slices.Equal(cfg.Labels[1].Ranges, want) {
		t.Errorf("a label with no type changed: %q", cfg.Labels[1].Ranges)
	}
	want := []Part{
		{Name: "Minions", Range: "2 A-J", Copies: 80},
		{Name: "Minions", Range: "2 K-Z", Copies: 80},
		{Name: "Minions", Range: "3", Copies: 10},
	}
	if !slices.Equal(parts, want) {
		t.Errorf("parts = %+v, want %+v", parts, want)
	}
}

func TestSplitThreeParts(t *testing.T) {
	var cards []Card
	for _, name := range []string{"Ant", "Bee", "Cat", "Dog", "Eel", "Fox"} {
		cards = append(cards, Card{Name: name, Type: "Minion", Cost: new(1), Copies: 50})
	}
	got := splitRange("1", cards, 100)
	var ranges []string
	for _, p := range got {
		ranges = append(ranges, p.Range)
	}
	if want := []string{"1 A-B", "1 C-D", "1 E-Z"}; !slices.Equal(ranges, want) {
		t.Errorf("ranges = %q, want %q", ranges, want)
	}
}

func TestFirstLetter(t *testing.T) {
	for name, want := range map[string]rune{"13 Treasures": 'A', "élan": 'A', "wolf": 'W', "'Ard": 'A'} {
		if got := firstLetter(name); got != want {
			t.Errorf("firstLetter(%q) = %c, want %c", name, got, want)
		}
	}
}
