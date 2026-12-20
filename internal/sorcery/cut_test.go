package sorcery

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// testLayouts is the part of silhouette-card-maker's layouts.json for
// standard cards on tabloid paper.
const testLayouts = `{
  "ppi": 300,
  "defaults": {
    "card_radius": "3mm",
    "registration": {
      "default": {"inset": "10mm", "thickness": "1mm", "length": "5mm"},
      "borderless": {"inset": "3.5mm", "thickness": "1mm", "length": "5mm"}
    }
  },
  "card_sizes": {"standard": {"width": "63mm", "height": "88mm"}},
  "paper_sizes": {"tabloid": {"width": "17in", "height": "11in", "aliases": ["ansi_b"]}},
  "layouts": {"tabloid": {"standard": {"default": {
    "orientation": "portrait", "version": 5, "num_rows": 4, "num_cols": 4,
    "registration": {"length": "26.84mm"}
  }}}}
}`

// near reports whether two mm values match to the 4 decimals that the
// layout keeps.
func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func testSheet(t *testing.T) *Sheet {
	t.Helper()
	s, err := LayoutSheet([]byte(testLayouts), "tabloid", "standard")
	if err != nil {
		t.Fatalf("LayoutSheet: %v", err)
	}
	return s
}

func TestLayoutSheet(t *testing.T) {
	s := testSheet(t)
	if !near(s.Width, 279.4) || !near(s.Height, 431.8) {
		t.Errorf("paper = %v x %v mm, want 279.4 x 431.8 (portrait)", s.Width, s.Height)
	}
	if len(s.Cards) != 16 {
		t.Fatalf("cards = %d, want 16", len(s.Cards))
	}
	// create_pdf.py puts the first card at (140, 450) px and steps 759 px
	// right and 1054 px down. Cards are 744 x 1039 px.
	for _, tc := range []struct {
		i    int
		want Rect
	}{
		{0, Rect{X: 11.8533, Y: 38.1, Width: 62.992, Height: 87.9687}},
		{1, Rect{X: 76.1153, Y: 38.1, Width: 62.992, Height: 87.9687}},
		{4, Rect{X: 11.8533, Y: 127.3387, Width: 62.992, Height: 87.9687}},
		{15, Rect{X: 204.6393, Y: 305.816, Width: 62.992, Height: 87.9687}},
	} {
		if got := s.Cards[tc.i]; got != tc.want {
			t.Errorf("card %d = %+v, want %+v", tc.i, got, tc.want)
		}
	}
	if !near(s.Radius, 3) {
		t.Errorf("radius = %v, want 3", s.Radius)
	}
	// generate_reg_mark clamps the 26.84 mm layout length to 20 mm.
	if want := (Mark{Inset: 10, Length: 20, Thickness: 1}); s.Mark != want {
		t.Errorf("mark = %+v, want %+v", s.Mark, want)
	}
}

func TestLayoutSheetAlias(t *testing.T) {
	s, err := LayoutSheet([]byte(testLayouts), "ansi_b", "standard")
	if err != nil || len(s.Cards) != 16 {
		t.Errorf("LayoutSheet(ansi_b) = %v, %v; want the tabloid layout", s, err)
	}
}

func TestLayoutSheetUnknownSize(t *testing.T) {
	if _, err := LayoutSheet([]byte(testLayouts), "tabloid", "tarot"); err == nil {
		t.Error("LayoutSheet accepted a card size that layouts.json does not have")
	}
}

func TestCutSVG(t *testing.T) {
	svg := string(CutSVG(testSheet(t), 1, false))
	if !strings.Contains(svg, `width="279.4mm" height="431.8mm" viewBox="0 0 279.4 431.8"`) {
		t.Errorf("CutSVG has the wrong page size:\n%s", svg)
	}
	if n := strings.Count(svg, "<path "); n != 16 {
		t.Errorf("CutSVG has %d paths, want 16", n)
	}
	// The first card starts after its top left corner arc.
	if !strings.Contains(svg, `d="M 14.8533 38.1 L 71.8453 38.1 A 3 3 0 0 1 74.8453 41.1 `) {
		t.Errorf("CutSVG first card path is wrong:\n%s", svg)
	}
}

var svgPath = regexp.MustCompile(`<path id="pass-(\d+)-card-(\d+)" d="M (\S+) (\S+) (.*) Z"/>`)

type cutPath struct {
	pass, card int
	start      string
	body       string
}

