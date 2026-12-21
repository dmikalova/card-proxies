package sorcery

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// Paths are where the files of the game live.
type Paths struct {
	// Data holds the committed files: the catalog, the wants, the owned
	// cards and the ledger.
	Data string
	// Backs holds the card back images, which are not committed.
	Backs string
	// Cache holds the downloaded card images.
	Cache string
	// Runs holds one directory for each staged run.
	Runs string
}

// NewPaths places the game's files under the project root.
func NewPaths(root string) Paths {
	return Paths{
		Data:  filepath.Join(root, "data", "sorcery"),
		Backs: filepath.Join(root, "backs", "sorcery"),
		Cache: filepath.Join(root, "cache", "sorcery"),
		Runs:  filepath.Join(root, "runs", "sorcery"),
	}
}

// Catalog is the committed copy of the card catalog.
func (p Paths) Catalog() string { return filepath.Join(p.Data, "cards.json") }

// Config is the hand-edited PDF settings and want groups.
func (p Paths) Config() string { return filepath.Join(p.Data, "proxies.toml") }

// Owned is the hand-edited owned groups.
func (p Paths) Owned() string { return filepath.Join(p.Data, "owned.toml") }

// TCGplayer maps Alpha and Beta printings to TCGplayer products.
func (p Paths) TCGplayer() string { return filepath.Join(p.Data, "tcgplayer.json") }

// Ledger is the record of printed runs.
func (p Paths) Ledger() string { return filepath.Join(p.Data, "printed.json") }

// Labels is the hand-edited storage box labels.
func (p Paths) Labels() string { return filepath.Join(p.Data, "labels.toml") }

// Run is the directory of one staged run.
func (p Paths) Run(id string) string { return filepath.Join(p.Runs, id) }

// UpdateCatalog downloads the catalog into its committed copy.
func UpdateCatalog(ctx context.Context, client *http.Client, p Paths) error {
	data, err := FetchCatalog(ctx, client, CatalogURL)
	if err != nil {
		return err
	}
	return writeFileAtomic(p.Catalog(), data)
}

// Planned is a plan with the config it came from.
type Planned struct {
	Config  *Config
	Entries []Entry
	// OwnedFrom names the file of the owned groups, or is empty if there is
	// none.
	OwnedFrom string
}

// Plan builds the plan of the next run from the committed files. It changes
// nothing.
func Plan(p Paths) (*Planned, error) {
	catalog, err := loadCatalog(p)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadConfig(p)
	if err != nil {
		return nil, err
	}
	lines, err := Resolve(catalog, cfg.Wants)
	if err != nil {
		return nil, err
	}
	owned, ownedFrom, err := loadOwned(p, catalog)
	if err != nil {
		return nil, err
	}
	ledger, err := loadLedger(p)
	if err != nil {
		return nil, err
	}
	entries, err := BuildPlan(lines, owned, ledger)
	if err != nil {
		return nil, err
	}
	return &Planned{
		Config:    cfg,
		Entries:   entries,
		OwnedFrom: ownedFrom,
	}, nil
}

// LoadConfig reads proxies.toml.
func LoadConfig(p Paths) (*Config, error) {
	data, err := os.ReadFile(p.Config())
	if err != nil {
		return nil, fmt.Errorf("read the config: %w", err)
	}
	return ParseConfig(data)
}

func loadCatalog(p Paths) (*Catalog, error) {
	data, err := os.ReadFile(p.Catalog())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist: run mage sorcery:catalog", p.Catalog())
	}
	if err != nil {
		return nil, fmt.Errorf("read the catalog: %w", err)
	}
	return ParseCatalog(data)
}

// loadOwned reads owned.toml. Without it, nothing is owned.
func loadOwned(p Paths, catalog *Catalog) (map[string]int, string, error) {
	data, err := readOptional(p.Owned())
	if err != nil {
		return nil, "", err
	}
	if data == nil {
		return map[string]int{}, "", nil
	}
	owned, err := ParseOwned(catalog, data)
	if err != nil {
		return nil, "", err
	}
	return owned, p.Owned(), nil
}

func loadLedger(p Paths) (*Ledger, error) {
	data, err := readOptional(p.Ledger())
	if err != nil {
		return nil, err
	}
	return ParseLedger(data)
}

