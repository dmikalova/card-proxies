package labels

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/card-proxies/internal/ptouch"
)

func testConfig() *Config {
	return &Config{
		Tape: 12,
		Labels: []Label{
			{Name: "Avatars", Color: "Black", Ink: "white"},
			{Name: "Magics", Ranges: []string{"X/0", "7+"}, Color: "purple"},
			{Name: "Sites", Ranges: []string{"A-D"}},
		},
	}
}

func TestByTape(t *testing.T) {
	cfg := testConfig()
	cfg.Labels = append(cfg.Labels, Label{Name: "Auras", Ranges: []string{"3"}, Color: "purple"})
	job, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, part := range job.ByTape() {
		names := part.Tags[0].Tape() + ":"
		for i, tag := range part.Tags {
			names += " " + tag.String()
			if part.Images[i] == nil {
				t.Errorf("%s has no image", tag)
			}
		}
		got = append(got, names)
	}
	want := []string{
		"black tape with white ink: Avatars",
		"purple tape: Magics - X/0 Magics - 7+ Auras - 3",
		"white tape: Sites - A-D",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ByTape = %q, want %q", got, want)
	}
}

func TestLoadColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "labels.toml")
	if err := os.WriteFile(
		path,
		[]byte("tape = 12\n[[label]]\nname = \"Sites\"\ncolor = \"plaid\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("plaid tape: no error")
	}
}

func TestTags(t *testing.T) {
	var got []string
	for _, tag := range testConfig().Tags() {
		got = append(got, tag.String()+" "+tag.File())
	}
	want := []string{
		"Avatars avatars.png",
		"Magics - X/0 magics-x-0.png",
		"Magics - 7+ magics-7-plus.png",
		"Sites - A-D sites-a-d.png",
	}
	if !slices.Equal(got, want) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

func TestSample(t *testing.T) {
	cfg := &Config{Labels: []Label{
		{Name: "Avatars"},
		{Name: "Minions", Ranges: []string{"0-1", "2"}},
		{Name: "Magics", Ranges: []string{"X/0", "1"}},
		{Name: "Auras", Ranges: []string{"1-2"}},
		{Name: "Artifacts", Ranges: []string{"0-1"}},
		{Name: "Sites", Ranges: []string{"A-D", "E-L"}},
	}}
	var got []string
	for _, tag := range Sample(cfg.Tags(), 3) {
		got = append(got, tag.String())
	}
	want := []string{"Avatars", "Magics - X/0", "Sites - A-D"}
	if !slices.Equal(got, want) {
		t.Errorf("Sample = %q, want %q", got, want)
	}
	if got := Sample(testConfig().Tags(), 5); len(got) != 3 {
		t.Errorf("Sample of 3 names gives %d tags, want 3", len(got))
	}
}

func TestSelect(t *testing.T) {
	tags := testConfig().Tags()
	if got, _ := Select(tags, "all"); len(got) != 4 {
		t.Errorf("all selects %d tags, want 4", len(got))
	}
	if got, _ := Select(tags, "magics"); len(got) != 2 {
		t.Errorf("magics selects %d tags, want 2", len(got))
	}
	if _, err := Select(tags, "Auras"); err == nil {
		t.Error("Auras: no error")
	}
	got, err := Select(tags, "sites ; Magics - 7+;avatars")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tag := range got {
		names = append(names, tag.String())
	}
	if want := "Avatars, Magics - 7+, Sites - A-D"; strings.Join(names, ", ") != want {
		t.Errorf("Select of 3 parts = %q, want %q in file order", names, want)
	}
	if _, err := Select(tags, "Sites; Auras"); err == nil {
		t.Error("Sites; Auras: no error for the part with no label")
	}
}

func TestNewJob(t *testing.T) {
	cfg := testConfig()
	sites, err := Select(cfg.Tags(), "Sites")
	if err != nil {
		t.Fatal(err)
	}
	all, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	one, err := NewJob(cfg, sites)
	if err != nil {
		t.Fatal(err)
	}
	length := all.Images[0].Bounds().Dx()
	for _, img := range append(all.Images, one.Images...) {
		if img.Bounds().Dx() != length || img.Bounds().Dy() != all.Tape.Dots {
			t.Errorf("label is %v, want %d x %d", img.Bounds().Size(), length, all.Tape.Dots)
		}
	}
	dark := 0
	for _, v := range one.Images[0].Pix {
		if v < 128 {
			dark++
		}
	}
	if dark == 0 {
		t.Error("the Sites label prints nothing")
	}
}

func TestNewJobLength(t *testing.T) {
	cfg := testConfig()
	cfg.Length = 5
	if _, err := NewJob(cfg, cfg.Tags()); err == nil {
		t.Error("a 5 mm label: no error")
	}
	cfg.Length = 80
	job, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := job.Images[0].Bounds().Dx(), int(cfg.Length*ptouch.DPI/25.4); got != want {
		t.Errorf("an 80 mm label is %d dots, want %d", got, want)
	}
}

func TestNewJobMaxLength(t *testing.T) {
	cfg := testConfig()
	job, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxLength = math.Round(job.LengthMM())
	if _, err := NewJob(cfg, cfg.Tags()); err != nil {
		t.Errorf("labels of max_length: %v", err)
	}
	// A name 1 mm too long prints smaller, so that the label fits.
	cfg.MaxLength--
	short, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatalf("labels 1 mm over max_length: %v", err)
	}
	if got := math.Round(short.LengthMM()); got > cfg.MaxLength {
		t.Errorf("labels are %v mm, want max_length %v mm", got, cfg.MaxLength)
	}
	// A name cannot shrink past minTextScale.
	cfg.MaxLength = math.Round(job.LengthMM() / 2)
	if _, err := NewJob(cfg, cfg.Tags()); err == nil {
		t.Error("labels twice max_length: no error")
	}
}

