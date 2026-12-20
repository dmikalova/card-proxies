package labels

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The fonts are static instances of the variable Google Fonts, under
// the SIL Open Font License in the same directory. Grenze Gotisch is close
// to the card titles of Sorcery. Cinzel keeps X and the digits legible.
//
//go:embed fonts/GrenzeGotisch-Bold.ttf fonts/Cinzel-Black.ttf
var fonts embed.FS

// Proportions of the label height.
const (
	frameOuter  = 0.045
	frameGap    = 0.03
	frameInner  = 0.015
	frameNotch  = 0.2
	nameHeight  = 0.68
	badgeHeight = 0.76
	badgeText   = 0.58
	lead        = 0.30
	padding     = 0.22
	gap         = 0.22
)

// measureSize is the font size that the text is measured at, before the
// renderer scales it to the label height.
const measureSize = 100

type renderer struct {
	height int
	name   font.Face
	badge  font.Face
	// nameTop and nameBottom are the ink extents of every name, from the
	// baseline. One baseline for all names lines up a row of labels.
	nameTop, nameBottom float64
	badgeCap            float64
	// badgeW is the width of every badge: the width of the widest range with no
	// space, such as X/0 or A-B.
	badgeW int
	// badges holds the smaller faces of the ranges that do not fit the pill,
	// and names the smaller faces of the names that do not fit the label.
	badges map[string]restFit
	names  map[string]font.Face
}

// restFit is the smaller face of the letters of a range, with its cap height.
type restFit struct {
	face font.Face
	cap  float64
}

// minTextScale is the smallest scale that a range or name is printed at to fit.
const minTextScale = 0.6

// newRenderer makes the faces for the tags. maxWidth is the longest label, in
// dots without the feed margins, or 0 for no maximum. A name that makes a
// label longer prints smaller.
func newRenderer(height int, tags []Tag, maxWidth int) (*renderer, error) {
	nameFont, err := loadFont("fonts/GrenzeGotisch-Bold.ttf")
	if err != nil {
		return nil, err
	}
	badgeFont, err := loadFont("fonts/Cinzel-Black.ttf")
	if err != nil {
		return nil, err
	}
	h := float64(height)

	probe, err := newFace(nameFont, measureSize)
	if err != nil {
		return nil, err
	}
	top, bottom := 0.0, 0.0
	for _, t := range tags {
		b, _ := font.BoundString(probe, t.Name)
		top = math.Min(top, fixedFloat(b.Min.Y))
		bottom = math.Max(bottom, fixedFloat(b.Max.Y))
	}
	nameSize := measureSize * nameHeight * h / (bottom - top)
	r := &renderer{
		height:     height,
		nameTop:    top * nameSize / measureSize,
		nameBottom: bottom * nameSize / measureSize,
	}
	if r.name, err = newFace(nameFont, nameSize); err != nil {
		return nil, err
	}

	probe, err = newFace(badgeFont, measureSize)
	if err != nil {
		return nil, err
	}
	b, _ := font.BoundString(probe, "0")
	capHeight := -fixedFloat(b.Min.Y)
	badgeSize := measureSize * badgeText * badgeHeight * h / capHeight
	r.badgeCap = capHeight * badgeSize / measureSize
	if r.badge, err = newFace(badgeFont, badgeSize); err != nil {
		return nil, err
	}
	r.badgeW = r.pillWidth(tags)
	if err := r.fitBadges(badgeFont, badgeSize, tags); err != nil {
		return nil, err
	}
	if err := r.fitNames(nameFont, nameSize, tags, maxWidth); err != nil {
		return nil, err
	}
	return r, nil
}

// pillWidth is the width of the widest range with no space. A split range,
// such as "2 N-Z", prints smaller in that pill, so that it does not make every
// label longer.
func (r *renderer) pillWidth(tags []Tag) int {
	w, split := 0, 0
	for _, t := range tags {
		if t.Range == "" {
			continue
		}
		if strings.Contains(t.Range, " ") {
			split = max(split, r.badgeWidth(t.Range))
		} else {
			w = max(w, r.badgeWidth(t.Range))
		}
	}
	if w == 0 {
		return split
	}
	return w
}