// Staged is a staged run and what its report needs.
type Staged struct {
	*Planned
	Dir    string
	Images map[string]ImageInfo
	// Backs reports whether the run has card backs. Without them the PDF
	// prints fronts only.
	Backs bool
	// Pruned is the number of cached images that the run did not use and
	// staging removed.
	Pruned int
}

// StageRun plans the next run, downloads its card images and writes it to
// the run directory of id.
func StageRun(ctx context.Context, client *http.Client, p Paths, id string) (*Staged, error) {
	planned, err := Plan(p)
	if err != nil {
		return nil, err
	}
	backs, err := LoadBacks(p.Backs)
	if err != nil {
		return nil, err
	}
	if err := checkAvatarBack(planned.Entries, backs, p.Backs); err != nil {
		return nil, err
	}
	images, err := newImageSource(ctx, client, p, planned.Config)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]string)
	infos := make(map[string]ImageInfo)
	for i := range planned.Entries {
		e := &planned.Entries[i]
		if e.Print == 0 {
			continue
		}
		path, info, err := images.fetch(ctx, e)
		if err != nil {
			return nil, err
		}
		paths[e.Printing] = path
		infos[e.Printing] = info
	}
	dir := p.Run(id)
	if err := Stage(dir, planned.Entries, paths, backs); err != nil {
		return nil, err
	}
	keep := slices.Collect(maps.Values(paths))
	if images.template != "" {
		keep = append(keep, images.template)
	}
	pruned, err := pruneCache(p.Cache, keep)
	if err != nil {
		return nil, err
	}
	return &Staged{
		Planned: planned,
		Dir:     dir,
		Images:  infos,
		Backs:   backs != nil,
		Pruned:  pruned,
	}, nil
}

// pruneCache removes every file in the cache that keep does not name, such
// as the official image of a card that now uses its TCGplayer image, or a
// card that a run printed. It returns the number of files it removed.
func pruneCache(dir string, keep []string) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", dir, err)
	}
	removed := 0
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() || slices.Contains(keep, path) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return removed, fmt.Errorf("remove %s: %w", path, err)
		}
		removed++
	}
	return removed, nil
}

// imageSource downloads card images: the TCGplayer image with rounded
// corners if tcgplayer.json maps the printing, else the official image.
type imageSource struct {
	client   *http.Client
	cache    string
	products map[string]TCGplayerProduct
	mask     *CornerMask
	// template is the cached corner template image.
	template string
}

func newImageSource(
	ctx context.Context,
	client *http.Client,
	p Paths,
	cfg *Config,
) (*imageSource, error) {
	s := &imageSource{client: client, cache: p.Cache}
	data, err := readOptional(p.TCGplayer())
	if err != nil || data == nil {
		return s, err
	}
	if s.products, err = ParseTCGplayerProducts(data); err != nil {
		return nil, err
	}
	slug := cfg.Images.CornerTemplate
	if slug == "" {
		return nil, fmt.Errorf(
			"set images.corner_template in %s to round the TCGplayer images",
			p.Config(),
		)
	}
	template := &Entry{
		Name:     "the corner template",
		Printing: slug,
		ImageURL: fmt.Sprintf(imageURLFormat, slug),
	}
	path, _, err := CachedImage(ctx, client, p.Cache, template)
	if err != nil {
		return nil, err
	}
	s.template = path
	templatePNG, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the corner template: %w", err)
	}
	if s.mask, err = NewCornerMask(templatePNG); err != nil {
		return nil, err
	}
	return s, nil
}

// fetch returns the path and size of the entry's card image. It sets the
// entry's ImageURL to the source it used.
func (s *imageSource) fetch(ctx context.Context, e *Entry) (string, ImageInfo, error) {
	if product, ok := s.products[e.Printing]; ok {
		e.ImageURL = product.ImageURL()
		return CachedTCGplayerImage(ctx, s.client, s.cache, e, product, s.mask)
	}
	return CachedImage(ctx, s.client, s.cache, e)
}

