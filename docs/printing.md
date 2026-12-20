# Print and cut a run

The steps to print, laminate and cut a proxy run on my equipment. Use them
after `mage sorcery:stage` writes a run. An agent that gets the question "give
me the instructions for running the silhouette cutter" reads this file.

## Equipment and settings

| Item                 | Setting                                                  |
| -------------------- | -------------------------------------------------------- |
| Printer              | EPSON ET-8550                                            |
| Paper                | 11 x 17 in (tabloid) glossy card stock                   |
| Paper feed           | Rear Paper Feed, one sheet at a time                     |
| Printed side         | Fronts on the glossy side, backs on the matte side       |
| Duplex               | By hand. The ET-8550 does not duplex 11 x 17 card stock  |
| Flip                 | Long edge. The same short edge feeds first on each pass  |
| Back offset          | x = 1, y = -11, in `data/sorcery/proxies.toml`           |
| Laminator            | The 4 mil heat setting                                   |
| Cutter               | Silhouette Cameo 5 Alpha, USB, AutoBlade                 |
| Cutter driver        | inkscape-silhouette, the `regmark-size` branch           |
| Registration marks   | 4 corner L marks, `cut.registration` in `proxies.toml`   |
| Cutting mat          | 12 x 24 in                                               |
| Cards per sheet      | 16 (4 x 4)                                               |
| Cut settings         | Depth 7, pressure 26, speed 5, 6 passes, reverse on      |
| Corner radius        | 4.8 mm, from the official card images                    |
| Mark search          | Start x = -5, y = -10, mark thickness 0.5, in `[cut]`    |
| Label printer        | Brother P-touch CUBE Plus (PT-P710BT), USB, `PT_P710BT`  |
| Label tape           | 12 mm TZe, 6 colors, in `data/sorcery/labels.toml`       |
| Label length         | 56 mm at most, `max_length` in `labels.toml`             |

