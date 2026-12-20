//go:build mage

// card-proxies tasks. Run `mage -l` to list them, and
// `mage ci:fix && mage ci:check` before calling work done.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	// mage:import ci
	_ "github.com/dmikalova/project-standards/ci"
	"github.com/magefile/mage/mg"

	"github.com/dmikalova/card-proxies/internal/labels"
	"github.com/dmikalova/card-proxies/internal/ptouch"
	"github.com/dmikalova/card-proxies/internal/sorcery"
)

const (
	// silhouetteEnv is the path of the silhouette-card-maker checkout.
	silhouetteEnv = "SILHOUETTE_CARD_MAKER"
	// cutterEnv is the path of the inkscape-silhouette checkout.
	cutterEnv = "INKSCAPE_SILHOUETTE"
	// runIDFormat names run directories so that the newest sorts last.
	runIDFormat = "2006-01-02-1504"
)

// Sorcery holds the Sorcery: Contested Realm proxy tasks.
type Sorcery mg.Namespace

// Catalog downloads the public card catalog into data/sorcery/cards.json.
func (Sorcery) Catalog(ctx context.Context) error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	if err := sorcery.UpdateCatalog(ctx, httpClient(), p); err != nil {
		return err
	}
	fmt.Printf("Wrote %s. Commit it.\n", p.Catalog())
	return nil
}

// Plan prints what the next run prints. It downloads and changes nothing.
func (Sorcery) Plan() error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	planned, err := sorcery.Plan(p)
	if err != nil {
		return err
	}
	report := sorcery.Report{Entries: planned.Entries, OwnedFrom: planned.OwnedFrom}
	return report.Write(os.Stdout)
}

// Stage downloads the card images of the next run and writes the run to
// runs/sorcery/<date-time>/.
func (Sorcery) Stage(ctx context.Context) error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	id := time.Now().Format(runIDFormat)
	staged, err := sorcery.StageRun(ctx, httpClient(), p, id)
	if err != nil {
		return err
	}
	report := sorcery.Report{
		Entries:   staged.Entries,
		Images:    staged.Images,
		OwnedFrom: staged.OwnedFrom,
		Staged:    true,
		Backs:     staged.Backs,
	}
	if err := report.Write(os.Stdout); err != nil {
		return err
	}
	if staged.Pruned > 0 {
		fmt.Printf("\nRemoved %d cached images that the run does not use.\n", staged.Pruned)
	}
	fmt.Printf("\nStaged run %s in %s. Next: mage sorcery:pdf\n", id, staged.Dir)
	return nil
}

// PDF runs silhouette-card-maker's create_pdf.py on the newest staged run.
func (Sorcery) PDF(ctx context.Context) error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	id, err := sorcery.LatestRun(p)
	if err != nil {
		return err
	}
	cfg, err := sorcery.LoadConfig(p)
	if err != nil {
		return err
	}
	args, err := sorcery.PDFArgs(p, id, cfg)
	if err != nil {
		return err
	}
	dir, python, err := silhouetteCardMaker()
	if err != nil {
		return err
	}
	if err := sorcery.WriteOffset(dir, cfg); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, python, append([]string{"create_pdf.py"}, args...)...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	fmt.Printf("%s %s\n", python, strings.Join(cmd.Args[1:], " "))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("create_pdf.py: %w", err)
	}
	if slices.Contains(args, "--only_fronts") {
		fmt.Printf("\nPrint and cut it, then run mage sorcery:record.\n")
		return nil
	}
	fronts, backs, err := sorcery.SplitPDF(ctx, p, id)
	if err != nil {
		return err
	}
	fmt.Printf(
		"\nFor a hand duplex, print all of %s, flip the stack, then print %s.\n"+
			"Cut it, then run mage sorcery:record.\n",
		fronts,
		backs,
	)
	return nil
}

// TCGplayer maps the Alpha and Beta printings to their sharper TCGplayer
// images in data/sorcery/tcgplayer.json.
func (Sorcery) TCGplayer(ctx context.Context) error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	unmatched, err := sorcery.UpdateTCGplayer(ctx, httpClient(), p)
	if err != nil {
		return err
	}
	if len(unmatched) > 0 {
		fmt.Printf(
			"No TCGplayer product, so these use the official image:\n  %s\n",
			strings.Join(unmatched, "\n  "),
		)
	}
	fmt.Printf("Wrote %s. Commit it.\n", p.TCGplayer())
	return nil
}