// UpdateTCGplayer maps the Alpha and Beta printings to TCGplayer products
// in tcgplayer.json. It returns the printings without a product.
func UpdateTCGplayer(ctx context.Context, client *http.Client, p Paths) ([]string, error) {
	catalog, err := loadCatalog(p)
	if err != nil {
		return nil, err
	}
	products, unmatched, err := FetchTCGplayerProducts(ctx, client, catalog)
	if err != nil {
		return nil, err
	}
	data, err := MarshalTCGplayerProducts(products)
	if err != nil {
		return nil, err
	}
	return unmatched, writeFileAtomic(p.TCGplayer(), data)
}

// LatestRun is the ID of the newest staged run.
func LatestRun(p Paths) (string, error) {
	entries, err := os.ReadDir(p.Runs)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read %s: %w", p.Runs, err)
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() {
			ids = append(ids, e.Name())
		}
	}
	if len(ids) == 0 {
		return "", errors.New("no staged run: run mage sorcery:stage")
	}
	return slices.Max(ids), nil
}

// RecordRun adds a staged run to the ledger.
func RecordRun(p Paths, id string) error {
	data, err := os.ReadFile(filepath.Join(p.Run(id), planName))
	if err != nil {
		return fmt.Errorf("read the plan of run %s: %w", id, err)
	}
	entries, err := ParsePlan(data)
	if err != nil {
		return err
	}
	ledger, err := loadLedger(p)
	if err != nil {
		return err
	}
	if ledger.HasRun(id) {
		return fmt.Errorf("run %s is already in the ledger, in full or in part", id)
	}
	if err := ledger.Record(id, entries); err != nil {
		return err
	}
	out, err := ledger.Marshal()
	if err != nil {
		return err
	}
	return writeFileAtomic(p.Ledger(), out)
}

// PDFArgs are the create_pdf.py arguments for a staged run: the run's
// directories and output path, then the config's flags. A run without card
// backs prints fronts only.
func PDFArgs(p Paths, id string, cfg *Config) ([]string, error) {
	dir := p.Run(id)
	_, err := os.Stat(filepath.Join(dir, backDir, spellbookBackName))
	withBacks := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("check the backs of run %s: %w", id, err)
	}
	args := []string{
		"--front_dir_path", filepath.Join(dir, frontDir),
		"--back_dir_path", filepath.Join(dir, backDir),
		"--double_sided_dir_path", filepath.Join(dir, doubleSidedDir),
		"--output_path", p.PDF(id),
	}
	if !withBacks {
		args = append(args, "--only_fronts")
	}
	if cfg.PDF.Offset != nil {
		args = append(args, "--load_offset")
	}
	if cfg.Cut != nil {
		args = append(args, "--registration", strconv.Itoa(cfg.Cut.Registration))
	}
	return append(args, cfg.PDF.Args...), nil
}

// CollectionCard is a card of the collection with its copies.
type CollectionCard struct {
	Name   string
	Type   string
	Cost   *int
	Copies int
}

// Collection lists the cards that the collection holds: the owned copies of
// owned.toml and the printed proxies of the ledger.
func Collection(p Paths) ([]CollectionCard, error) {
	catalog, err := loadCatalog(p)
	if err != nil {
		return nil, err
	}
	owned, _, err := loadOwned(p, catalog)
	if err != nil {
		return nil, err
	}
	ledger, err := loadLedger(p)
	if err != nil {
		return nil, err
	}
	return collectionOf(catalog, owned, ledger.PrintedByCard()), nil
}

func collectionOf(catalog *Catalog, owned, printed map[string]int) []CollectionCard {
	var cards []CollectionCard
	for i := range catalog.Cards {
		c := &catalog.Cards[i]
		n := ownedOf(c, "", owned) + printed[c.ID]
		if n > 0 {
			cards = append(
				cards,
				CollectionCard{Name: c.Name, Type: c.Engine.Type, Cost: c.Engine.Cost, Copies: n},
			)
		}
	}
	return cards
}

// checkAvatarBack refuses a run that prints an Avatar with card backs but no
// avatar back, because the Avatar would get the spellbook back.
func checkAvatarBack(entries []Entry, backs *Backs, dir string) error {
	if backs == nil || backs.Avatar != nil {
		return nil
	}
	for i := range entries {
		if e := &entries[i]; e.Print > 0 && e.Avatar() {
			return fmt.Errorf(
				"the run prints %s: put an %s back (PNG or JPEG) in %s",
				e.Name,
				avatarBack,
				dir,
			)
		}
	}
	return nil
}
