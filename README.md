# card-proxies

Proxy print runs for the trading cards that I do not own, or that need new
rules text. Each run prints only the cards that are still missing. The tasks
are [mage](https://magefile.org) targets, and
[silhouette-card-maker](https://github.com/Alan-Cha/silhouette-card-maker)
makes the PDF. The vocabulary is in [`CONTEXT.md`](CONTEXT.md).

The first game is Sorcery: Contested Realm.

## How a run works

A run prints, for each card: the want, minus the owned copies, minus the
copies that earlier runs printed.

| File                          | Source                                         |
| ----------------------------- | ---------------------------------------------- |
| `data/sorcery/cards.json`     | The public sorcerytcg.com card catalog         |
| `data/sorcery/tcgplayer.json` | Alpha and Beta printings to TCGplayer products |
| `data/sorcery/proxies.toml`   | The want groups, PDF flags and cut, by hand    |
| `data/sorcery/owned.toml`     | The owned groups, by hand                      |
| `data/sorcery/printed.json`   | The ledger of printed runs, from the target    |

A group selects cards by name, set, product and rarity. Each card gets a
playset by rarity unless the group sets a quantity: Ordinary 4, Exceptional
3, Elite 2, and 1 for Uniques, Avatars and tokens.

## Setup

1. Install Go and mage.
2. Clone silhouette-card-maker to
   `~/Code/github.com/Alan-Cha/silhouette-card-maker`, and make its `venv` as
   its README says. Set `SILHOUETTE_CARD_MAKER` to use a different path.
3. To cut with `mage sorcery:cut`, clone inkscape-silhouette to
   `~/Code/github.com/fablabnbg/inkscape-silhouette` and make its `venv` as
   `docs/printing.md` says. Set `INKSCAPE_SILHOUETTE` to use a different
   path.
4. Optional: replace the card backs. The repository has two proxy backs,
   `backs/sorcery/spellbook-claude.png` and
   `backs/sorcery/atlas-claude.png`. They are the official backs with a PROXY
   logo. A replacement back can be a `.png`, `.jpg` or `.jpeg`. Without
   backs, the PDF prints fronts only.

## Update the catalog

```bash
mage sorcery:catalog
```

Commit `data/sorcery/cards.json`. A diff shows the new cards and printings.

## Print a run

1. Run `mage sorcery:plan` to see the cards of the next run. It changes
   nothing.
2. Run `mage sorcery:stage`. It downloads the card images and writes the run
   to `runs/sorcery/<date-time>/`.
3. Run `mage sorcery:pdf`. It makes `sorcery.pdf` in the run directory.
4. Print, laminate and cut the cards. See [`docs/printing.md`](docs/printing.md).
5. Run `mage sorcery:record`, and commit `data/sorcery/printed.json`. The next
   run skips these cards. If only the first sheets are cut, run
   `mage sorcery:recordFirst <copies>` and stage again.

`mage sorcery:run` does steps 2 and 3.

## Print the box labels

The storage box labels are in `data/sorcery/labels.toml`. They print on a
Brother P-touch CUBE Plus (PT-P710BT).

1. Run `mage sorcery:labels`. It writes a preview of each label, and
   `labels.png` with all of them, to `runs/labels/`. It prints nothing.
2. Connect the printer over USB, and run `mage sorcery:labelPrinter` one
   time to add its CUPS queue.
3. Run `mage sorcery:testLabels` to print 3 labels in one chain, and check
   the print direction and the cuts.
4. Run `mage sorcery:printLabels all`, or give a part of the label text, such
   as `mage sorcery:printLabels Minions` or
   `mage sorcery:printLabels "Sites - A-D"`. Separate several parts with `;`,
   such as `mage sorcery:printLabels "Minions - 7; Tokens"`.

See [`docs/printing.md`](docs/printing.md#print-the-box-labels) for the printer
setup.

## Known limits

- The official Alpha, Beta and Dragonlord card images are 380 pixels wide,
  about 150 PPI at card size. For Alpha and Beta, a run uses the 750 x 1048
  TCGplayer image instead, with the corners of an official card image. Run
  `mage sorcery:tcgplayer` to update `data/sorcery/tcgplayer.json`, the map of
  printings to TCGplayer products. Dragonlord, Crusade and Jihad have no
  sharper image and print soft. The stage report lists each low resolution
  image.
- A card image shows the printed rules text. A proxy of an errata card shows
  the new text only if a newer printing has it.
- Double-faced cards, such as Druid, print the front face only.
