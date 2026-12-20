package sorcery

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// CutConfig is the [cut] table of proxies.toml: the registration pattern of
// the PDF and the settings that mage sorcery:cut sends to the cutter.
type CutConfig struct {
	// Registration is the registration pattern: 3 marks, or the 4 corner
	// marks of the Cameo 5 Alpha. mage sorcery:pdf prints it.
	Registration int `toml:"registration"`
	// Mat is an inkscape-silhouette cutting mat, such as cameo_12x24.
	Mat string `toml:"mat"`
	// Tool is autoblade, cut or pen.
	Tool string `toml:"tool"`
	// Depth is the AutoBlade depth, 0 to 10.
	Depth int `toml:"depth"`
	// Pressure is the blade force. The Cameo 5 Alpha takes 1 to 40.
	Pressure int `toml:"pressure"`
	// Speed is 1 to 30.
	Speed int `toml:"speed"`
	// Passes is the number of times to cut each line, 1 to 8. Each pass cuts
	// every card before the next pass starts.
	Passes int `toml:"passes"`
	// Reverse cuts every second pass around each card in the other direction,
	// so that each edge is cut both ways.
	Reverse bool `toml:"reverse"`
	// SearchMarginX and SearchMarginY are how far left of and above the first
	// registration mark the mark search starts, in mm. A negative value starts
	// it right of or below the mark. Nil uses the driver default, 10.
	SearchMarginX *float64 `toml:"search_margin_x"`
	SearchMarginY *float64 `toml:"search_margin_y"`
	// MarkLength and MarkThickness replace the registration mark size that
	// the cutter is told, in mm. Nil sends the size that the PDF prints.
	MarkLength    *float64 `toml:"mark_length"`
	MarkThickness *float64 `toml:"mark_thickness"`
	// CornerRadius replaces the card corner radius of the layout, in mm. Nil
	// cuts the layout radius.
	CornerRadius *float64 `toml:"corner_radius"`
	// XOffset and YOffset move the cut against the print, in mm. A positive
	// X moves the cut right and a positive Y moves it down.
	XOffset float64 `toml:"x_offset"`
	YOffset float64 `toml:"y_offset"`
}

// maxCornerRadius is the largest corner radius that cut.corner_radius takes, in
// mm. It keeps a straight edge on the narrowest card.
const maxCornerRadius = 10.0

// ApplyTo gives a copy of the sheet with the cut settings that change its
// shape: the corner radius.
func (c *CutConfig) ApplyTo(s *Sheet) *Sheet {
	out := *s
	if c.CornerRadius != nil {
		out.Radius = *c.CornerRadius
	}
	return &out
}

func (c *CutConfig) validate() error {
	var errs []error
	if c.Registration != 3 && c.Registration != 4 {
		errs = append(errs, fmt.Errorf("cut.registration is %d: use 3 or 4", c.Registration))
	}
	if c.Mat == "" || c.Tool == "" {
		errs = append(errs, errors.New("set cut.mat and cut.tool"))
	}
	if c.Pressure < 1 || c.Speed < 1 || c.Passes < 1 {
		errs = append(errs, errors.New("set cut.pressure, cut.speed and cut.passes to 1 or more"))
	}
	if r := c.CornerRadius; r != nil && (*r <= 0 || *r > maxCornerRadius) {
		errs = append(
			errs,
			fmt.Errorf(
				"cut.corner_radius is %v: use more than 0 and up to %v mm",
				*r,
				maxCornerRadius,
			),
		)
	}
	return errors.Join(errs...)
}

// Registration mark limits of silhouette-card-maker's generate_reg_mark, in
// mm. The PDF clamps the marks to them, so the cutter must too.
const (
	minMarkLength    = 5.0
	maxMarkLength    = 20.0
	minMarkThickness = 0.5
	maxMarkThickness = 1.0
	maxMarkInset     = 86.36
)

// cardDistance is silhouette-card-maker's CARD_DISTANCE: the gap between two
// cards.
const cardDistance = "1.25mm"

// Rect is a rectangle in mm from the top left corner of the paper.
type Rect struct {
	X, Y, Width, Height float64
}

// Mark is the size and position of the registration marks, in mm. The
// corner of each L mark is at Inset from the two paper edges, at the center
// of the line.
type Mark struct {
	Inset, Length, Thickness float64
}