func cutPaths(t *testing.T, svg []byte) []cutPath {
	t.Helper()
	var paths []cutPath
	for _, m := range svgPath.FindAllStringSubmatch(string(svg), -1) {
		pass, _ := strconv.Atoi(m[1])
		card, _ := strconv.Atoi(m[2])
		paths = append(paths, cutPath{pass: pass, card: card, start: m[3] + " " + m[4], body: m[5]})
	}
	return paths
}

func TestCutSVGPasses(t *testing.T) {
	s := testSheet(t)
	paths := cutPaths(t, CutSVG(s, 5, true))
	if len(paths) != 5*16 {
		t.Fatalf("CutSVG has %d paths, want %d", len(paths), 5*16)
	}
	c := s.Cards[0]
	r := s.Radius
	right, bottom := c.X+c.Width, c.Y+c.Height
	corners := []string{
		num(c.X+r) + " " + num(c.Y),
		num(right) + " " + num(c.Y+r),
		num(right-r) + " " + num(bottom),
		num(c.X) + " " + num(bottom-r),
	}
	for pass := 1; pass <= 5; pass++ {
		first, last := paths[(pass-1)*16], paths[pass*16-1]
		wantFirst, wantLast := 1, 16
		if pass%2 == 0 {
			wantFirst, wantLast = 16, 1
		}
		if first.pass != pass || first.card != wantFirst || last.card != wantLast {
			t.Errorf("pass %d cuts card %d to card %d, want %d to %d",
				pass, first.card, last.card, wantFirst, wantLast)
		}
		for _, p := range paths[(pass-1)*16 : pass*16] {
			if p.card != 1 {
				continue
			}
			if want := corners[(pass-1)%4]; p.start != want {
				t.Errorf("pass %d starts card 1 at %s, want %s", pass, p.start, want)
			}
			if !strings.HasSuffix(p.body, p.start) {
				t.Errorf("pass %d does not close card 1 at its start: %s", pass, p.body)
			}
			ccw := strings.Contains(p.body, " 0 0 0 ")
			if want := pass%2 == 0; ccw != want {
				t.Errorf("pass %d of card 1 counterclockwise = %v, want %v", pass, ccw, want)
			}
		}
	}
}

func TestCutSVGNoReverse(t *testing.T) {
	for _, p := range cutPaths(t, CutSVG(testSheet(t), 2, false)) {
		if strings.Contains(p.body, " 0 0 0 ") {
			t.Fatalf("pass %d of card %d is counterclockwise without reverse", p.pass, p.card)
		}
	}
}

func testCutConfig() *CutConfig {
	return &CutConfig{
		Registration: 4, Mat: "cameo_12x24", Tool: "autoblade",
		Depth: 7, Pressure: 30, Speed: 5, Passes: 2, XOffset: 0.5,
	}
}

func TestCutArgs(t *testing.T) {
	args := CutArgs(testCutConfig(), testSheet(t), "cut.svg", "cut.log", CutSheet)
	for _, want := range []string{
		"--media=300", "--cuttingmat=cameo_12x24", "--tool=autoblade", "--depth=7",
		"--pressure=30", "--speed=5", "--multipass=1", "--reversetoggle=false", "--strategy=zorder", "--x_off=0.5", "--y_off=0",
		"--regmark=true", "--regsearch=true", "--quadregmarks=true",
		"--regoriginx=10", "--regoriginy=10", "--regwidth=259.4", "--reglength=411.8",
		"--regmarklength=20", "--regmarkthickness=1", "--logfile=cut.log",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("CutArgs has no %s: %v", want, args)
		}
	}
	if slices.Contains(args, "--dry_run=true") {
		t.Errorf("CutArgs(CutSheet) is a dry run: %v", args)
	}
	if args[len(args)-1] != "cut.svg" {
		t.Errorf("CutArgs does not end with the SVG: %v", args)
	}
}

func TestCutArgsModes(t *testing.T) {
	dry := CutArgs(testCutConfig(), testSheet(t), "cut.svg", "cut.log", CutDryRun)
	if !slices.Contains(dry, "--dry_run=true") {
		t.Errorf("CutArgs(CutDryRun) = %v, want --dry_run=true", dry)
	}
	test := CutArgs(testCutConfig(), testSheet(t), "cut.svg", "cut.log", CutTest)
	if slices.Contains(test, "--regmark=true") || slices.Contains(test, "--testcut=true") {
		t.Errorf("CutArgs(CutTest) = %v, want the SVG cut without marks", test)
	}
}

