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
| Cut settings         | `[cut]` in `data/sorcery/proxies.toml`. Not tested yet   |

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
   cd ~/Code/github.com/fablabnbg/inkscape-silhouette && git checkout regmark-size && python3 -m venv venv && venv/bin/pip install -r requirements.txt Pillow typing_extensions pytest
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
- The PDF is `runs/sorcery/<date-time>/sorcery.pdf`.
- The pages alternate: odd pages are fronts, even pages are backs. One sheet
  is two pages.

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
2. Print the fronts. In Paper Handling, set Sheets to Print to Odd Only.
3. Write the sheet number in pencil in a corner margin of each sheet, outside
   the cards.
4. Let the ink dry.
5. Flip each sheet on the long edge, like a book page. Feed the arrow edge
   first again.
6. Print the backs. Set Sheets to Print to Even Only. Feed the sheets in
   number order. If the printer stacks them in reverse, set Sheet Order to
   Reverse.

For the test sheet, print Range 1 to 1, flip, then Range 2 to 2.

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

### Before the first cut

1. Connect the cutter with the USB cable and turn it on.
2. Do a dry run. It sends nothing to the cutter:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:cutDryRun
   ```

3. Open `cut.svg` in a browser. Make sure that it shows 16 cards, 4 x 4.
4. Put a laminated scrap of card stock at the top left of the mat, and load
   the mat.
5. Cut a 10 mm test square. It uses no registration marks:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:testCut
   ```

6. Peel the square. If the cut is not through, increase `pressure` or
   `passes` in `[cut]`. If the lamination tears or the edge ripples, decrease
   `pressure`. Cut again until the square comes out clean.

### Cut a sheet

1. Put the sheet on the mat at the top left of the grid, front side up. Align
   the paper edge, not the lamination edge.
2. Set the pinch rollers for the mat. Load the mat against the notch.
3. Cut the sheet:

   ```bash
   cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:cut
   ```

4. Before you eject the mat, lift a corner and check the cut. If the cut is
   not through, run `mage sorcery:cut` again.
5. Eject the mat. Peel the cards off.
6. Run the cut cards through the laminator again to seal the edges.

If the cutter does not find the registration marks, cover the cards next to
the marks with light-colored Post-it notes and cut again. Remove the notes
after the cutter finds the marks and before the cut starts.

On the test sheet, check the cut edges, the corners, and how the backs align
with the fronts:

- If the cut is shifted against the print, set `x_offset` and `y_offset` in
  `[cut]`, in mm. A positive x moves the cut right. A positive y moves it down.
- If the corners or edges show white, change `--extend_edges` or
  `--extend_corners` in `proxies.toml` and run `mage sorcery:pdf` again.

When a sheet cuts clean, update the cut settings row of the table above.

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

Do this after all the sheets are cut:

```bash
cd ~/Code/github.com/dmikalova/card-proxies && mage sorcery:record && git add data/sorcery/printed.json && git commit -m "feat: record the Sorcery proxy run" && git push
```

The next run skips the recorded cards.
