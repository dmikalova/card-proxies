package sorcery

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// PDF files in a run directory. create_pdf.py writes the duplex PDF, with
// the front and back pages of each sheet in turn. SplitPDF writes the other
// two for a hand duplex.
const (
	pdfName       = "sorcery.pdf"
	frontsPDFName = "sorcery-fronts.pdf"
	backsPDFName  = "sorcery-backs.pdf"
)

// PDF is the duplex PDF of a run.
func (p Paths) PDF(id string) string { return filepath.Join(p.Run(id), pdfName) }

// SplitPDF writes the odd pages of the run's PDF to the fronts PDF and the
// even pages to the backs PDF. It returns the two paths.
func SplitPDF(ctx context.Context, p Paths, id string) (fronts, backs string, err error) {
	in := p.PDF(id)
	fronts = filepath.Join(p.Run(id), frontsPDFName)
	backs = filepath.Join(p.Run(id), backsPDFName)
	conf := model.NewDefaultConfiguration()
	if err := api.TrimFile(ctx, in, fronts, []string{"odd"}, conf); err != nil {
		return "", "", fmt.Errorf("write the fronts PDF: %w", err)
	}
	if err := api.TrimFile(ctx, in, backs, []string{"even"}, conf); err != nil {
		return "", "", fmt.Errorf("write the backs PDF: %w", err)
	}
	return fronts, backs, nil
}

// PDFOrder lists the printing of each card copy of a staged run, in the
// order of the PDF.
func PDFOrder(runDir string) ([]string, error) {
	fronts, err := readNames(filepath.Join(runDir, frontDir))
	if err != nil {
		return nil, err
	}
	doubleSided, err := readNames(filepath.Join(runDir, doubleSidedDir))
	if err != nil {
		return nil, err
	}
	// create_pdf.py lays out the single-sided cards first, then the
	// double-sided cards, each in natural sort order. The zero-padded index
	// makes the plain sort the same.
	names := slices.DeleteFunc(fronts, func(n string) bool {
		return slices.Contains(doubleSided, n)
	})
	names = append(names, doubleSided...)
	order := make([]string, 0, len(names))
	for _, n := range names {
		printing, err := printingOfCopy(n)
		if err != nil {
			return nil, err
		}
		order = append(order, printing)
	}
	return order, nil
}

// readNames returns the sorted file names in dir, or none if dir does not
// exist.
func readNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

// printingOfCopy returns the printing of a staged copy name, which Stage
// writes as <index>-<printing>-<copy>.png.
func printingOfCopy(name string) (string, error) {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	_, rest, ok := strings.Cut(stem, "-")
	i := strings.LastIndex(rest, "-")
	if !ok || i <= 0 {
		return "", fmt.Errorf("%s is not a staged card copy", name)
	}
	return rest[:i], nil
}

// RecordFirst adds the first copies of a run, in PDF order, to the ledger.
// Use it when only some sheets of a run are printed and cut. The ledger run
// ID is the run ID with a suffix, which it returns. Stage again before the
// next PDF, so that the new run skips these cards.
func RecordFirst(p Paths, id string, copies int) (string, error) {
	data, err := os.ReadFile(filepath.Join(p.Run(id), planName))
	if err != nil {
		return "", fmt.Errorf("read the plan of run %s: %w", id, err)
	}
	entries, err := ParsePlan(data)
	if err != nil {
		return "", err
	}
	order, err := PDFOrder(p.Run(id))
	if err != nil {
		return "", err
	}
	if copies < 1 || copies > len(order) {
		return "", fmt.Errorf("run %s has %d copies; record 1 to %d", id, len(order), len(order))
	}
	counts := make(map[string]int)
	for _, printing := range order[:copies] {
		counts[printing]++
	}
	for i := range entries {
		entries[i].Print = counts[entries[i].Printing]
	}
	ledger, err := loadLedger(p)
	if err != nil {
		return "", err
	}
	if ledger.HasRun(id) {
		return "", fmt.Errorf("run %s is already in the ledger: stage a new run", id)
	}
	ledgerID := fmt.Sprintf("%s-first-%d", id, copies)
	if err := ledger.Record(ledgerID, entries); err != nil {
		return "", err
	}
	out, err := ledger.Marshal()
	if err != nil {
		return "", err
	}
	return ledgerID, writeFileAtomic(p.Ledger(), out)
}