// splitRange splits a range such as "2 A-G" into the cost "2 ", which prints
// at full size, and the letters "A–G", which can print smaller. A range with
// no space is all rest.
func splitBadge(rng string) (cost, rest string) {
	label := badgeLabel(rng)
	if i := strings.Index(label, " "); i >= 0 {
		return label[:i+1], label[i+1:]
	}
	return "", label
}

// fitBadges makes smaller faces for the ranges that are wider than the pill.
// Only the part after the cost shrinks.
func (r *renderer) fitBadges(f *sfnt.Font, size float64, tags []Tag) error {
	r.badges = map[string]restFit{}
	inner := r.badgeW - r.px(badgeHeight)*3/4
	for _, t := range tags {
		cost, rest := splitBadge(t.Range)
		cw, rw := r.textWidth(r.badge, cost), r.textWidth(r.badge, rest)
		if t.Range == "" || cw+rw <= inner {
			continue
		}
		scale := float64(inner-cw) / float64(rw)
		if scale < minTextScale {
			return fmt.Errorf("the range %q is too wide for the pill: shorten it", t.Range)
		}
		face, err := newFace(f, size*scale)
		if err != nil {
			return err
		}
		r.badges[t.Range] = restFit{face: face, cap: r.badgeCap * scale}
	}
	return nil
}

// fitNames makes smaller faces for the names that make a label longer than
// maxWidth. A name that needs less than minTextScale keeps its size, so that
// NewJob reports the label as too long.
func (r *renderer) fitNames(f *sfnt.Font, size float64, tags []Tag, maxWidth int) error {
	r.names = map[string]font.Face{}
	if maxWidth <= 0 {
		return nil
	}
	for _, t := range tags {
		avail := maxWidth - r.px(lead) - r.pillSpace(t) - r.px(padding)
		tw := r.textWidth(r.name, t.Name)
		if tw <= avail || float64(avail)/float64(tw) < minTextScale {
			continue
		}
		face, err := newFace(f, size*float64(avail)/float64(tw))
		if err != nil {
			return err
		}
		r.names[t.Name] = face
	}
	return nil
}

// nameFace is the face of the name: smaller if it does not fit.
func (r *renderer) nameFace(name string) font.Face {
	if f, ok := r.names[name]; ok {
		return f
	}
	return r.name
}

// restFace is the face and cap height of the range after its cost: smaller if
// the range does not fit the pill.
func (r *renderer) restFace(rng string) (font.Face, float64) {
	if f, ok := r.badges[rng]; ok {
		return f.face, f.cap
	}
	return r.badge, r.badgeCap
}

// pillSpace is the length that the pill takes on the label, with the gap
// before it. A tag with no range has no pill.
func (r *renderer) pillSpace(t Tag) int {
	if t.Range == "" {
		return 0
	}
	return r.px(gap) + r.badgeW
}

func loadFont(name string) (*sfnt.Font, error) {
	data, err := fonts.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	return f, nil
}

func newFace(f *sfnt.Font, size float64) (font.Face, error) {
	face, err := opentype.NewFace(
		f,
		&opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone},
	)
	if err != nil {
		return nil, fmt.Errorf("make a font face: %w", err)
	}
	return face, nil
}

func fixedFloat(v fixed.Int26_6) float64 { return float64(v) / 64 }

// badgeLabel is the range as the badge prints it, with an en dash.
func badgeLabel(s string) string { return strings.ReplaceAll(s, "-", "–") }

func (r *renderer) px(f float64) int { return int(math.Round(f * float64(r.height))) }

func (r *renderer) textWidth(face font.Face, s string) int {
	return font.MeasureString(face, s).Round()
}

func (r *renderer) badgeWidth(s string) int {
	h := r.px(badgeHeight)
	return max(h, r.textWidth(r.badge, badgeLabel(s))+h*3/4)
}

// naturalWidth is the shortest label that holds the tag.
func (r *renderer) naturalWidth(t Tag) int {
	return r.px(lead) + r.textWidth(r.nameFace(t.Name), t.Name) + r.pillSpace(t) + r.px(padding)
}

