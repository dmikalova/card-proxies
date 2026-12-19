package ptouch

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestTapeOf(t *testing.T) {
	tape, err := TapeOf(12)
	if err != nil {
		t.Fatal(err)
	}
	if tape.Dots != 70 || tape.Margin != 29 || tape.WidthDots() != 85 {
		t.Errorf("12 mm tape = %+v, %d dots wide", tape, tape.WidthDots())
	}
	if _, err := TapeOf(10); err == nil {
		t.Error("10 mm tape: no error")
	}
}

func TestRaster(t *testing.T) {
	tape, err := TapeOf(12)
	if err != nil {
		t.Fatal(err)
	}
	// Column 0 is blank. Column 1 has a dot on the top row and on the
	// bottom row.
	img := image.NewGray(image.Rect(0, 0, 2, tape.Dots))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	img.SetGray(1, 0, color.Gray{})
	img.SetGray(1, tape.Dots-1, color.Gray{})

	job, err := Raster(tape, []*image.Gray{img, img})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(job, append(make([]byte, 100), 0x1b, '@')) {
		t.Error("the job does not start with the invalidate and initialize commands")
	}
	info := []byte{0x1b, 'i', 'z', 0xc4, 0x01, 12, 0x00, 2, 0, 0, 0}
	if !bytes.Contains(job, append(info, 0x00, 0x00)) ||
		!bytes.Contains(job, append(info, 0x01, 0x00)) {
		t.Error("the print info of the first and second page is missing")
	}
	// The top row is pin 29 and the bottom row pin 98, after the margin.
	line := make([]byte, lineBytes)
	line[29/8] |= 0x80 >> (29 % 8)
	line[98/8] |= 0x80 >> (98 % 8)
	page := append([]byte{'M', 0x02, 'Z', 'G', 17, 0x00, 15}, line...)
	if got := bytes.Count(job, page); got != 2 {
		t.Errorf("%d pages have the blank line and the dot line, want 2", got)
	}
	// 0x0c ends the first page, before the raster mode command of the
	// second page. 0x1a ends the job.
	if !bytes.Contains(job, []byte{0x0c, 0x1b, 'i', 'a', 0x01}) || job[len(job)-1] != 0x1a {
		t.Error("the pages do not end with a page break and a print with feed")
	}
}

func TestRasterHeight(t *testing.T) {
	tape, err := TapeOf(12)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Raster(tape, []*image.Gray{image.NewGray(image.Rect(0, 0, 5, 50))}); err == nil {
		t.Error("a 50 dot label on 12 mm tape: no error")
	}
}
