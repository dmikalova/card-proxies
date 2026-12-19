// Package labels renders the storage box labels of a collection for the
// P-touch CUBE Plus label printer.
package labels

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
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
	Labels []Label `toml:"label"`
}

// Label is a card type with its ranges. A label with no ranges prints once,
// with the name only.
type Label struct {
	Name   string   `toml:"name"`
	Ranges []string `toml:"ranges"`
}

// Tag is one printed label: a name and a range, which can be empty.
type Tag struct {
	Name  string
	Range string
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
	return &cfg, nil
}

// Tags lists the printed labels in file order.
func (c *Config) Tags() []Tag {
	var tags []Tag
	for _, l := range c.Labels {
		if len(l.Ranges) == 0 {
			tags = append(tags, Tag{Name: l.Name})
		}
		for _, r := range l.Ranges {
			tags = append(tags, Tag{Name: l.Name, Range: r})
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

// Select gives the tags whose text has filter, case ignored. "all" selects
// every tag.
func Select(tags []Tag, filter string) ([]Tag, error) {
	if strings.EqualFold(filter, "all") {
		return tags, nil
	}
	var picked []Tag
	for _, t := range tags {
		if strings.Contains(strings.ToLower(t.String()), strings.ToLower(filter)) {
			picked = append(picked, t)
		}
	}
	if len(picked) == 0 {
		return nil, fmt.Errorf("no label has %q", filter)
	}
	return picked, nil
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
	r, err := newRenderer(tape.Dots, cfg.Tags())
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
	job := &Job{Tape: tape, Tags: tags}
	for _, t := range tags {
		job.Images = append(job.Images, r.render(t, length))
	}
	return job, nil
}

// Raster is the print job of the labels.
func (j *Job) Raster() ([]byte, error) {
	return ptouch.Raster(j.Tape, j.Images)
}

// LengthMM is the length of one label, with the feed margins.
func (j *Job) LengthMM() float64 {
	return float64(j.Images[0].Bounds().Dx()+2*feedDots) * 25.4 / ptouch.DPI
}

// Colors of the preview.
var (
	tapeColor = color.RGBA{R: 0xfb, G: 0xfa, B: 0xf6, A: 0xff}
	inkColor  = color.RGBA{R: 0x1a, G: 0x1a, B: 0x1a, A: 0xff}
	gapColor  = color.RGBA{R: 0x9a, G: 0x92, B: 0x86, A: 0xff}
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
func (j *Job) preview(img *image.Gray) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()+2*feedDots, j.Tape.WidthDots()))
	draw.Draw(out, out.Bounds(), image.NewUniform(tapeColor), image.Point{}, draw.Src)
	top := (j.Tape.WidthDots() - j.Tape.Dots) / 2
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if ptouch.Dark(img.GrayAt(x, y)) {
				out.Set(feedDots+x-b.Min.X, top+y-b.Min.Y, inkColor)
			}
		}
	}
	return out
}

// sheet lays out the previews of all labels, with one row for each name.
func (j *Job) sheet() *image.RGBA {
	var rows [][]*image.RGBA
	for i, img := range j.Images {
		if i == 0 || j.Tags[i].Name != j.Tags[i-1].Name {
			rows = append(rows, nil)
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], j.preview(img))
	}
	// All labels have the same size.
	size := j.preview(j.Images[0]).Bounds().Size()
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
	for i, img := range j.Images {
		if err := writePNG(
			filepath.Join(dir, j.Tags[i].File()),
			scale(j.preview(img)),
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