// Cut cuts one printed sheet. Put the sheet on the
// mat and load the mat first. The cutter finds the registration marks, cuts
// the cards with the [cut] settings in proxies.toml, then returns the mat to
// the front. Run it once for each sheet.
func (Sorcery) Cut(ctx context.Context) error {
	return cut(ctx, sorcery.CutSheet, 0)
}

// CutSlot finds the registration marks, then cuts only card slot 1 to 16 of
// the sheet, to check that the cut lines up with the print. Slot 1 is at the
// top left; slots count left to right, then top to bottom.
func (Sorcery) CutSlot(ctx context.Context, slot int) error {
	return cut(ctx, sorcery.CutSheet, slot)
}

// CutExcept finds the registration marks, then cuts every card slot but the
// ones in skip, such as "1 16" for slots that a sorcery:cutSlot check already
// cut.
func (Sorcery) CutExcept(ctx context.Context, skip string) error {
	var slots []int
	for _, word := range strings.Fields(skip) {
		n, err := strconv.Atoi(word)
		if err != nil {
			return fmt.Errorf("slot %q is not a number", word)
		}
		slots = append(slots, n)
	}
	if len(slots) == 0 {
		return errors.New(`give the slots to skip, such as "1" or "1 16"`)
	}
	p, cfg, err := cutConfig()
	if err != nil {
		return err
	}
	sheet, err := cutSheet(cfg, 0)
	if err != nil {
		return err
	}
	rest, err := sheet.Without(slots)
	if err != nil {
		return err
	}
	return sendCut(ctx, cfg.Cut, rest, cutDir(p), "cut-except", sorcery.CutSheet)
}

// CutDryRun does everything that sorcery:cut does but send the commands to
// the cutter. Read the commands in cut.log in the run directory. It does not
// check the registration marks: use sorcery:findMarks for that.
func (Sorcery) CutDryRun(ctx context.Context) error {
	return cut(ctx, sorcery.CutDryRun, 0)
}

// TestCut cuts card slots without registration marks, to check the blade
// settings on a sheet with no marks, such as "9:reverse=1". Each slot can
// change depth, pressure, speed, passes and reverse from [cut]. The mat
// returns to the front after each slot. Put the sheet at the top left of the
// mat grid.
func (Sorcery) TestCut(ctx context.Context, series string) error {
	p, cfg, err := cutConfig()
	if err != nil {
		return err
	}
	cuts, err := sorcery.ParseTestCuts(series, cfg.Cut)
	if err != nil {
		return err
	}
	for _, tc := range cuts {
		sheet, err := cutSheet(cfg, tc.Slot)
		if err != nil {
			return err
		}
		fmt.Printf("\nSlot %d: depth %d, pressure %d, speed %d, passes %d\n",
			tc.Slot, tc.Cut.Depth, tc.Cut.Pressure, tc.Cut.Speed, tc.Cut.Passes)
		name := fmt.Sprintf("test-cut-%d", tc.Slot)
		if err := sendCut(ctx, &tc.Cut, sheet, p.Runs, name, sorcery.CutTest); err != nil {
			return err
		}
	}
	return nil
}

// FindMarks sends a cut with no cut lines: the cutter looks for the
// registration marks, then stops. The blade does not touch the sheet. Use it
// to check that the cutter finds the marks of a printed sheet.
func (Sorcery) FindMarks(ctx context.Context) error {
	p, cfg, err := cutConfig()
	if err != nil {
		return err
	}
	sheet, err := cutSheet(cfg, 0)
	if err != nil {
		return err
	}
	empty := *sheet
	empty.Cards = nil
	fmt.Printf("Looking for %d registration marks. "+
		"If it finds them, the driver ends with \"done\" and a bbox of 0 points, because there is nothing to cut.\n",
		cfg.Cut.Registration)
	return sendCut(ctx, cfg.Cut, &empty, cutDir(p), "find-marks", sorcery.CutSheet)
}