// Sheet is the cut layout of one printed sheet, in mm, with the paper in the
// orientation that it is printed and cut in.
type Sheet struct {
	Width, Height float64
	Cards         []Rect
	Radius        float64
	Mark          Mark
}

// scmLayouts is the part of silhouette-card-maker's assets/layouts.json that
// places the cards.
type scmLayouts struct {
	PPI      int `json:"ppi"`
	Defaults struct {
		CardRadius   string `json:"card_radius"`
		Registration struct {
			Default scmRegistration `json:"default"`
		} `json:"registration"`
	} `json:"defaults"`
	CardSizes  map[string]scmSize                         `json:"card_sizes"`
	PaperSizes map[string]scmSize                         `json:"paper_sizes"`
	Layouts    map[string]map[string]map[string]scmLayout `json:"layouts"`
}

type scmSize struct {
	Width   string   `json:"width"`
	Height  string   `json:"height"`
	Radius  string   `json:"radius"`
	Aliases []string `json:"aliases"`
}

type scmRegistration struct {
	Inset     string `json:"inset"`
	Thickness string `json:"thickness"`
	Length    string `json:"length"`
}

type scmLayout struct {
	Orientation  string           `json:"orientation"`
	NumRows      int              `json:"num_rows"`
	NumCols      int              `json:"num_cols"`
	Registration *scmRegistration `json:"registration"`
}

// LayoutSheet places the cards of one sheet as create_pdf.py does, from
// silhouette-card-maker's layouts.json. It rounds to pixels at the PPI of
// layouts.json, as create_pdf.py does, so the cut lines land on the printed
// card edges.
func LayoutSheet(layoutsJSON []byte, paper, card string) (*Sheet, error) {
	var l scmLayouts
	if err := json.Unmarshal(layoutsJSON, &l); err != nil {
		return nil, fmt.Errorf("decode layouts.json: %w", err)
	}
	paperName, paperSize, err := lookupSize(l.PaperSizes, paper)
	if err != nil {
		return nil, fmt.Errorf("paper size: %w", err)
	}
	cardName, cardSize, err := lookupSize(l.CardSizes, card)
	if err != nil {
		return nil, fmt.Errorf("card size: %w", err)
	}
	layout, ok := l.Layouts[paperName][cardName]["default"]
	if !ok {
		return nil, fmt.Errorf("layouts.json has no %s layout for %s cards", paperName, cardName)
	}
	if layout.NumRows < 1 || layout.NumCols < 1 {
		return nil, fmt.Errorf(
			"the %s layout for %s cards has no rows or columns",
			paperName,
			cardName,
		)
	}

	px := func(size string) (float64, error) { return sizeToPixel(size, l.PPI) }
	var errs []error
	must := func(size string) float64 {
		v, err := px(size)
		errs = append(errs, err)
		return v
	}
	// layouts.json keeps paper sizes in landscape.
	pageW, pageH := must(paperSize.Width), must(paperSize.Height)
	if layout.Orientation == "portrait" {
		pageW, pageH = pageH, pageW
	}
	cardW, cardH := must(cardSize.Width), must(cardSize.Height)
	gap := must(cardDistance)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	mm := func(v float64) float64 { return round4(v * 25.4 / float64(l.PPI)) }
	// compute_card_positions centers the grid with a gap around each card.
	// The margins cancel out, so only the page, the cards and the gap count.
	gridW := float64(layout.NumCols)*cardW + float64(layout.NumCols+1)*gap
	gridH := float64(layout.NumRows)*cardH + float64(layout.NumRows+1)*gap
	startX := math.RoundToEven((pageW-gridW)/2 + gap)
	startY := math.RoundToEven((pageH-gridH)/2 + gap)

	s := &Sheet{Width: mm(pageW), Height: mm(pageH)}
	for row := range layout.NumRows {
		for col := range layout.NumCols {
			s.Cards = append(s.Cards, Rect{
				X:      mm(startX + float64(col)*(cardW+gap)),
				Y:      mm(startY + float64(row)*(cardH+gap)),
				Width:  mm(cardW),
				Height: mm(cardH),
			})
		}
	}

	radius := orDefault(cardSize.Radius, l.Defaults.CardRadius)
	if s.Radius, err = sizeToMM(radius); err != nil {
		return nil, fmt.Errorf("card radius: %w", err)
	}
	if s.Mark, err = layoutMark(l.Defaults.Registration.Default, layout.Registration); err != nil {
		return nil, err
	}
	return s, nil
}