The back offset is correct only for this printer, paper, feed and flip. If one
of them changes, calibrate again (see [Calibrate](#calibrate)).

## Setup on a new computer

1. Install Go, mage and libusb (`brew install libusb`). Silhouette Studio is
   only a fallback (see [Cut with Silhouette Studio](#cut-with-silhouette-studio)).
2. Clone this repository to `~/Code/github.com/dmikalova/card-proxies`.
3. Clone silhouette-card-maker to
   `~/Code/github.com/Alan-Cha/silhouette-card-maker`, and make its `venv`:

   ```bash
   cd ~/Code/github.com/Alan-Cha/silhouette-card-maker && python3 -m venv venv && venv/bin/pip install -r requirements.txt
   ```

4. Clone inkscape-silhouette to
   `~/Code/github.com/fablabnbg/inkscape-silhouette`, check out the
   `regmark-size` branch, and make its `venv`. The branch sends the size of
   the printed registration marks to the cutter. Use `main` after upstream
   merges it. Do not install inkex from PyPI: it needs cairo to build. The
   driver uses the inkex in Inkscape.app, so install Inkscape too:

   ```bash
   cd ~/Code/github.com/fablabnbg/inkscape-silhouette && git checkout regmark-size && python3 -m venv venv && venv/bin/pip install -r requirements.txt libusb1 Pillow typing_extensions pytest
   ```

5. Stage the run again. The `runs/` and `cache/` directories are not in git:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:plan && mage sorcery:stage
   ```

## Make the PDF

```bash
cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:pdf
```

- The target writes the offset to `data/offset_data.json` in the
  silhouette-card-maker checkout and adds `--load_offset`. The output shows
  `Loaded x offset: 1, y offset: -11`.
- The target writes three PDFs to `runs/sorcery/<date-time>/`:
  - `sorcery-fronts.pdf`: the front of each sheet.
  - `sorcery-backs.pdf`: the back of each sheet, in the same sheet order.
  - `sorcery.pdf`: the fronts and backs in turn, for a printer that can
    duplex. The hand duplex does not use it.

## Make the printer preset

In the macOS print dialog, set these values, then save them with Presets >
Save Current Settings as Preset:

- Paper Size: US B / Tabloid, 11 x 17 in. Borderless off.
- Double-sided: Off.
- Feed From: Rear Paper Feed.
- Media Type: the type that matches the card stock.
- Quality: High.
- Scaling: 100%. Scale to Fit off.

## Print

Caution: print one test sheet and cut it before you print the full run.

1. Write a pencil arrow on the leading short edge of each sheet.
2. Print all of `sorcery-fronts.pdf`.
3. Write the sheet number in pencil in a corner margin of each sheet, outside
   the cards.
4. Let the ink dry.
5. Flip each sheet on the long edge, like a book page. Feed the arrow edge
   first again.
6. Print all of `sorcery-backs.pdf`. Feed the sheets in number order, so
   that sheet 1 gets back page 1. If the printer takes the sheets in reverse,
   set Sheet Order to Reverse in the print dialog.

For a test sheet, print page 1 of each PDF.

## Laminate

1. Put each printed sheet in a lamination pouch.
2. Run it through the laminator at the 4 mil heat setting.
3. Put the hot sheet under a heavy book to cool flat.

If the lamination is cloudy or comes off, use more heat. If the sheet curls,
use less heat.

## Cut

`mage sorcery:cut` cuts one sheet. It writes the cut lines of the newest run
to `runs/sorcery/<date-time>/cut.svg`, from the silhouette-card-maker layout
of the PDF. Then it sends them to the cutter through inkscape-silhouette, with
the `[cut]` settings in `data/sorcery/proxies.toml`. The driver log is
`cut.log` in the same directory.

Caution: close Silhouette Studio before you cut. It keeps the USB connection
to the cutter.

The reasons for the cut settings and the mark search, and the test results,
are in `docs/cutter.md`.

### Set the blade

Use a laminated sheet with no registration marks, such as the laminated
calibration sheet. `mage sorcery:testCut "<series>"` cuts card outlines in
card slots 1 to 16, without registration marks. Slot 1 is at the top left.
The slots count left to right, then top to bottom.

Cut one slot at a time. The slot can change `depth`, `pressure`, `speed`,
`passes` and `reverse` (1 or 0) from `[cut]`. For example, `"7:passes=6"`
cuts slot 7 with 6 passes. After the cut, the cutter returns the mat to the
front, where the cut started.

A series of slots, such as `"2:pressure=25 3"`, also works, but the second
cut did not come out right in the first tests. A depth change between two
slots makes the AutoBlade reset its depth.

1. Connect the cutter with the USB cable and turn it on.
2. Put the sheet on the mat at the top left of the grid. Load the mat.
3. Cut a slot, for example:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:testCut "1"
   ```

4. Lift a corner of the card and check the cut. Do not move the sheet on the
   mat. If you must eject the mat to check the cut, put it back at the top
   left of the grid and load it again.
5. Change one setting at a time:
   - If the cut is not through and the edge is clean, add a pass.
   - If the edge ripples or tears, decrease `pressure`.
   - If the cut is not through and the edge tears, increase `depth`.
   - If one edge is not through on each card, set `reverse=1`.
6. Cut the next slot that has no cuts.
7. Stop when a card falls out clean. Put the settings in `[cut]` and in the
   table above.

### Check the registration

Do this on the first printed sheet of a run. `mage sorcery:cutSlot <slot>`
finds the registration marks, then cuts one card slot.

1. Make the PDF, print one sheet and laminate it (see [Print](#print) and
   [Laminate](#laminate)).
2. Put the sheet on the mat at the top left of the grid, front side up. Load
   the mat.
   If the sheet has the other registration pattern than `cut.registration`,
   put `SORCERY_REGISTRATION=3` or `SORCERY_REGISTRATION=4` before each
   `mage` command below.
3. Make sure that the cutter finds the marks. The blade does not touch the
   sheet:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:findMarks
   ```

   If the cutter finds the marks, the driver ends with `done` and a bbox of 0
   points, because there is nothing to cut. If it says
   `Couldn't find registration marks`, turn the cutter off and on, load the
   mat again, and change `search_margin_x` or `search_margin_y` in `[cut]`.
   Watch where the sensor starts: it must start on white paper just before
   the top left mark. `mage sorcery:cutDryRun` does not check the
   marks: it does not talk to the cutter.
4. Cut the top left card:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:cutSlot 1
   ```

5. Look at the cut card. The cut must follow the printed card edge. Compare
   the border width on the left and right edges, and on the top and bottom
   edges.
6. If the cut is shifted, set `x_offset` and `y_offset` in `[cut]` to half the
   difference, in mm. A positive x moves the cut right. A positive y moves it
   down. Then cut the next slot to check again.
7. Cut the bottom right card. It shows a rotation or scale error that the top
   left card does not show:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:cutSlot 16
   ```

8. If both cards are correct, cut the rest of the sheet. Skip the slots that
   are already cut:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:cutExcept "1 16"
   ```

### Cut a sheet

1. Put the sheet on the mat at the top left of the grid, front side up. Align
   the paper edge, not the lamination edge.
2. Set the pinch rollers for the mat. Load the mat against the notch.
3. Cut the sheet:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:cut
   ```

4. After the cutter returns the mat to the front, lift a corner and check the
   cut. If the cut is not through, run `mage sorcery:cut` again. The cutter
   finds the marks again and cuts on the same lines.
5. Eject the mat. Peel the cards off.
6. Run the cut cards through the laminator again to seal the edges.

If the cutter does not find the registration marks, turn the cutter off and
on, load the mat again, and run `mage sorcery:findMarks`. Watch where the
sensor starts, and change `search_margin_x` or `search_margin_y` in `[cut]`.
The Post-it notes that Silhouette Studio needs on the cards next to the marks
are not necessary.

On the first sheet, check the corners and how the backs align with the
fronts. If the corners or edges show white, change `--extend_edges` or
`--extend_corners` in `proxies.toml` and run `mage sorcery:pdf` again.

### Cut with Silhouette Studio

Use Silhouette Studio only if inkscape-silhouette does not work. The Studio
template uses 3 registration marks.

1. Set `registration = 3` in `[cut]` and run `mage sorcery:pdf` again.
2. Open `cutting_templates/tabloid-standard-v5.studio3` from the
   silhouette-card-maker checkout in Silhouette Studio.
3. Set the machine to Cameo 5, not Cameo 5 Alpha. The Cameo 5 Alpha setting
   looks for 4 marks.
4. Put the sheet on the mat as in [Cut a sheet](#cut-a-sheet). The black
   registration square is at the top left.
5. Set the cut settings from `[cut]` and click Send.

## Calibrate

Do this only if the printer, paper, feed or flip changes.

1. Open the calibration sheet:

   ```bash
   cd ~/Code/github.com/Alan-Cha/silhouette-card-maker && open calibration/tabloid-calibration.pdf
   ```

2. Print page 1, flip on the long edge as in [Print](#print), then print
   page 2.
3. Hold the sheet up to a strong light. Find the back square that aligns with
   its front square. Its red label is the offset.
4. Put the offset in `[pdf.offset]` in `data/sorcery/proxies.toml`, and update
   the table above.

If the back grid lands far off or upside down, the flip is wrong. Feed the
other short edge first.

## Record the run

If you cut only some sheets, record their cards, then stage a new run. Give
the number of copies: 16 for each tabloid sheet, from the first sheet.

```bash
cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:recordFirst 16 && mage sorcery:stage && mage sorcery:pdf
```

Commit `data/sorcery/printed.json`. Do not record the same run again.

Do this after all the sheets are cut:

```bash
cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:record && git add data/sorcery/printed.json && git commit -m "feat: record the Sorcery proxy run" && git push
```

The next run skips the recorded cards.

## Print the box labels

The labels use Grenze Gotisch Bold for the card type and Cinzel Black for the
range. Both fonts are in `internal/labels/fonts/`, under the SIL Open Font
License.

1. Edit `data/sorcery/labels.toml`. Each `[[label]]` prints one label for
   each of its `ranges`, or one label with the name only. Its `color` is the
   TZe tape color, and its `ink` is the print color of that tape.
   A label with a `type`, such as `"Minion"`, splits each cost range that
   holds more than `max_copies` copies by the first letter of the card name,
   such as `2 A-G` and `2 H-R`. The copies come from `owned.toml` and
   `printed.json`. The letters of a split range print smaller to fit the
   pill, and the cost keeps its size. A label with no ranges has no pill.
   `row` puts a label in the preview row of another label.
2. Run `mage sorcery:labels`, and look at `runs/labels/labels.png`. Each
   square of 4 x 4 pixels is one printer dot. The target also shows the
   copies of each range.
3. Turn on the printer.
4. Connect the printer over USB, and allow the accessory to connect. Run
   `mage sorcery:labelPrinter` one time. It adds the CUPS queue `PT_P710BT`,
   which sends each job to the printer as it is. The print targets find the
   queue.
5. Run `mage sorcery:testLabels`. It prints 3 labels in one chain, for
   example Avatars, Magics - X/0 and Sites - A-D. Make sure that:
   - the text reads left to right and is not upside down or mirrored,
   - the print is in the middle of the tape,
   - the printer cuts between the labels and after the last label.
6. Run `mage sorcery:printLabels all`, or give a part of the label text, such
   as `Minions` or `"Sites - A-D"`. Separate several parts with `;`, such as
   `"Minions - 7; Tokens"`. The printer cuts after each label.

The print targets print one tape color at a time, in the order of
`labels.toml`. Before each color, the target names the tape and waits:

- Load the tape, then press Enter to print that color.
- Type `s` to skip that color, or `q` to stop.
- After the color prints, type `r` to print it again, or press Enter to go on.

Over USB, the target waits until CUPS finishes the job before it asks for the
next tape.

| Label     | Tape   | Ink   |
| --------- | ------ | ----- |
| Avatars   | Black  | White |
| Minions   | Orange | Black |
| Magics    | Purple | Black |
| Auras     | Pink   | Black |
| Artifacts | Yellow | Black |
| Sites     | Green  | Black |

macOS refuses raw CUPS queues (`lpadmin -m raw`). The queue uses
`internal/ptouch/passthrough.ppd` instead: its filter has no program, so CUPS
sends the job as it is.

A printer paired over Bluetooth makes the serial port
`/dev/cu.PT-P710BT<number>`, and the print targets use that port before the
USB queue. To use a different port or queue, set `PTOUCH_PRINTER` to it.

`mage sorcery:labels` also writes the print job to `runs/labels/labels.bin`.