// cut sends the cut lines to the cutter: all the cards, or only one slot if
// slot is not 0.
func cut(ctx context.Context, mode sorcery.CutMode, slot int) error {
	p, cfg, err := cutConfig()
	if err != nil {
		return err
	}
	sheet, err := cutSheet(cfg, slot)
	if err != nil {
		return err
	}
	name := "cut"
	if slot != 0 {
		name = fmt.Sprintf("cut-slot-%d", slot)
	}
	return sendCut(ctx, cfg.Cut, sheet, cutDir(p), name, mode)
}

// cutDir is where a cut writes its SVG and log: the newest run, or the runs
// directory if there is no run. The cut lines come from the layout, not the
// run, so a sheet from a deleted run can still be cut.
func cutDir(p sorcery.Paths) string {
	if id, err := sorcery.LatestRun(p); err == nil {
		return p.Run(id)
	}
	return p.Runs
}

// registrationEnv overrides cut.registration for one command, such as for a
// sheet that was printed with the other pattern.
const registrationEnv = "SORCERY_REGISTRATION"

func cutConfig() (sorcery.Paths, *sorcery.Config, error) {
	p, err := projectPaths()
	if err != nil {
		return p, nil, err
	}
	cfg, err := sorcery.LoadConfig(p)
	if err != nil {
		return p, nil, err
	}
	if cfg.Cut == nil {
		return p, nil, fmt.Errorf("add a [cut] table to %s", p.Config())
	}
	if v := os.Getenv(registrationEnv); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || (n != 3 && n != 4) {
			return p, nil, fmt.Errorf("%s is %q: use 3 or 4", registrationEnv, v)
		}
		fmt.Printf("%s=%d: looking for %d registration marks, not %d.\n",
			registrationEnv, n, n, cfg.Cut.Registration)
		cfg.Cut.Registration = n
	}
	return p, cfg, nil
}

// sendCut writes the sheet to dir/name.svg and sends it to the cutter, with
// the driver log in dir/name.log.
func sendCut(
	ctx context.Context,
	c *sorcery.CutConfig,
	sheet *sorcery.Sheet,
	dir, name string,
	mode sorcery.CutMode,
) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("make %s: %w", dir, err)
	}
	svg := filepath.Join(dir, name+".svg")
	if err := os.WriteFile(svg, sorcery.CutSVG(sheet, c.Passes, c.Reverse), 0o644); err != nil {
		return fmt.Errorf("write the cut lines: %w", err)
	}
	driver, python, err := inkscapeSilhouette()
	if err != nil {
		return err
	}
	args := sorcery.CutArgs(c, sheet, svg, filepath.Join(dir, name+".log"), mode)
	cmd := exec.CommandContext(ctx, python, append([]string{"sendto_silhouette.py"}, args...)...)
	cmd.Dir = driver
	// The driver runs "inkscape --version" for its log. macOS stops that
	// launch of the app from a terminal and says that Inkscape is damaged.
	// A command that does not exist makes inkex skip the call.
	cmd.Env = append(os.Environ(), "INKSCAPE_COMMAND=inkscape-not-used-to-cut")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	fmt.Printf("%s %s\n", python, strings.Join(cmd.Args[1:], " "))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sendto_silhouette.py: %w", err)
	}
	return nil
}

// cutSheet lays out the sheet of the PDF flags from the silhouette-card-maker
// layouts: all the cards, or only one slot if slot is not 0.
func cutSheet(cfg *sorcery.Config, slot int) (*sorcery.Sheet, error) {
	scm, _, err := silhouetteCardMaker()
	if err != nil {
		return nil, err
	}
	layouts, err := os.ReadFile(filepath.Join(scm, "assets", "layouts.json"))
	if err != nil {
		return nil, fmt.Errorf("read the silhouette-card-maker layouts: %w", err)
	}
	paper, card := sorcery.PDFSizes(cfg.PDF.Args)
	sheet, err := sorcery.LayoutSheet(layouts, paper, card)
	if err != nil {
		return nil, err
	}
	sheet = cfg.Cut.ApplyTo(sheet)
	if slot == 0 {
		return sheet, nil
	}
	return sheet.Slot(slot)
}

// inkscapeSilhouette finds the inkscape-silhouette checkout and the Python of
// its venv.
func inkscapeSilhouette() (dir, python string, err error) {
	dir = os.Getenv(cutterEnv)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("find the home directory: %w", err)
		}
		dir = filepath.Join(home, "Code", "github.com", "fablabnbg", "inkscape-silhouette")
	}
	python = filepath.Join(dir, "venv", "bin", "python")
	if _, err := os.Stat(python); errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf(
			"%s does not exist: set %s to the inkscape-silhouette checkout, "+
				"and make its venv as docs/printing.md says",
			python,
			cutterEnv,
		)
	}
	return dir, python, nil
}