// render draws the tag on a label of length dots: a frame, the name and, on
// the right, the range in a pill like a mana cost. All pills have the same
// width. A tag with no range has no pill.
func (r *renderer) render(t Tag, length int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, length, r.height))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	h := float64(r.height)
	l := float64(length)
	mid := h / 2

	r.frame(img)

	pad := float64(r.px(padding))
	baseline := mid - (r.nameTop+r.nameBottom)/2
	text(img, r.nameFace(t.Name), t.Name, float64(r.px(lead)), baseline, color.Gray{})
	if t.Range == "" {
		return img
	}

	bw := float64(r.badgeW)
	bh := float64(r.px(badgeHeight))
	bx := l - pad - bw
	fill(img, func(x, y float64) bool {
		return inRoundRect(x, y, bx, mid-bh/2, bx+bw, mid+bh/2, bh/2)
	}, color.Gray{})
	// The cost prints at full size. The letters after it can be smaller, with
	// their tops level with the top of the cost.
	cost, rest := splitBadge(t.Range)
	face, restCap := r.restFace(t.Range)
	cw := float64(r.textWidth(r.badge, cost))
	tw := cw + float64(r.textWidth(face, rest))
	x := bx + (bw-tw)/2
	white := color.Gray{Y: 0xff}
	text(img, r.badge, cost, x, mid+r.badgeCap/2, white)
	top := mid - r.badgeCap/2
	text(img, face, rest, x+cw, top+restCap, white)
	return img
}

// frame draws a double rule, thick outside and thin inside, with concave
// corners like an old plaque, and a diamond in each corner notch.
func (r *renderer) frame(img *image.Gray) {
	h := float64(r.height)
	l := float64(img.Bounds().Dx())
	outer := math.Max(1, math.Round(frameOuter*h))
	inner := outer + math.Max(1, math.Round(frameGap*h))
	thin := inner + math.Max(1, math.Round(frameInner*h))
	notch := frameNotch * h
	fill(img, func(x, y float64) bool {
		return inPlaque(x, y, l, h, notch, 0) && !inPlaque(x, y, l, h, notch, outer) ||
			inPlaque(x, y, l, h, notch, inner) && !inPlaque(x, y, l, h, notch, thin)
	}, color.Gray{})
	size := notch * 0.26
	for _, c := range [][2]float64{{0, 0}, {l, 0}, {0, h}, {l, h}} {
		dx := math.Copysign(notch*0.42, l/2-c[0])
		dy := math.Copysign(notch*0.42, h/2-c[1])
		diamond(img, c[0]+dx, c[1]+dy, size)
	}
}

// inPlaque reports whether a point is inside the l by h plaque, inset by d.
// Each corner is cut by a circle of radius notch around the corner.
func inPlaque(x, y, l, h, notch, d float64) bool {
	if x < d || x > l-d || y < d || y > h-d {
		return false
	}
	for _, c := range [][2]float64{{0, 0}, {l, 0}, {0, h}, {l, h}} {
		if math.Hypot(x-c[0], y-c[1]) < notch+d {
			return false
		}
	}
	return true
}

func text(img *image.Gray, face font.Face, s string, x, baseline float64, c color.Gray) {
	d := font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(baseline * 64)},
	}
	d.DrawString(s)
}

func diamond(img *image.Gray, cx, cy, r float64) {
	fill(img, func(x, y float64) bool {
		return math.Abs(x-cx)+math.Abs(y-cy) <= r
	}, color.Gray{})
}

// fill paints each pixel whose center is inside the shape.
func fill(img *image.Gray, inside func(x, y float64) bool, c color.Gray) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if inside(float64(x)+0.5, float64(y)+0.5) {
				img.SetGray(x, y, c)
			}
		}
	}
}

func inRoundRect(x, y, x0, y0, x1, y1, radius float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	dx := math.Max(0, math.Max(x0+radius-x, x-(x1-radius)))
	dy := math.Max(0, math.Max(y0+radius-y, y-(y1-radius)))
	return dx*dx+dy*dy <= radius*radius
}
