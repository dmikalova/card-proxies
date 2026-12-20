// Package labels renders the storage box labels of a collection for the
// P-touch CUBE Plus label printer.
package labels

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/dmikalova/card-proxies/internal/ptouch"
)

// Config is the hand-edited labels.toml of a game.
type Config struct {
	// Tape is the TZe tape width in mm. Use 4 for 3.5 mm tape.
	Tape int `toml:"tape"`
	// Length is the length of each label in mm, without the feed margins.
	// 0 makes each label as long as the longest one.
	Length float64 `toml:"length"`
	// MaxLength is the longest label that fits, in whole mm, with the feed
	// margins, as mage sorcery:labels gives it. 0 sets no maximum.
	MaxLength float64 `toml:"max_length"`
	// MaxCopies is the most copies of a cost range of a label with a type. A
	// range with more splits by the first letter of the card name. 0 splits
	// nothing.
	MaxCopies int     `toml:"max_copies"`
	Labels    []Label `toml:"label"`
}

// Label is a card type with its ranges. A label with no ranges prints once,
// with the name only.
type Label struct {
	Name   string   `toml:"name"`
	Ranges []string `toml:"ranges"`
	// Color is the TZe tape color, such as "orange". Empty is white.
	Color string `toml:"color"`
	// Ink is the print color of the tape. Empty is black.
	Ink string `toml:"ink"`
	// Row is the name of the label whose row of the preview this label joins.
	// Empty starts a row of its own.
	Row string `toml:"row"`
	// Type is the card type of the label, such as "Minion". Split counts the
	// copies of this type in each cost range.
	Type string `toml:"type"`
}

// Tag is one printed label: a name and a range, which can be empty, on a
// tape color with an ink color.
type Tag struct {
	Name  string
	Range string
	Color string
	Ink   string
	// Row is the preview row of the tag: the label name, or the row of the
	// label.
	Row string
}

// tapeColors are the preview colors of the TZe tape colors.
var tapeColors = map[string]color.RGBA{
	"white":  {R: 0xfb, G: 0xfa, B: 0xf6, A: 0xff},
	"black":  {R: 0x22, G: 0x22, B: 0x22, A: 0xff},
	"orange": {R: 0xf2, G: 0x8a, B: 0x2e, A: 0xff},
	"purple": {R: 0x8f, G: 0x6b, B: 0xc0, A: 0xff},
	"pink":   {R: 0xf3, G: 0xa5, B: 0xc6, A: 0xff},
	"yellow": {R: 0xf6, G: 0xd8, B: 0x4c, A: 0xff},
	"green":  {R: 0x7c, G: 0xbf, B: 0x5f, A: 0xff},
	"blue":   {R: 0x6a, G: 0xaf, B: 0xe6, A: 0xff},
	"red":    {R: 0xe0, G: 0x4b, B: 0x43, A: 0xff},
	"silver": {R: 0xc4, G: 0xc6, B: 0xc8, A: 0xff},
}

// inkColors are the preview colors of the TZe print colors.
var inkColors = map[string]color.RGBA{
	"black": {R: 0x1a, G: 0x1a, B: 0x1a, A: 0xff},
	"white": {R: 0xfb, G: 0xfa, B: 0xf6, A: 0xff},
	"gold":  {R: 0xc9, G: 0xa2, B: 0x4a, A: 0xff},
	"red":   {R: 0xc8, G: 0x2b, B: 0x2b, A: 0xff},
	"blue":  {R: 0x22, G: 0x4f, B: 0xa8, A: 0xff},
}

// Tape is the tape and ink of the tag, such as "orange tape" or "black
// tape with white ink".
func (t Tag) Tape() string {
	if t.Ink == "black" {
		return t.Color + " tape"
	}
	return t.Color + " tape with " + t.Ink + " ink"
}

func (t Tag) String() string {
	if t.Range == "" {
		return t.Name
	}
	return t.Name + " - " + t.Range
}

// File is the name of the preview image of the tag.
func (t Tag) File() string {
	s := strings.ToLower(t.String())
	s = strings.ReplaceAll(s, "+", " plus")
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-") + ".png"
}