// Run stages the next run and makes its PDF.
func (Sorcery) Run(ctx context.Context) {
	mg.SerialCtxDeps(ctx, Sorcery.Stage, Sorcery.PDF)
}

// Record adds the newest staged run to data/sorcery/printed.json. Run it
// after the run is printed and cut, so that the next run skips those cards.
func (Sorcery) Record() error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	id, err := sorcery.LatestRun(p)
	if err != nil {
		return err
	}
	if err := sorcery.RecordRun(p, id); err != nil {
		return err
	}
	fmt.Printf("Recorded run %s in %s. Commit it.\n", id, p.Ledger())
	return nil
}

// RecordFirst adds the first copies of the newest staged run, in PDF order, to
// data/sorcery/printed.json. Use it when only some sheets are printed and cut,
// for example 16 for the first tabloid sheet. Then stage a new run.
func (Sorcery) RecordFirst(copies int) error {
	p, err := projectPaths()
	if err != nil {
		return err
	}
	id, err := sorcery.LatestRun(p)
	if err != nil {
		return err
	}
	ledgerID, err := sorcery.RecordFirst(p, id, copies)
	if err != nil {
		return err
	}
	fmt.Printf(
		"Recorded %s in %s. Commit it, then run mage sorcery:stage.\n",
		ledgerID,
		p.Ledger(),
	)
	return nil
}

// labelsDir holds the label previews and print job. It is not in the runs of
// the game, so that it never is the newest run.
const labelsDir = "runs/labels"

// printerEnv is the P-touch CUBE Plus: its Bluetooth serial port, such as
// /dev/cu.PT-P710BT1234, or the name of a CUPS queue.
const printerEnv = "PTOUCH_PRINTER"

// Labels renders the storage box labels of data/sorcery/labels.toml to
// runs/labels/: a preview of each label, labels.png with all of them, and the
// print job labels.bin. First it splits the large cost ranges by the cards of
// the collection, and shows the copies of each range. It prints no labels.
func (Sorcery) Labels() error {
	_, parts, err := loadLabels()
	if err != nil {
		return err
	}
	for _, part := range parts {
		fmt.Printf("%-10s %-7s %4d copies\n", part.Name, part.Range, part.Copies)
	}
	job, err := labelJob(func(tags []labels.Tag) ([]labels.Tag, error) { return tags, nil })
	if err != nil {
		return err
	}
	if err := job.WritePreviews(labelsDir); err != nil {
		return err
	}
	data, err := job.Raster()
	if err != nil {
		return err
	}
	bin := filepath.Join(labelsDir, "labels.bin")
	if err := os.WriteFile(bin, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", bin, err)
	}
	fmt.Printf(
		"Wrote %d labels of %d mm tape, %.0f mm long, to %s. See %s.\n",
		len(
			job.Images,
		),
		job.Tape.MM,
		job.LengthMM(),
		labelsDir,
		filepath.Join(labelsDir, "labels.png"),
	)
	return nil
}

// PrintLabels prints the labels whose text has filter, such as "Minions" or
// "Sites - A-D", or several parts separated by ";", or every label for "all",
// on the P-touch CUBE Plus. It finds the Bluetooth port of a paired printer,
// or set PTOUCH_PRINTER.
func (Sorcery) PrintLabels(filter string) error {
	return printLabels(func(tags []labels.Tag) ([]labels.Tag, error) {
		return labels.Select(tags, filter)
	})
}

// LabelPrinter adds the CUPS queue of the P-touch CUBE Plus on USB, which
// sorcery:printLabels then finds. Connect the printer and turn it on first.
func (Sorcery) LabelPrinter() error {
	queue, err := ptouch.AddQueue()
	if err != nil {
		return err
	}
	fmt.Printf("Added the CUPS queue %s. Next: mage sorcery:testLabels\n", queue)
	return nil
}