// layoutMark gives the registration marks that create_pdf.py prints: the
// layout's values, else the defaults, clamped as generate_reg_mark does.
func layoutMark(defaults scmRegistration, layout *scmRegistration) (Mark, error) {
	if layout == nil {
		layout = &scmRegistration{}
	}
	inset, err1 := sizeToMM(orDefault(layout.Inset, defaults.Inset))
	length, err2 := sizeToMM(orDefault(layout.Length, defaults.Length))
	thickness, err3 := sizeToMM(orDefault(layout.Thickness, defaults.Thickness))
	if err := errors.Join(err1, err2, err3); err != nil {
		return Mark{}, fmt.Errorf("registration marks: %w", err)
	}
	return Mark{
		Inset:     math.Min(inset, maxMarkInset),
		Length:    math.Max(minMarkLength, math.Min(length, maxMarkLength)),
		Thickness: math.Max(minMarkThickness, math.Min(thickness, maxMarkThickness)),
	}, nil
}

// orDefault returns a, or b if a is empty.
func orDefault(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func lookupSize(sizes map[string]scmSize, name string) (string, scmSize, error) {
	if s, ok := sizes[name]; ok {
		return name, s, nil
	}
	for key, s := range sizes {
		if slices.Contains(s.Aliases, name) {
			return key, s, nil
		}
	}
	return "", scmSize{}, fmt.Errorf("layouts.json has no size %q", name)
}

var sizePattern = regexp.MustCompile(`^(\d+\.\d*|\.\d+|\d+)(mm|in)?$`)

// sizeToPixel is size_convert.size_to_pixel: "63mm", "17in" or pixels,
// rounded to whole pixels as Python's round() does.
func sizeToPixel(size string, ppi int) (float64, error) {
	m := sizePattern.FindStringSubmatch(size)
	if m == nil {
		return 0, fmt.Errorf("size %q is not mm, in or pixels", size)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, fmt.Errorf("size %q: %w", size, err)
	}
	switch m[2] {
	case "mm":
		v = v / 25.4 * float64(ppi)
	case "in":
		v *= float64(ppi)
	}
	return math.RoundToEven(v), nil
}

// sizeToMM converts "3mm" or "0.125in" to mm without rounding.
func sizeToMM(size string) (float64, error) {
	m := sizePattern.FindStringSubmatch(size)
	if m == nil || m[2] == "" {
		return 0, fmt.Errorf("size %q is not mm or in", size)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, fmt.Errorf("size %q: %w", size, err)
	}
	if m[2] == "in" {
		v *= 25.4
	}
	return v, nil
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func num(v float64) string { return strconv.FormatFloat(round4(v), 'f', -1, 64) }

// Slot returns a copy of the sheet with only card slot n. Slots count from 1
// at the top left, left to right, then top to bottom.
func (s *Sheet) Slot(n int) (*Sheet, error) {
	if n < 1 || n > len(s.Cards) {
		return nil, fmt.Errorf("slot %d does not exist: use 1 to %d", n, len(s.Cards))
	}
	one := *s
	one.Cards = []Rect{s.Cards[n-1]}
	return &one, nil
}

// Without returns a copy of the sheet without the card slots in skip, such
// as slots that are already cut. Slots count from 1, as in Slot.
func (s *Sheet) Without(skip []int) (*Sheet, error) {
	drop := make(map[int]bool, len(skip))
	for _, n := range skip {
		if n < 1 || n > len(s.Cards) {
			return nil, fmt.Errorf("slot %d does not exist: use 1 to %d", n, len(s.Cards))
		}
		drop[n] = true
	}
	rest := *s
	rest.Cards = nil
	for i, c := range s.Cards {
		if !drop[i+1] {
			rest.Cards = append(rest.Cards, c)
		}
	}
	if len(rest.Cards) == 0 {
		return nil, errors.New("every slot is skipped: there is nothing to cut")
	}
	return &rest, nil
}

// TestCut is one card slot of a test cut series and its cut settings.
type TestCut struct {
	Slot int
	Cut  CutConfig
	// Changes are the settings that differ from [cut], as given.
	Changes string
}

// ParseTestCuts reads a test cut series such as "2:pressure=25,passes=3 3".
// Each word is a card slot, with optional changes to the [cut] settings
// after a colon. The settings are depth, pressure, speed, passes, and
// reverse as 1 or 0.
func ParseTestCuts(spec string, base *CutConfig) ([]TestCut, error) {
	words := strings.Fields(spec)
	if len(words) == 0 {
		return nil, errors.New(
			`give one or more card slots, such as "2" or "2:pressure=25 3:depth=8"`,
		)
	}
	var cuts []TestCut
	seen := map[int]bool{}
	for _, w := range words {
		slotText, changes, _ := strings.Cut(w, ":")
		slot, err := strconv.Atoi(slotText)
		if err != nil {
			return nil, fmt.Errorf("%q: the slot %q is not a number", w, slotText)
		}
		if seen[slot] {
			return nil, fmt.Errorf("%q: slot %d is in the series twice", w, slot)
		}
		seen[slot] = true
		tc := TestCut{Slot: slot, Cut: *base, Changes: changes}
		if err := tc.apply(changes); err != nil {
			return nil, fmt.Errorf("%q: %w", w, err)
		}
		if err := tc.Cut.validate(); err != nil {
			return nil, fmt.Errorf("%q: %w", w, err)
		}
		cuts = append(cuts, tc)
	}
	return cuts, nil
}

func (tc *TestCut) apply(changes string) error {
	if changes == "" {
		return nil
	}
	for change := range strings.SplitSeq(changes, ",") {
		key, value, ok := strings.Cut(change, "=")
		n, err := strconv.Atoi(value)
		if !ok || err != nil {
			return fmt.Errorf("%q is not setting=number", change)
		}
		switch key {
		case "depth":
			tc.Cut.Depth = n
		case "pressure":
			tc.Cut.Pressure = n
		case "speed":
			tc.Cut.Speed = n
		case "passes":
			tc.Cut.Passes = n
		case "reverse":
			tc.Cut.Reverse = n != 0
		default:
			return fmt.Errorf("%q: use depth, pressure, speed, passes or reverse", key)
		}
	}
	return nil
}

// CutSVG draws the sheet's card outlines with rounded corners, one path per
// card and pass. The SVG is the size of the paper, with 1 user unit to 1 mm.
//
// Each pass cuts every card once before the next pass starts, so that every
// edge gets its first passes while the sheet is whole and holds to the mat.
// Every second pass takes the cards in the reverse order. Each pass starts
// each card at its next corner, so that the blade does not set down and lift
// at the same spot in every pass. With reverse, every second pass cuts each
// card the other way around.
func CutSVG(s *Sheet, passes int, reverse bool) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="%smm" height="%smm" viewBox="0 0 %s %s">
<g id="cut" fill="none" stroke="#ff0000" stroke-width="0.25">
`, num(s.Width), num(s.Height), num(s.Width), num(s.Height))
	for pass := range passes {
		order := make([]int, len(s.Cards))
		for i := range order {
			order[i] = i
		}
		if pass%2 == 1 {
			slices.Reverse(order)
		}
		for _, i := range order {
			fmt.Fprintf(&b, `<path id="pass-%d-card-%d" d="%s"/>`+"\n",
				pass+1, i+1, cardPath(s.Cards[i], s.Radius, pass%4, reverse && pass%2 == 1))
		}
	}
	b.WriteString("</g>\n</svg>\n")
	return []byte(b.String())
}

type point struct{ x, y float64 }

// cutSegment is a straight edge, or a corner arc of the card radius.
type cutSegment struct {
	from, to point
	arc      bool
}

// cardPath gives the SVG path data of one card outline. It starts where the
// arc of corner meets the next edge clockwise: 0 is the top left corner, then
// top right, bottom right and bottom left. ccw cuts it counterclockwise.
func cardPath(c Rect, r float64, corner int, ccw bool) string {
	right, bottom := c.X+c.Width, c.Y+c.Height
	// edges[i] runs clockwise from the end of corner i's arc to the start of
	// the next corner's arc.
	edges := [4][2]point{
		{{c.X + r, c.Y}, {right - r, c.Y}},
		{{right, c.Y + r}, {right, bottom - r}},
		{{right - r, bottom}, {c.X + r, bottom}},
		{{c.X, bottom - r}, {c.X, c.Y + r}},
	}
	var segs []cutSegment
	for j := range 4 {
		i := (corner + j) % 4
		next := edges[(i+1)%4][0]
		segs = append(segs,
			cutSegment{from: edges[i][0], to: edges[i][1]},
			cutSegment{from: edges[i][1], to: next, arc: true})
	}
	sweep := 1
	if ccw {
		slices.Reverse(segs)
		for k := range segs {
			segs[k].from, segs[k].to = segs[k].to, segs[k].from
		}
		sweep = 0
	}
	var d strings.Builder
	fmt.Fprintf(&d, "M %s %s", num(segs[0].from.x), num(segs[0].from.y))
	for _, sg := range segs {
		if sg.arc {
			fmt.Fprintf(
				&d,
				" A %s %s 0 0 %d %s %s",
				num(r),
				num(r),
				sweep,
				num(sg.to.x),
				num(sg.to.y),
			)
		} else {
			fmt.Fprintf(&d, " L %s %s", num(sg.to.x), num(sg.to.y))
		}
	}
	d.WriteString(" Z")
	return d.String()
}

// CutMode selects what mage sorcery:cut sends.
type CutMode int

const (
	// CutSheet finds the registration marks and cuts the cards.
	CutSheet CutMode = iota
	// CutDryRun does everything but send the commands to the cutter.
	CutDryRun
	// CutTest cuts without registration marks, to check the blade settings
	// on a sheet with no marks. The cut lands where the sheet lies on the mat
	// grid.
	CutTest
)

// CutArgs gives the inkscape-silhouette sendto_silhouette.py arguments that
// cut the sheet in svgPath, and write the driver log to logPath.
// After the cut, the cutter returns the mat to the front, where the cut
// started, so that the next cut uses the same origin.
func CutArgs(c *CutConfig, s *Sheet, svgPath, logPath string, mode CutMode) []string {
	flag := func(name string, v any) string { return fmt.Sprintf("--%s=%v", name, v) }
	m := s.Mark
	if c.MarkLength != nil {
		m.Length = *c.MarkLength
	}
	if c.MarkThickness != nil {
		m.Thickness = *c.MarkThickness
	}
	args := []string{
		flag("media", 300), // Custom: use the settings below.
		flag("cuttingmat", c.Mat),
		flag("tool", c.Tool),
		flag("depth", c.Depth),
		flag("pressure", c.Pressure),
		flag("speed", c.Speed),
		// CutSVG writes each pass as its own paths. Keep them in the SVG order.
		flag("multipass", 1),
		flag("reversetoggle", false),
		flag("strategy", "zorder"),
		flag("preview", false),
		flag("wait_done", true),
		flag("logfile", logPath),
		flag("endposition", "start"),
	}
	if mode == CutTest {
		return append(args, svgPath)
	}
	args = append(args,
		flag("x_off", num(c.XOffset)),
		flag("y_off", num(c.YOffset)),
		flag("regmark", true),
		flag("regsearch", true),
		flag("quadregmarks", c.Registration == 4),
		flag("regoriginx", num(m.Inset)),
		flag("regoriginy", num(m.Inset)),
		flag("regwidth", num(s.Width-2*m.Inset)),
		flag("reglength", num(s.Height-2*m.Inset)),
		flag("regmarklength", num(m.Length)),
		flag("regmarkthickness", num(m.Thickness)),
	)
	if c.SearchMarginX != nil {
		args = append(args, flag("regsearchmarginx", num(*c.SearchMarginX)))
	}
	if c.SearchMarginY != nil {
		args = append(args, flag("regsearchmarginy", num(*c.SearchMarginY)))
	}
	if mode == CutDryRun {
		args = append(args, flag("dry_run", true))
	}
	return append(args, svgPath)
}

// PDFSizes gives the --paper_size and --card_size of the create_pdf.py
// arguments, with create_pdf.py's defaults.
func PDFSizes(args []string) (paper, card string) {
	paper, card = "letter", "standard"
	for i, a := range args {
		name, value, hasValue := strings.Cut(a, "=")
		if !hasValue && i+1 < len(args) {
			value = args[i+1]
		}
		switch name {
		case "--paper_size":
			paper = value
		case "--card_size":
			card = value
		}
	}
	return paper, card
}