func TestNewJobSplitRange(t *testing.T) {
	cfg := testConfig()
	// The cost of a split range keeps its size, so it needs a pill as wide as the
	// Sites ranges of labels.toml.
	cfg.Labels[2].Ranges = append(cfg.Labels[2].Ranges, "H-O")
	plain, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Labels[1].Ranges = append(cfg.Labels[1].Ranges, "2 N-Z")
	split, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := split.Images[0].Bounds().Dx(), plain.Images[0].Bounds().Dx(); got != want {
		t.Errorf("a split range makes the labels %d dots, want %d", got, want)
	}
	cfg.Labels[1].Ranges = append(cfg.Labels[1].Ranges, "2 A-Z and more")
	if _, err := NewJob(cfg, cfg.Tags()); err == nil {
		t.Error("a range too wide for the pill: no error")
	}
}

func TestWritePreviews(t *testing.T) {
	cfg := testConfig()
	job, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := job.WritePreviews(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"labels.png", "avatars.png", "sites-a-d.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

func TestTagsRow(t *testing.T) {
	cfg := testConfig()
	cfg.Labels = append(
		cfg.Labels,
		Label{Name: "Notes", Color: "black", Ink: "white", Row: "Avatars"},
	)
	tags := cfg.Tags()
	if got := tags[len(tags)-1].Row; got != "Avatars" {
		t.Errorf("Notes row = %q, want Avatars", got)
	}
	if got := tags[0].Row; got != "Avatars" {
		t.Errorf("Avatars row = %q, want its own name", got)
	}
	job, err := NewJob(cfg, tags)
	if err != nil {
		t.Fatal(err)
	}
	// Avatars and Notes share the first row, so the sheet has 3 rows, not 4.
	rows := (job.sheet().Bounds().Dy() - previewGap) / (job.preview(0).Bounds().Dy() + previewGap)
	if rows != 3 {
		t.Errorf("preview has %d rows, want 3", rows)
	}
}

func TestNoPillWithoutRange(t *testing.T) {
	cfg := testConfig()
	job, err := NewJob(cfg, cfg.Tags())
	if err != nil {
		t.Fatal(err)
	}
	// Avatars has no range: the right end of the label has no pill.
	img := job.Images[0]
	b := img.Bounds()
	mid := b.Dy() / 2
	x := b.Dx() - b.Dy()/2
	if c := img.GrayAt(x, mid); c.Y != 0xff {
		t.Errorf("Avatars has ink at (%d, %d), where a pill would be", x, mid)
	}
}