// TestLabels prints 3 labels in one chain: the first label of the first,
// a middle and the last [[label]] in labels.toml. Use it to check the
// connection, the tape, the print direction and the cuts between labels.
func (Sorcery) TestLabels() error {
	return printLabels(func(tags []labels.Tag) ([]labels.Tag, error) {
		return labels.Sample(tags, 3), nil
	})
}

// printLabels prints one job for each tape color. Before each job, it asks
// for the tape and waits for Enter.
func printLabels(pick func([]labels.Tag) ([]labels.Tag, error)) error {
	job, err := labelJob(pick)
	if err != nil {
		return err
	}
	printer := os.Getenv(printerEnv)
	if printer == "" {
		if printer, err = ptouch.FindPrinter(); err != nil {
			return err
		}
	}
	in := bufio.NewReader(os.Stdin)
	parts := job.ByTape()
	for i, part := range parts {
		fmt.Printf("\n[%d/%d] %s:\n", i+1, len(parts), part.Tags[0].Tape())
		for _, t := range part.Tags {
			fmt.Printf("  %s\n", t)
		}
		stop, err := printTape(in, printer, part)
		if err != nil || stop {
			return err
		}
	}
	fmt.Println("\nDone.")
	return nil
}

// printTape asks for the tape of the job, prints it, and prints it again
// for each r. It reports whether the user typed q to stop.
func printTape(in *bufio.Reader, printer string, part *labels.Job) (stop bool, err error) {
	tape := part.Tags[0].Tape()
	answer, err := ask(in, fmt.Sprintf(
		"Load the %s (%d mm), then press Enter. Type s to skip, q to stop: ", tape, part.Tape.MM))
	if err != nil || answer == "q" || answer == "s" {
		return answer == "q", err
	}
	data, err := part.Raster()
	if err != nil {
		return false, err
	}
	for {
		fmt.Printf("Printing on %s...\n", printer)
		if err := ptouch.Send(printer, data); err != nil {
			return false, err
		}
		answer, err := ask(in, fmt.Sprintf(
			"Type r to reprint the %s, q to stop, or press Enter to go on: ", tape))
		if err != nil || answer != "r" {
			return answer == "q", err
		}
	}
}

// ask prints the prompt and gives the answer in lower case.
func ask(in *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	answer, err := in.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read the answer: %w", err)
	}
	return strings.ToLower(strings.TrimSpace(answer)), nil
}

func labelJob(pick func([]labels.Tag) ([]labels.Tag, error)) (*labels.Job, error) {
	cfg, _, err := loadLabels()
	if err != nil {
		return nil, err
	}
	tags, err := pick(cfg.Tags())
	if err != nil {
		return nil, err
	}
	return labels.NewJob(cfg, tags)
}

func projectPaths() (sorcery.Paths, error) {
	root, err := os.Getwd()
	if err != nil {
		return sorcery.Paths{}, fmt.Errorf("find the project root: %w", err)
	}
	return sorcery.NewPaths(root), nil
}

func httpClient() *http.Client {
	return &http.Client{Timeout: time.Minute}
}

// silhouetteCardMaker finds the silhouette-card-maker checkout and the Python
// of its venv.
func silhouetteCardMaker() (dir, python string, err error) {
	dir = os.Getenv(silhouetteEnv)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("find the home directory: %w", err)
		}
		dir = filepath.Join(home, "Code", "github.com", "Alan-Cha", "silhouette-card-maker")
	}
	python = filepath.Join(dir, "venv", "bin", "python")
	if _, err := os.Stat(python); errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf(
			"%s does not exist: set %s to the silhouette-card-maker checkout, "+
				"and make its venv as its README says",
			python,
			silhouetteEnv,
		)
	}
	return dir, python, nil
}

// loadLabels reads labels.toml and splits its large cost ranges by the cards
// of the collection.
func loadLabels() (*labels.Config, []labels.Part, error) {
	p, err := projectPaths()
	if err != nil {
		return nil, nil, err
	}
	cfg, err := labels.Load(p.Labels())
	if err != nil {
		return nil, nil, err
	}
	collection, err := sorcery.Collection(p)
	if err != nil {
		return nil, nil, err
	}
	cards := make([]labels.Card, len(collection))
	for i, c := range collection {
		cards[i] = labels.Card{Name: c.Name, Type: c.Type, Cost: c.Cost, Copies: c.Copies}
	}
	return cfg, cfg.Split(cards), nil
}
