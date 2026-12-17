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
| Cutting template     | `cutting_templates/tabloid-standard-v5.studio3`          |
| Cards per sheet      | 16 (4 x 4)                                               |
| Cut settings         | Not recorded yet. Add them here after the first good cut |

The back offset is correct only for this printer, paper, feed and flip. If one
of them changes, calibrate again (see [Calibrate](#calibrate)).

## Setup on a new computer

1. Install Go, mage and Silhouette Studio.
2. Clone this repository to `~/Code/github.com/dmikalova/card-proxies`.
3. Clone silhouette-card-maker to
   `~/Code/github.com/Alan-Cha/silhouette-card-maker`, and make its `venv`:

   ```bash
   cd ~/Code/github.com/Alan-Cha/silhouette-card-maker && python3 -m venv venv && venv/bin/pip install -r requirements.txt
   ```

4. Stage the run again. The `runs/` and `cache/` directories are not in git:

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

1. Open `tabloid-standard-v5.studio3` in Silhouette Studio.
2. Put the sheet on the mat at the top left of the grid, front side up. The
   black registration square is at the top left. Align the paper edge, not the
   lamination edge.
3. Cover the bottom left card with a light-colored Post-it note. This card is
   near the L registration mark and can confuse the sensor.
4. Set the pinch rollers for the mat. Load the mat against the notch.
5. Set the cut settings from the table above.
6. Click Send. Remove the Post-it note after registration and before the cut
   starts.
7. Before you eject the mat, lift a corner and check the cut. If the cut is
   not through, send the job again.
8. Eject the mat. Peel the cards off.
9. Run the cut cards through the laminator again to seal the edges.

On the test sheet, check the cut edges, the corners, and how the backs align
with the fronts. If the corners or edges show white, change `--extend_edges`
or `--extend_corners` in `proxies.toml` and run `mage sorcery:pdf` again.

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
