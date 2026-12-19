// Package ptouch writes the raster commands of the Brother PT-P710BT
// (P-touch CUBE Plus) label printer.
package ptouch

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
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
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("lp -d %s: %w: %s", printer, err, out)
	}
	return waitJob(printer, string(out))
}

// jobWait is the longest wait for a CUPS job to print.
const jobWait = 5 * time.Minute

// waitJob waits until CUPS finishes the job that lp gave as "request id is
// <id> (1 file(s))". The caller can then ask for a tape change.
func waitJob(printer, lpOut string) error {
	_, rest, ok := strings.Cut(lpOut, "request id is ")
	if !ok {
		return nil
	}
	id, _, _ := strings.Cut(rest, " ")
	deadline := time.Now().Add(jobWait)
	for time.Now().Before(deadline) {
		out, err := exec.Command("lpstat", "-o", printer).Output()
		if err != nil {
			return fmt.Errorf("lpstat -o %s: %w", printer, err)
		}
		if !slices.ContainsFunc(
			strings.Fields(string(out)),
			func(f string) bool { return f == id },
		) {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf(
		"job %s did not print in %s: check the printer and lpstat -o %s",
		id,
		jobWait,
		printer,
	)
}

// Queue is the name of the CUPS queue that AddQueue makes.
const Queue = "PT_P710BT"

// usbURI starts the CUPS device URI of the printer on USB.
const usbURI = "usb://Brother/PT-P710BT"

// FindPrinter finds the Bluetooth serial port of a paired PT-P710BT, or else
// a CUPS queue of the printer on USB.
func FindPrinter() (string, error) {
	ports, err := filepath.Glob("/dev/cu.PT-P710BT*")
	if err != nil {
		return "", fmt.Errorf("find the printer port: %w", err)
	}
	if len(ports) > 0 {
		return ports[0], nil
	}
	out, err := exec.Command("lpstat", "-v").Output()
	if err == nil {
		for line := range strings.Lines(string(out)) {
			// A line is "device for <queue>: <uri>".
			queue, uri, ok := strings.Cut(strings.TrimPrefix(line, "device for "), ": ")
			if ok && strings.HasPrefix(uri, usbURI) {
				return queue, nil
			}
		}
	}
	return "", errors.New(
		"no PT-P710BT: pair it over Bluetooth, or connect it over USB and run mage sorcery:labelPrinter",
	)
}

// ppd makes CUPS send a job to the printer as it is. macOS refuses raw
// queues, but a queue with a filter of cost 0 and no program does the same.
//
//go:embed passthrough.ppd
var ppd []byte

// AddQueue adds the CUPS queue of the printer on USB, and gives its name.
func AddQueue() (string, error) {
	out, err := exec.Command("lpinfo", "-v").Output()
	if err != nil {
		return "", fmt.Errorf("lpinfo -v: %w", err)
	}
	uri := ""
	for line := range strings.Lines(string(out)) {
		// A line is "<class> <uri>".
		if _, u, ok := strings.Cut(
			strings.TrimSpace(line),
			" ",
		); ok &&
			strings.HasPrefix(u, usbURI) {
			uri = u
		}
	}
	if uri == "" {
		return "", errors.New(
			"no PT-P710BT on USB: connect it, turn it on, and allow the accessory to connect",
		)
	}
	f, err := os.CreateTemp("", "ptouch-*.ppd")
	if err != nil {
		return "", fmt.Errorf("make the PPD file: %w", err)
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err := f.Write(ppd); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("write %s: %w", f.Name(), err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("close %s: %w", f.Name(), err)
	}
	cmd := exec.Command(
		"lpadmin",
		"-p",
		Queue,
		"-E",
		"-v",
		uri,
		"-P",
		f.Name(),
		"-D",
		"P-touch CUBE Plus",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("lpadmin: %w: %s", err, out)
	}
	return Queue, nil
}
