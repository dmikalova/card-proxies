package sorcery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	// Registers JPEG for image.Decode, for card backs.
	_ "image/jpeg"
	"image/png"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// cardWidthInches is the width of a standard card, 63 mm.
const cardWidthInches = 63.0 / 25.4

// MinPPI is the resolution below which a card image prints soft.
const MinPPI = 250

// Back image names in the backs directory, without the extension. Each can
// be a PNG or a JPEG. These are the proxy backs: the official backs with a
// PROXY logo in place of the Sorcery logo. The avatar back is the spellbook
// back with AVATAR in place of SPELLBOOK.
const (
	spellbookBack = "spellbook-claude"
	atlasBack     = "atlas-claude"
	avatarBack    = "avatar-claude"
)

// backExtensions are the file extensions of a card back image.
var backExtensions = []string{".png", ".jpg", ".jpeg"}

// spellbookBackName is the spellbook back in a run's back directory.
const spellbookBackName = "spellbook.png"

// Run directories that silhouette-card-maker reads.
const (
	frontDir       = "front"
	backDir        = "back"
	doubleSidedDir = "double_sided"
	planName       = "plan.json"
)

// Backs are the PNG card backs of a run.
type Backs struct {
	Spellbook []byte
	// Atlas is in portrait orientation, as the card images show Sites.
	Atlas []byte
	// Avatar is nil if the backs directory has no avatar back.
	Avatar []byte
}

// of returns the back of the entry for double_sided/, or nil if the entry
// takes the spellbook back in back/.
func (b *Backs) of(e *Entry) []byte {
	switch {
	case b == nil:
		return nil
	case e.Atlas():
		return b.Atlas
	case e.Avatar():
		return b.Avatar
	default:
		return nil
	}
}

// LoadBacks reads the spellbook and atlas backs from dir, as PNG or JPEG,
// and returns them as PNG. It returns nil if neither exists, which prints
// fronts only. One without the other is an error, because Sites would get
// the spellbook back. The avatar back is optional.
func LoadBacks(dir string) (*Backs, error) {
	spellbook, err := readBack(dir, spellbookBack)
	if err != nil {
		return nil, err
	}
	atlas, err := readBack(dir, atlasBack)
	if err != nil {
		return nil, err
	}
	switch {
	case spellbook == nil && atlas == nil:
		return nil, nil
	case spellbook == nil || atlas == nil:
		return nil, fmt.Errorf(
			"put both a %s and an %s back (PNG or JPEG) in %s, or neither to print fronts only",
			spellbookBack,
			atlasBack,
			dir,
		)
	}
	spellbookPNG, err := toPNG(spellbook, false)
	if err != nil {
		return nil, fmt.Errorf("%s back: %w", spellbookBack, err)
	}
	atlasPNG, err := toPNG(atlas, true)
	if err != nil {
		return nil, fmt.Errorf("%s back: %w", atlasBack, err)
	}
	backs := &Backs{Spellbook: spellbookPNG, Atlas: atlasPNG}
	avatar, err := readBack(dir, avatarBack)
	if err != nil {
		return nil, err
	}
	if avatar != nil {
		if backs.Avatar, err = toPNG(avatar, false); err != nil {
			return nil, fmt.Errorf("%s back: %w", avatarBack, err)
		}
	}
	return backs, nil
}

// readBack reads the back image of name with one of backExtensions. It
// returns nil if there is none, and an error if there are several.
func readBack(dir, name string) ([]byte, error) {
	var found []string
	var data []byte
	for _, ext := range backExtensions {
		path := filepath.Join(dir, name+ext)
		d, err := readOptional(path)
		if err != nil {
			return nil, err
		}
		if d != nil {
			found = append(found, filepath.Base(path))
			data = d
		}
	}
	if len(found) > 1 {
		return nil, fmt.Errorf(
			"keep one %s back in %s, not %s",
			name,
			dir,
			strings.Join(found, " and "),
		)
	}
	return data, nil
}

// readOptional reads a file, and returns nil data if it does not exist.
func readOptional(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

// toPNG decodes a PNG or JPEG image and encodes it as PNG. With portrait, it
// turns a landscape image a quarter turn counterclockwise.
func toPNG(data []byte, portrait bool) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode the image: %w", err)
	}
	if b := img.Bounds(); portrait && b.Dx() > b.Dy() {
		// A clockwise turn prints the atlas back upside down after the long-edge flip.
		img = rotateCounterclockwise(img)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode the PNG: %w", err)
	}
	return out.Bytes(), nil
}

func rotateCounterclockwise(img image.Image) *image.NRGBA {
	b := img.Bounds()
	src := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			dst.SetNRGBA(y, w-1-x, src.NRGBAAt(x, y))
		}
	}
	return dst
}

// ImageInfo is the size of a card image and its resolution at card size.
type ImageInfo struct {
	Width  int
	Height int
}

// PPI is the resolution of the image at the width of a card.
func (i ImageInfo) PPI() int {
	return int(float64(i.Width) / cardWidthInches)
}

