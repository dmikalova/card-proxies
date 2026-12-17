package sorcery

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Config is the hand-edited proxies.toml of the game: the PDF settings and
// the want groups.
type Config struct {
	PDF    PDFConfig    `toml:"pdf"`
	Images ImagesConfig `toml:"images"`
	// Cut is the [cut] table. Nil prints the default registration marks, and
	// mage sorcery:cut refuses to run.
	Cut   *CutConfig `toml:"cut"`
	Wants []Group    `toml:"want"`
}

// ImagesConfig holds the settings of the card images.
type ImagesConfig struct {
	// CornerTemplate is the printing slug of an official card image whose
	// transparent corners give the shape of the TCGplayer images.
	CornerTemplate string `toml:"corner_template"`
}

// PDFConfig holds the create_pdf.py flags of every run. The card directories
// and the output path are added for each run.
type PDFConfig struct {
	Args []string `toml:"args"`
	// Offset moves the back pages to line them up with the fronts. Nil moves
	// nothing.
	Offset *Offset `toml:"offset"`
}

// Offset is the back page offset that the silhouette-card-maker calibration
// sheet gives: X and Y in pixels at 300 PPI, Angle in degrees clockwise.
type Offset struct {
	X     int     `toml:"x"`
	Y     int     `toml:"y"`
	Angle float64 `toml:"angle"`
}

// offsetFile is the file that create_pdf.py --load_offset reads, relative to
// the silhouette-card-maker checkout.
const offsetFile = "data/offset_data.json"

// WriteOffset writes the config's offset to the silhouette-card-maker
// checkout in dir, where create_pdf.py --load_offset reads it.
func WriteOffset(dir string, cfg *Config) error {
	o := cfg.PDF.Offset
	if o == nil {
		return nil
	}
	data, err := json.MarshalIndent(map[string]any{
		"x_offset":     o.X,
		"y_offset":     o.Y,
		"angle_offset": o.Angle,
	}, "", "    ")
	if err != nil {
		return fmt.Errorf("encode the offset: %w", err)
	}
	return writeFileAtomic(filepath.Join(dir, offsetFile), append(data, '\n'))
}

// ParseConfig reads proxies.toml.
func ParseConfig(data []byte) (*Config, error) {
	var c Config
	if err := decodeTOML("proxies.toml", data, &c); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("proxies.toml: %w", err)
	}
	return &c, nil
}

// pdfOwnedFlags are the create_pdf.py flags that other settings own.
var pdfOwnedFlags = map[string]string{
	"--registration": "set cut.registration",
	"--specialty":    "mage sorcery:cut does not support specialty layouts",
}

func (c *Config) validate() error {
	for _, a := range c.PDF.Args {
		name, _, _ := strings.Cut(a, "=")
		if why, ok := pdfOwnedFlags[name]; ok {
			return fmt.Errorf("remove %s from pdf.args: %s", name, why)
		}
	}
	if c.Cut != nil {
		return c.Cut.validate()
	}
	return nil
}

// ownedFile is owned.toml: the owned groups.
type ownedFile struct {
	Owned []Group `toml:"owned"`
}

// ParseOwned reads owned.toml and returns the owned copies of each printing,
// keyed by printing ID. An owned group with several sets and no named cards
// counts each set on its own, such as one playset of each set. Copies of a
// printing in two groups add up.
func ParseOwned(catalog *Catalog, data []byte) (map[string]int, error) {
	var f ownedFile
	if err := decodeTOML("owned.toml", data, &f); err != nil {
		return nil, err
	}
	var groups []Group
	for _, g := range f.Owned {
		if len(g.Sets) <= 1 || len(g.Cards) > 0 {
			groups = append(groups, g)
			continue
		}
		for _, set := range g.Sets {
			one := g
			one.Sets = []string{set}
			groups = append(groups, one)
		}
	}
	lines, err := Resolve(catalog, groups)
	if err != nil {
		return nil, err
	}
	owned := make(map[string]int)
	for _, l := range lines {
		owned[l.Printing.ID] += l.Quantity
	}
	return owned, nil
}