// Load reads a labels.toml.
func Load(path string) (*Config, error) {
	var cfg Config
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return nil, fmt.Errorf("%s: unknown key %s", path, undecoded[0])
	}
	if len(cfg.Labels) == 0 {
		return nil, fmt.Errorf("%s has no [[label]]", path)
	}
	names := map[string]bool{}
	for _, l := range cfg.Labels {
		names[l.Name] = true
	}
	for _, l := range cfg.Labels {
		if l.Row != "" && !names[l.Row] {
			return nil, fmt.Errorf("%s: %s: row %q is not a label name", path, l.Name, l.Row)
		}
	}
	for _, t := range cfg.Tags() {
		if _, ok := tapeColors[t.Color]; !ok {
			return nil, fmt.Errorf("%s: %s: unknown tape color %q", path, t.Name, t.Color)
		}
		if _, ok := inkColors[t.Ink]; !ok {
			return nil, fmt.Errorf("%s: %s: unknown ink color %q", path, t.Name, t.Ink)
		}
	}
	return &cfg, nil
}

// Tags lists the printed labels in file order.
func (c *Config) Tags() []Tag {
	var tags []Tag
	for _, l := range c.Labels {
		tape := cmp.Or(strings.ToLower(l.Color), "white")
		ink := cmp.Or(strings.ToLower(l.Ink), "black")
		row := cmp.Or(l.Row, l.Name)
		if len(l.Ranges) == 0 {
			tags = append(tags, Tag{Name: l.Name, Color: tape, Ink: ink, Row: row})
		}
		for _, r := range l.Ranges {
			tags = append(tags, Tag{Name: l.Name, Range: r, Color: tape, Ink: ink, Row: row})
		}
	}
	return tags
}

// Sample gives the first tag of n names, spread from the first name to the
// last, or of every name if there are fewer.
func Sample(tags []Tag, n int) []Tag {
	var firsts []Tag
	for i, t := range tags {
		if i == 0 || t.Name != tags[i-1].Name {
			firsts = append(firsts, t)
		}
	}
	if n <= 1 || len(firsts) <= n {
		return firsts[:min(max(n, 1), len(firsts))]
	}
	picked := make([]Tag, n)
	for i := range n {
		picked[i] = firsts[i*(len(firsts)-1)/(n-1)]
	}
	return picked
}

// Select gives the tags whose text has filter, case ignored, in file order.
// A filter can list several parts, separated by ";", such as
// "Minions - 7; Tokens". "all" selects every tag.
func Select(tags []Tag, filter string) ([]Tag, error) {
	if strings.EqualFold(strings.TrimSpace(filter), "all") {
		return tags, nil
	}
	picked := make([]bool, len(tags))
	for part := range strings.SplitSeq(filter, ";") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		found := false
		for i, t := range tags {
			if strings.Contains(strings.ToLower(t.String()), part) {
				picked[i], found = true, true
			}
		}
		if !found {
			return nil, fmt.Errorf("no label has %q", part)
		}
	}
	var out []Tag
	for i, t := range tags {
		if picked[i] {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no label has %q", filter)
	}
	return out, nil
}

// Job is a set of rendered labels.
type Job struct {
	Tape   ptouch.Tape
	Tags   []Tag
	Images []*image.Gray
}

// NewJob renders the tags. All labels get the same length: the config length,
// or the length of the longest label.
func NewJob(cfg *Config, tags []Tag) (*Job, error) {
	tape, err := ptouch.TapeOf(cfg.Tape)
	if err != nil {
		return nil, err
	}
	maxWidth := 0
	if cfg.MaxLength > 0 {
		maxWidth = int(cfg.MaxLength*ptouch.DPI/25.4) - 2*feedDots
	}
	r, err := newRenderer(tape.Dots, cfg.Tags(), maxWidth)
	if err != nil {
		return nil, err
	}
	// The longest of every label, not only of the selected tags, keeps a
	// reprinted label the same length as the others.
	length := 0
	for _, t := range cfg.Tags() {
		length = max(length, r.naturalWidth(t))
	}
	if cfg.Length > 0 {
		want := int(cfg.Length * ptouch.DPI / 25.4)
		if want < length {
			return nil, fmt.Errorf("length %.0f mm is too short: the longest label needs %.0f mm",
				cfg.Length, float64(length)*25.4/ptouch.DPI)
		}
		length = want
	}
	if total := lengthMM(length); cfg.MaxLength > 0 && math.Round(total) > cfg.MaxLength {
		return nil, fmt.Errorf(
			"the labels are %.0f mm, longer than max_length %.0f mm: shorten the longest name or range",
			total,
			cfg.MaxLength,
		)
	}
	job := &Job{Tape: tape, Tags: tags}
	for _, t := range tags {
		job.Images = append(job.Images, r.render(t, length))
	}
	return job, nil
}