func TestPDFSizes(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		paper, card string
	}{
		{nil, "letter", "standard"},
		{[]string{"--paper_size", "tabloid"}, "tabloid", "standard"},
		{[]string{"--card_size=poker", "--paper_size=a4"}, "a4", "poker"},
	} {
		if paper, card := PDFSizes(tc.args); paper != tc.paper || card != tc.card {
			t.Errorf("PDFSizes(%v) = %s, %s; want %s, %s", tc.args, paper, card, tc.paper, tc.card)
		}
	}
}

func TestParseConfigCut(t *testing.T) {
	cfg, err := ParseConfig([]byte(`
[cut]
registration = 4
mat = "cameo_12x24"
tool = "autoblade"
depth = 7
pressure = 30
speed = 5
passes = 2
`))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	if cfg.Cut == nil || cfg.Cut.Registration != 4 || cfg.Cut.Passes != 2 {
		t.Errorf("cut = %+v", cfg.Cut)
	}
}

func TestParseConfigRejectsBadCut(t *testing.T) {
	for _, toml := range []string{
		"[cut]\nregistration = 5\nmat = \"m\"\ntool = \"t\"\npressure = 1\nspeed = 1\npasses = 1\n",
		"[cut]\nregistration = 4\n",
		"[cut]\nregistration = 4\nmat = \"m\"\ntool = \"t\"\npressure = 1\nspeed = 1\npasses = 1\ncorner_radius = 0.0\n",
		"[cut]\nregistration = 4\nmat = \"m\"\ntool = \"t\"\npressure = 1\nspeed = 1\npasses = 1\ncorner_radius = 20.0\n",
		"[pdf]\nargs = [\"--registration\", \"4\"]\n",
		"[pdf]\nargs = [\"--specialty=a4-commander\"]\n",
	} {
		if _, err := ParseConfig([]byte(toml)); err == nil {
			t.Errorf("ParseConfig accepted:\n%s", toml)
		}
	}
}

func TestPDFArgsRegistration(t *testing.T) {
	args, err := PDFArgs(NewPaths(t.TempDir()), "r1", &Config{Cut: testCutConfig()})
	if err != nil {
		t.Fatalf("PDFArgs: %v", err)
	}
	i := slices.Index(args, "--registration")
	if i < 0 || i+1 >= len(args) || args[i+1] != "4" {
		t.Errorf("PDFArgs = %v, want --registration 4", args)
	}
}

func TestSheetSlot(t *testing.T) {
	s := testSheet(t)
	one, err := s.Slot(16)
	if err != nil {
		t.Fatalf("Slot(16): %v", err)
	}
	if len(one.Cards) != 1 || one.Cards[0] != s.Cards[15] || len(s.Cards) != 16 {
		t.Errorf("Slot(16) = %+v, want only the last card, and the sheet unchanged", one.Cards)
	}
	for _, n := range []int{0, 17} {
		if _, err := s.Slot(n); err == nil {
			t.Errorf("Slot(%d) accepted a slot that does not exist", n)
		}
	}
}

func TestCutArgsEnd(t *testing.T) {
	// Every cut returns the mat to the front, where it started.
	for _, mode := range []CutMode{CutSheet, CutDryRun, CutTest} {
		args := CutArgs(testCutConfig(), testSheet(t), "cut.svg", "cut.log", mode)
		if !slices.Contains(args, "--endposition=start") ||
			slices.ContainsFunc(args, func(a string) bool {
				return strings.HasPrefix(a, "--end_offset")
			}) {
			t.Errorf("CutArgs(mode %d) = %v, want the mat back at the start", mode, args)
		}
	}
}

func TestParseTestCuts(t *testing.T) {
	base := testCutConfig()
	cuts, err := ParseTestCuts("2:pressure=25,passes=4 3", base)
	if err != nil {
		t.Fatalf("ParseTestCuts: %v", err)
	}
	if len(cuts) != 2 {
		t.Fatalf("ParseTestCuts = %+v, want 2 cuts", cuts)
	}
	if c := cuts[0]; c.Slot != 2 || c.Cut.Pressure != 25 || c.Cut.Passes != 4 ||
		c.Cut.Depth != base.Depth {
		t.Errorf("cut 0 = %+v, want slot 2 with pressure 25 and 4 passes", c)
	}
	if c := cuts[1]; c.Slot != 3 || c.Cut != *base {
		t.Errorf("cut 1 = %+v, want slot 3 with the [cut] settings", c)
	}
	if base.Pressure != 30 {
		t.Errorf("ParseTestCuts changed the base settings: %+v", base)
	}
}

func TestParseTestCutsRejects(t *testing.T) {
	for _, spec := range []string{"", "x", "2 2", "2:force=3", "2:pressure", "2:pressure=0"} {
		if _, err := ParseTestCuts(spec, testCutConfig()); err == nil {
			t.Errorf("ParseTestCuts accepted %q", spec)
		}
	}
}

