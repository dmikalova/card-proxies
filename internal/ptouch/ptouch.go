// Package ptouch writes the raster commands of the Brother PT-P710BT
// (P-touch CUBE Plus) label printer.
package ptouch

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// DPI is the print resolution across and along the tape.
	DPI = 180
	// pins is the number of print head pins, one bit each in a raster line.
	pins = 128
	// lineBytes is the length of one raster line.
	lineBytes = pins / 8
	// marginDots is the feed before and after each label, about 2 mm.
	marginDots = 14
)

// Tape is a TZe tape width that the printer takes.
type Tape struct {
	// MM is the tape width in millimeters.
	MM int
	// Dots is the printable height of a label, in pins.
	Dots int
	// Margin is the count of unused pins on each side of the printable
	// area.
	Margin int
}

// tapes come from the PT-P710BT raster command reference.
var tapes = []Tape{
	{MM: 4, Dots: 24, Margin: 52},
	{MM: 6, Dots: 32, Margin: 48},
	{MM: 9, Dots: 50, Margin: 39},
	{MM: 12, Dots: 70, Margin: 29},
	{MM: 18, Dots: 112, Margin: 8},
	{MM: 24, Dots: 128, Margin: 0},
}

// TapeOf gives the tape of width mm. Use 4 for 3.5 mm tape.
func TapeOf(mm int) (Tape, error) {
	for _, t := range tapes {
		if t.MM == mm {
			return t, nil
		}
	}
	return Tape{}, fmt.Errorf("tape width %d mm: use 4, 6, 9, 12, 18 or 24", mm)
}

// WidthDots is the full tape width in dots, with the unprintable edges.
func (t Tape) WidthDots() int {
	return int(float64(t.MM)*DPI/25.4 + 0.5)
}

// Raster encodes labels as one print job that cuts after each label. Each
// label is as high as the tape's printable dots. A dark pixel prints.
func Raster(tape Tape, labels []*image.Gray) ([]byte, error) {
	if len(labels) == 0 {
		return nil, fmt.Errorf("no labels to print")
	}
	var b bytes.Buffer
	// Null bytes clear a job that an earlier connection left half sent.
	b.Write(make([]byte, 100))
	b.Write([]byte{0x1b, '@'})
	for i, img := range labels {
		if h := img.Bounds().Dy(); h != tape.Dots {
			return nil, fmt.Errorf(
				"label %d is %d dots high: %d mm tape needs %d",
				i+1,
				h,
				tape.MM,
				tape.Dots,
			)
		}
		writePage(&b, tape, img, i)
		if i == len(labels)-1 {
			b.WriteByte(0x1a)
		} else {
			b.WriteByte(0x0c)
		}
	}
	return b.Bytes(), nil
}

func writePage(b *bytes.Buffer, tape Tape, img *image.Gray, page int) {
	r := img.Bounds()
	starting := byte(1)
	if page == 0 {
		starting = 0
	}
	b.Write([]byte{0x1b, 'i', 'a', 0x01})
	// The flags say that the width is valid, ask for quality and turn on
	// printer recovery. Media type 0x01 is laminated TZe tape.
	info := []byte{0x1b, 'i', 'z', 0xc4, 0x01, byte(tape.MM), 0x00}
	info = binary.LittleEndian.AppendUint32(info, uint32(r.Dx()))
	b.Write(append(info, starting, 0x00))
	// Cut after each label, and feed and cut the last label of the job.
	b.Write([]byte{0x1b, 'i', 'M', 0x40})
	b.Write([]byte{0x1b, 'i', 'K', 0x08})
	b.Write([]byte{0x1b, 'i', 'd', marginDots, 0x00})
	b.Write([]byte{'M', 0x02})
	for x := r.Min.X; x < r.Max.X; x++ {
		line := rasterLine(tape, img, x)
		if !slices.ContainsFunc(line, func(v byte) bool { return v != 0 }) {
			b.WriteByte('Z')
			continue
		}
		// A PackBits literal run: the header byte is the length minus one.
		b.Write([]byte{'G', lineBytes + 1, 0x00, lineBytes - 1})
		b.Write(line)
	}
}

// rasterLine is column x of the label across the print head. The top row of
// the label is the most significant bit after the margin.
func rasterLine(tape Tape, img *image.Gray, x int) []byte {
	line := make([]byte, lineBytes)
	r := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if !Dark(img.GrayAt(x, y)) {
			continue
		}
		bit := tape.Margin + y - r.Min.Y
		line[bit/8] |= 0x80 >> (bit % 8)
	}
	return line
}

// Dark reports whether the printer prints a pixel.
func Dark(c color.Gray) bool { return c.Y < 128 }

// Send writes a raster job to a printer. A path in /dev is the Bluetooth
// serial port of the printer. Any other name is a CUPS queue, which gets the
// job raw.
func Send(printer string, job []byte) error {
	if strings.HasPrefix(printer, "/dev/") {
		f, err := os.OpenFile(printer, os.O_WRONLY, 0)
		if err != nil {
			return fmt.Errorf("open %s: %w", printer, err)
		}
		if _, err := f.Write(job); err != nil {
			_ = f.Close()
			return fmt.Errorf("write to %s: %w", printer, err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("close %s: %w", printer, err)
		}
		return nil
	}
	cmd := exec.Command("lp", "-d", printer, "-o", "raw")
	cmd.Stdin = bytes.NewReader(job)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("lp -d %s: %w: %s", printer, err, out)
	}
	return nil
}

// FindPort finds the Bluetooth serial port of a paired PT-P710BT.
func FindPort() (string, error) {
	ports, err := filepath.Glob("/dev/cu.PT-P710BT*")
	if err != nil {
		return "", fmt.Errorf("find the printer port: %w", err)
	}
	if len(ports) == 0 {
		return "", fmt.Errorf(
			"no /dev/cu.PT-P710BT* port: pair the printer over Bluetooth, or set the printer to a CUPS queue",
		)
	}
	return ports[0], nil
}
