package sorcery

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// testPDF is a PDF with one page per width, so that a test can tell the
// pages apart.
func testPDF(widths ...int) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := ""
	for i := range widths {
		kids += fmt.Sprintf("%d 0 R ", i+3)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(widths)))
	for _, w := range widths {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d 100] >>", w))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(
		&b,
		"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(offsets)+1,
		xref,
	)
	return b.Bytes()
}

func pageWidths(t *testing.T, path string) []int {
	t.Helper()
	dims, err := api.PageDimsFile(t.Context(), path)
	if err != nil {
		t.Fatalf("PageDimsFile %s: %v", path, err)
	}
	widths := make([]int, 0, len(dims))
	for _, d := range dims {
		widths = append(widths, int(d.Width))
	}
	return widths
}

func TestSplitPDF(t *testing.T) {
	p := NewPaths(t.TempDir())
	writeFile(t, p.PDF("r1"), testPDF(101, 102, 103, 104))

	fronts, backs, err := SplitPDF(t.Context(), p, "r1")
	if err != nil {
		t.Fatalf("SplitPDF: %v", err)
	}
	if got := pageWidths(t, fronts); !slices.Equal(got, []int{101, 103}) {
		t.Errorf("fronts pages = %v, want the odd pages", got)
	}
	if got := pageWidths(t, backs); !slices.Equal(got, []int{102, 104}) {
		t.Errorf("backs pages = %v, want the even pages", got)
	}
}

func TestPrintingOfCopy(t *testing.T) {
	got, err := printingOfCopy("012-004-sir_galahad-b-s-3.png")
	if err != nil || got != "004-sir_galahad-b-s" {
		t.Errorf("printingOfCopy = %q, %v", got, err)
	}
	if _, err := printingOfCopy("spellbook.png"); err == nil {
		t.Error("printingOfCopy accepted a name that is not a staged copy")
	}
}

// stagedRun writes a run with two single-sided copies of Sir Galahad, a
// double-sided Vesuvius, and a plan for them.
func stagedRun(t *testing.T, p Paths, id string) {
	t.Helper()
	dir := p.Run(id)
	for _, name := range []string{
		"001-002-vesuvius-b-s-1.png",
		"002-004-sir_galahad-b-s-1.png",
		"002-004-sir_galahad-b-s-2.png",
	} {
		writeFile(t, filepath.Join(dir, frontDir, name), []byte("png"))
	}
	writeFile(t, filepath.Join(dir, doubleSidedDir, "001-002-vesuvius-b-s-1.png"), []byte("png"))
	plan, err := MarshalPlan([]Entry{
		{CardID: "vesuvius", Name: "Vesuvius", Printing: "002-vesuvius-b-s", Print: 1},
		{CardID: "galahad", Name: "Sir Galahad", Printing: "004-sir_galahad-b-s", Print: 2},
	})
	if err != nil {
		t.Fatalf("MarshalPlan: %v", err)
	}
	writeFile(t, filepath.Join(dir, planName), plan)
}

func TestPDFOrder(t *testing.T) {
	p := NewPaths(t.TempDir())
	stagedRun(t, p, "r1")

	got, err := PDFOrder(p.Run("r1"))
	if err != nil {
		t.Fatalf("PDFOrder: %v", err)
	}
	want := []string{"004-sir_galahad-b-s", "004-sir_galahad-b-s", "002-vesuvius-b-s"}
	if !slices.Equal(got, want) {
		t.Errorf("PDFOrder = %v, want the single-sided cards first: %v", got, want)
	}
}

func TestRecordFirst(t *testing.T) {
	p := NewPaths(t.TempDir())
	stagedRun(t, p, "r1")

	if _, err := RecordFirst(p, "r1", 4); err == nil {
		t.Error("RecordFirst recorded more copies than the run has")
	}
	ledgerID, err := RecordFirst(p, "r1", 1)
	if err != nil {
		t.Fatalf("RecordFirst: %v", err)
	}
	if ledgerID != "r1-first-1" {
		t.Errorf("RecordFirst ID = %q", ledgerID)
	}
	ledger, err := loadLedger(p)
	if err != nil {
		t.Fatalf("loadLedger: %v", err)
	}
	if got := ledger.PrintedByCard(); len(got) != 1 || got["galahad"] != 1 {
		t.Errorf("printed = %v, want one Sir Galahad", got)
	}
	if _, err := RecordFirst(p, "r1", 2); err == nil {
		t.Error("RecordFirst recorded the same run twice")
	}
	if err := RecordRun(p, "r1"); err == nil {
		t.Error("RecordRun recorded a run that RecordFirst recorded in part")
	}
}