func TestTestCutReverse(t *testing.T) {
	cuts, err := ParseTestCuts("7:reverse=1", testCutConfig())
	if err != nil {
		t.Fatalf("ParseTestCuts: %v", err)
	}
	if !cuts[0].Cut.Reverse {
		t.Errorf("cut = %+v, want reverse", cuts[0])
	}
	// CutSVG writes the reversed passes, so the driver must not reverse them again.
	args := CutArgs(&cuts[0].Cut, testSheet(t), "cut.svg", "cut.log", CutTest)
	if !slices.Contains(args, "--reversetoggle=false") {
		t.Errorf("CutArgs = %v, want --reversetoggle=false", args)
	}
	svg := string(CutSVG(testSheet(t), cuts[0].Cut.Passes, cuts[0].Cut.Reverse))
	if !strings.Contains(svg, " 0 0 0 ") {
		t.Error("CutSVG does not reverse the second pass with reverse=1")
	}
}

func TestCutArgsSearchMargin(t *testing.T) {
	c := testCutConfig()
	hasMargin := func(args []string) bool {
		return slices.ContainsFunc(args, func(a string) bool {
			return strings.HasPrefix(a, "--regsearchmargin")
		})
	}
	if hasMargin(CutArgs(c, testSheet(t), "cut.svg", "cut.log", CutSheet)) {
		t.Error("CutArgs sends a search margin without cut.search_margin")
	}
	x, y := -5.0, -10.0
	c.SearchMarginX, c.SearchMarginY = &x, &y
	args := CutArgs(c, testSheet(t), "cut.svg", "cut.log", CutSheet)
	if !slices.Contains(args, "--regsearchmarginx=-5") ||
		!slices.Contains(args, "--regsearchmarginy=-10") {
		t.Errorf("CutArgs = %v, want --regsearchmarginx=-5 and --regsearchmarginy=-10", args)
	}
	if hasMargin(CutArgs(c, testSheet(t), "cut.svg", "cut.log", CutTest)) {
		t.Error("CutArgs(CutTest) sends a search margin, but a test cut has no marks")
	}
}

func TestCutArgsMarkSize(t *testing.T) {
	c := testCutConfig()
	thickness := 0.5
	c.MarkThickness = &thickness
	s := testSheet(t)
	args := CutArgs(c, s, "cut.svg", "cut.log", CutSheet)
	if !slices.Contains(args, "--regmarkthickness=0.5") ||
		!slices.Contains(args, "--regmarklength=20") {
		t.Errorf("CutArgs = %v, want thickness 0.5 and the printed length 20", args)
	}
	if !near(s.Mark.Thickness, 1) {
		t.Errorf("CutArgs changed the sheet: mark = %+v", s.Mark)
	}
}

func TestSheetWithout(t *testing.T) {
	s := testSheet(t)
	rest, err := s.Without([]int{1, 16})
	if err != nil {
		t.Fatalf("Without: %v", err)
	}
	if len(rest.Cards) != 14 || rest.Cards[0] != s.Cards[1] || rest.Cards[13] != s.Cards[14] {
		t.Errorf(
			"Without(1, 16) = %d cards from %+v, want slots 2 to 15",
			len(rest.Cards),
			rest.Cards[0],
		)
	}
	if len(s.Cards) != 16 {
		t.Errorf("Without changed the sheet: %d cards", len(s.Cards))
	}
	if _, err := s.Without([]int{17}); err == nil {
		t.Error("Without accepted slot 17")
	}
	all := make([]int, 16)
	for i := range all {
		all[i] = i + 1
	}
	if _, err := s.Without(all); err == nil {
		t.Error("Without accepted a skip of every slot")
	}
}

func TestCutConfigApplyTo(t *testing.T) {
	s := testSheet(t)
	c := testCutConfig()
	if got := c.ApplyTo(s); !near(got.Radius, 3) {
		t.Errorf("radius with no corner_radius = %v, want the layout 3", got.Radius)
	}
	r := 4.8
	c.CornerRadius = &r
	got := c.ApplyTo(s)
	if !near(got.Radius, 4.8) || !near(s.Radius, 3) {
		t.Errorf(
			"radius = %v, layout radius = %v; want 4.8 and an unchanged 3",
			got.Radius,
			s.Radius,
		)
	}
	if !strings.Contains(string(CutSVG(got, 1, false)), " A 4.8 4.8 0 0 1 ") {
		t.Error("CutSVG does not cut the corner_radius")
	}
}