// CachedImage downloads the image of the entry's printing into cacheDir,
// unless it is there already. It returns the image path and size.
func CachedImage(
	ctx context.Context,
	client *http.Client,
	cacheDir string,
	e *Entry,
) (string, ImageInfo, error) {
	return cachedImage(
		ctx,
		client,
		filepath.Join(cacheDir, e.Printing+".png"),
		e.Name,
		e.ImageURL,
		nil,
	)
}

// CachedTCGplayerImage downloads the TCGplayer image of the entry's printing
// into cacheDir, unless it is there already, and rounds its corners with
// the mask. It turns a Site a half turn, to match the official images. It
// returns the image path and size.
func CachedTCGplayerImage(
	ctx context.Context,
	client *http.Client,
	cacheDir string,
	e *Entry,
	product TCGplayerProduct,
	mask *CornerMask,
) (string, ImageInfo, error) {
	if !e.Atlas() {
		path := filepath.Join(cacheDir, e.Printing+"-tcgplayer.png")
		return cachedImage(ctx, client, path, e.Name, product.ImageURL(), mask.Round)
	}
	// The name differs from the unturned image, so that a cache from before the turn is not used.
	path := filepath.Join(cacheDir, e.Printing+"-tcgplayer-turned.png")
	turn := func(data []byte) ([]byte, error) {
		rounded, err := mask.Round(data)
		if err != nil {
			return nil, err
		}
		return halfTurnPNG(rounded)
	}
	return cachedImage(ctx, client, path, e.Name, product.ImageURL(), turn)
}

// halfTurnPNG turns a PNG image a half turn and encodes it as PNG.
func halfTurnPNG(data []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode the card image: %w", err)
	}
	b := img.Bounds()
	src := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(src.Bounds())
	for y := range h {
		for x := range w {
			dst.SetNRGBA(w-1-x, h-1-y, src.NRGBAAt(x, y))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, fmt.Errorf("encode the card image: %w", err)
	}
	return out.Bytes(), nil
}

// cachedImage downloads url to path, through transform if it is not nil,
// unless path exists already.
func cachedImage(
	ctx context.Context,
	client *http.Client,
	path, name, url string,
	transform func([]byte) ([]byte, error),
) (string, ImageInfo, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		data, err := get(ctx, client, url, nil)
		if err != nil {
			return "", ImageInfo{}, fmt.Errorf("image of %s: %w", name, err)
		}
		if transform != nil {
			if data, err = transform(data); err != nil {
				return "", ImageInfo{}, fmt.Errorf("image of %s: %w", name, err)
			}
		}
		if err := writeFileAtomic(path, data); err != nil {
			return "", ImageInfo{}, err
		}
	}
	info, err := readImageInfo(path)
	if err != nil {
		return "", ImageInfo{}, err
	}
	return path, info, nil
}

func readImageInfo(path string) (ImageInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return ImageInfo{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return ImageInfo{}, fmt.Errorf("read %s: %w", path, err)
	}
	return ImageInfo{Width: cfg.Width, Height: cfg.Height}, nil
}

// writeFileAtomic writes through a temporary file, so that an interrupted
// download leaves no partial image in the cache.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("make %s: %w", filepath.Dir(path), err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename %s: %w", tmp, err)
	}
	return nil
}

// Stage writes a run to runDir: a front image for each copy, the spellbook
// back in back/, an atlas back in double_sided/ for each Site copy, an
// avatar back there for each Avatar copy if backs has one, and the plan. It empties those directories first, so that a run staged again holds
// no old files. images maps each printing slug to its cached image.
func Stage(runDir string, entries []Entry, images map[string]string, backs *Backs) error {
	for _, dir := range []string{frontDir, backDir, doubleSidedDir} {
		path := filepath.Join(runDir, dir)
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("empty %s: %w", path, err)
		}
		if err := os.MkdirAll(path, 0o750); err != nil {
			return fmt.Errorf("make %s: %w", path, err)
		}
	}
	index := 0
	for i := range entries {
		e := &entries[i]
		if e.Print == 0 {
			continue
		}
		index++
		front, err := os.ReadFile(images[e.Printing])
		if err != nil {
			return fmt.Errorf("image of %s: %w", e.Name, err)
		}
		for n := 1; n <= e.Print; n++ {
			name := fmt.Sprintf("%03d-%s-%d.png", index, e.Printing, n)
			if err := os.WriteFile(
				filepath.Join(runDir, frontDir, name),
				front,
				0o600,
			); err != nil {
				return fmt.Errorf("write %s: %w", name, err)
			}
			if back := backs.of(e); back != nil {
				if err := os.WriteFile(
					filepath.Join(runDir, doubleSidedDir, name),
					back,
					0o600,
				); err != nil {
					return fmt.Errorf("write the back of %s: %w", name, err)
				}
			}
		}
	}
	if backs != nil {
		if err := os.WriteFile(
			filepath.Join(runDir, backDir, spellbookBackName),
			backs.Spellbook,
			0o600,
		); err != nil {
			return fmt.Errorf("write the spellbook back: %w", err)
		}
	}
	plan, err := MarshalPlan(entries)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(runDir, planName), plan, 0o600); err != nil {
		return fmt.Errorf("write the plan: %w", err)
	}
	return nil
}