// ByTape splits the job into one job for each tape and ink, in the order
// that each tape first comes in the job.
func (j *Job) ByTape() []*Job {
	var jobs []*Job
	index := map[string]*Job{}
	for i, t := range j.Tags {
		part, ok := index[t.Tape()]
		if !ok {
			part = &Job{Tape: j.Tape}
			index[t.Tape()] = part
			jobs = append(jobs, part)
		}
		part.Tags = append(part.Tags, t)
		part.Images = append(part.Images, j.Images[i])
	}
	return jobs
}

// Raster is the print job of the labels.
func (j *Job) Raster() ([]byte, error) {
	return ptouch.Raster(j.Tape, j.Images)
}

// LengthMM is the length of one label, with the feed margins.
func (j *Job) LengthMM() float64 {
	return lengthMM(j.Images[0].Bounds().Dx())
}

// lengthMM is the length of a label of dots, with the feed margins.
func lengthMM(dots int) float64 {
	return float64(dots+2*feedDots) * 25.4 / ptouch.DPI
}

// Colors of the preview.
var (
	gapColor = color.RGBA{R: 0x9a, G: 0x92, B: 0x86, A: 0xff}
)

const (
	// previewScale enlarges the printer dots of the preview.
	previewScale = 4
	// previewGap separates the labels of the preview sheet, in dots.
	previewGap = 10
	// feedDots is the blank tape at each end of a cut label.
	feedDots = 14
)

// preview draws one cut label on the full tape width, as it prints: only
// the dots that the printer prints.
func (j *Job) preview(i int) *image.RGBA {
	img := j.Images[i]
	tape, ink := tapeColors[j.Tags[i].Color], inkColors[j.Tags[i].Ink]
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()+2*feedDots, j.Tape.WidthDots()))
	draw.Draw(out, out.Bounds(), image.NewUniform(tape), image.Point{}, draw.Src)
	top := (j.Tape.WidthDots() - j.Tape.Dots) / 2
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if ptouch.Dark(img.GrayAt(x, y)) {
				out.Set(feedDots+x-b.Min.X, top+y-b.Min.Y, ink)
			}
		}
	}
	return out
}

// sheet lays out the previews of all labels, with one row for each row name,
// in the order that each row first comes.
func (j *Job) sheet() *image.RGBA {
	var rows [][]*image.RGBA
	index := map[string]int{}
	for i := range j.Images {
		ri, ok := index[j.Tags[i].Row]
		if !ok {
			ri = len(rows)
			index[j.Tags[i].Row] = ri
			rows = append(rows, nil)
		}
		rows[ri] = append(rows[ri], j.preview(i))
	}
	// All labels have the same size.
	size := rows[0][0].Bounds().Size()
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	out := image.NewRGBA(image.Rect(0, 0,
		previewGap+cols*(size.X+previewGap),
		previewGap+len(rows)*(size.Y+previewGap)))
	draw.Draw(out, out.Bounds(), image.NewUniform(gapColor), image.Point{}, draw.Src)
	for ri, row := range rows {
		for ci, p := range row {
			at := image.Pt(previewGap+ci*(size.X+previewGap), previewGap+ri*(size.Y+previewGap))
			draw.Draw(out, p.Bounds().Add(at), p, image.Point{}, draw.Src)
		}
	}
	return out
}

// WritePreviews writes a PNG of each label and labels.png with all of them
// to dir, enlarged so that each printer dot is a square of pixels.
func (j *Job) WritePreviews(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("make %s: %w", dir, err)
	}
	for i := range j.Images {
		if err := writePNG(
			filepath.Join(dir, j.Tags[i].File()),
			scale(j.preview(i)),
		); err != nil {
			return err
		}
	}
	return writePNG(filepath.Join(dir, "labels.png"), scale(j.sheet()))
}

func scale(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()*previewScale, b.Dy()*previewScale))
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			out.SetRGBA(x, y, src.RGBAAt(b.Min.X+x/previewScale, b.Min.Y+y/previewScale))
		}
	}
	return out
}

func writePNG(path string, img image.Image) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if err := png.Encode(f, img); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
