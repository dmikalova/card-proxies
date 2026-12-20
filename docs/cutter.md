# Cutter calibration notes

What we learned when we set up the Silhouette Cameo 5 Alpha with
inkscape-silhouette. Read this before you change the cut settings, the mark
search or the driver. `docs/printing.md` has the steps. This file has the
reasons and the test results.

## How the cut works

`mage sorcery:cut` and the other cut targets do these steps:

1. Read `[cut]` in `data/sorcery/proxies.toml`.
2. Place the cards from `assets/layouts.json` in the silhouette-card-maker
   checkout. `internal/sorcery/cut.go` copies the pixel math of
   `page_manager.py`, so the cut lines land on the printed card edges.
3. Write the card outlines to an SVG, 1 user unit to 1 mm. The SVG has one
   path for each card and pass, in the cut order (see [Cut order](#cut-order)).
4. Run `sendto_silhouette.py` from the inkscape-silhouette checkout, with the
   `[cut]` settings as flags. The driver log goes next to the SVG. The driver
   gets 1 pass and `--strategy=zorder`, so it cuts the paths in the SVG order.

The cut lines come from the layout, not from the staged run. A sheet from a
deleted run can still be cut.

## Cut order

Each pass cuts all the cards before the next pass starts:

- Every second pass cuts the cards in the reverse order.
- Each pass starts each card at its next corner: top left, top right, bottom
  right, bottom left, then top left again.
- With `reverse`, every second pass cuts each card counterclockwise.

Before this order, the driver cut all the passes of one card before it went
to the next card. The last cards were cut after the cards around them were
free, and the 1.25 mm strip between two cards could bend away from the blade.
The bottom edges of the bottom row did not cut through on most sheets. The
blade also set down and turned at the same corner of each card in every pass.

## Driver setup

Use the `regmark-size` branch of
`~/Code/github.com/fablabnbg/inkscape-silhouette`. Upstream does not have
these changes yet:

| Commit message                                      | Why                                                       |
| --------------------------------------------------- | --------------------------------------------------------- |
| set the registration mark length and thickness      | Upstream sends a fixed 20 mm x 0.5 mm mark size           |
| set where the registration mark search starts       | Upstream starts the search 10 mm before the mark, on mat  |
| set the mark search start across and down           | The Alpha needs a different start across and down         |
| wait 120 s for the registration mark search         | A tabloid search can take more than the 40 s timeout      |

Traps:

- Do not install `inkex` from PyPI. It needs PyGObject, which needs cairo to
  build. The driver uses the `inkex` in `/Applications/Inkscape.app`.
- Install `libusb1` with pip and `libusb` with brew. On macOS the driver
  imports `usb1`.
- The driver runs `inkscape --version` for its log. macOS stops that launch
  from a terminal and says that Inkscape is damaged. Do not move Inkscape to
  the trash. The cut targets set `INKSCAPE_COMMAND` to a command that does not
  exist, so the driver skips the call.
- Close Silhouette Studio before a cut. It keeps the USB connection.

## Corner radius

The official card images have a 4.8 mm corner radius. The silhouette-card-maker
layout uses 3 mm, so the cut corners were tighter than the real cards.
`corner_radius` in `[cut]` replaces the layout radius.

Method: fit the clear area of each corner of the cached official images, 744
x 1039 px at 300 ppi (63 x 88 mm). A corner of radius r has a clear area of
r squared times (1 - pi / 4). The median of 680 corners is 56.6 px, 4.80 mm.
The range is 4.73 to 4.89 mm.

## Registration marks

silhouette-card-maker prints 20 mm marks, 1 mm thick, 10 mm from the paper
edges. `layouts.json` gives 26.84 mm for tabloid, but `generate_reg_mark`
clamps the length to 20 mm. The 3 mark pattern has a 5 mm square with a 1 mm
outline, about 6 mm across.

The cutter finds the marks with these `[cut]` values:

| Setting           | 4 marks | 3 marks | Note                                             |
| ----------------- | ------- | ------- | ------------------------------------------------ |
| `search_margin_x` | -8      | -5      | Start of the search, across, from the first mark |
| `search_margin_y` | 0       | -10     | Start of the search, down, from the first mark   |
| `mark_thickness`  | 0.5     | 0.5     | Tell the cutter 0.5 mm, not the printed 1 mm     |

`[cut]` holds the 4 mark values. To cut a sheet with 3 marks, set the 3 mark
values in `[cut]` and put `SORCERY_REGISTRATION=3` before each `mage` command.

Search start tests on the Alpha, 4 marks:

| x, y    | Where the sensor started            | Result    |
| ------- | ----------------------------------- | --------- |
| -5, -10 | Too far down, a little too far left | Not found |
| -8, 0   | On the top left mark                | Found     |

The cutter finds the bottom marks from the start point and the mark distance.
A start that is too far down also makes it search below the bottom marks.

Search start tests on the Alpha, 3 marks, with x and y the same:

| Margin | Where the sensor started | Result                         |
| ------ | ------------------------ | ------------------------------ |
| 10, 0  | On the mat               | Not found                      |
| -10    | Near the square          | Not found                      |
| -15    | On the square            | Not found at once              |
| -20    | On the card art          | Timeout, then not found        |

The sensor starts up and left of the point that the driver asks for. It must
start on white paper just before the square. Then x = -5, y = -10 found the
marks.

Rules:

- `mage sorcery:cutDryRun` does not check the marks. The driver fakes the
  search answer in a dry run. Use `mage sorcery:findMarks`: it sends a cut
  with no cut lines, so the cutter searches and the blade does not touch the
  sheet.
- A successful search ends with `done` and a bbox of 0 points.
- A failed search leaves the head where the search stopped. Turn the cutter
  off and on, and load the mat again, before the next try.
- The search start is measured from the mat, not the paper. If the sheet
  moves 1 or 2 mm, for example when you peel a card out, the search can fail.
  Put the sheet back at the grid corner and press it flat.
- The Post-it notes that Silhouette Studio needs are not necessary.
- `SORCERY_REGISTRATION=3` or `4` overrides `cut.registration` for one
  command, for a sheet that was printed with the other pattern.

## End position

Every cut returns the mat to the front, where the cut started
(`--endposition=start`). The driver default, `below`, feeds the mat out the
back and moves the origin down to the end of the cut. Then the next cut lands
lower on the sheet.

## Blade settings

The test sheet was the laminated tabloid calibration sheet, 4 mil laminate on
glossy card stock. `mage sorcery:testCut "<slot>"` cuts one card outline
without marks.

| Slot | Depth | Pressure | Speed | Passes | Reverse | Result                                          |
| ---- | ----- | -------- | ----- | ------ | ------- | ----------------------------------------------- |
| 1    | 7     | 30       | 5     | 2      | off     | Bottom edge rippled, left edge tore             |
| 2    | 7     | 25       | 5     | 3      | off     | Through. Top left corner peeled, bottom rough   |
| 3    | 7     | 22       | 5     | 4      | off     | Best so far. Bottom edge tore on removal        |
| 4    | 7     | 25       | 3     | 3      | off     | Bottom edge did not separate                    |
| 5    | 7     | 22       | 5     | 5      | off     | Clean, but the bottom edge did not separate     |
| 6    | 8     | 22       | 5     | 4      | off     | Bad. The AutoBlade reset its depth for this cut |
| 9    | 7     | 22       | 5     | 5      | on      | Clean on all edges                              |

What the tests show:

- A rippled or torn edge means too much pressure. Add passes, not pressure.
- A slower speed made the cut worse.
- The bottom edge failed in every test until `reverse` was on. These tests
  cut all the passes of one card before the next card. `reverse` cuts every
  second pass the other way.
- Change one setting for each test.
- Cut one test slot for each command. A depth change between two slots in one
  series makes the AutoBlade reset its depth.

Sheet results:

| Sheet | Settings                         | Result                                                   |
| ----- | -------------------------------- | -------------------------------------------------------- |
| 1     | Depth 7, pressure 22, 5 passes   | Good. Bottom edges of bottom left cards not through      |
| 2-4   | Depth 7, pressure 23, 6 passes   | Good. Sheet 4: a few bottom row cards not through        |
| 5     | Depth 7, pressure 24, 6 passes   | Almost perfect                                           |
| 6     | Depth 7, pressure 24, 7 passes   | A few spots still not through                            |
| 7     | Depth 7, pressure 26, 6 passes   | Best cut yet. First sheet cut one pass at a time         |

Add a row for each sheet. Step one setting for each sheet until a sheet cuts
clean: passes first, then pressure, then depth. Keep `[cut]` and the equipment
table in `docs/printing.md` the same as the newest row.
