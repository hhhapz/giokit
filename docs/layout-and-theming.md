# Layout and Theming

## Laying Out Views with `kit.Flex`

`kit.Flex` handles rows, columns, gaps between children, padding, card backgrounds, borders, and width/height limits in one struct:

```go
kit.Flex{
	Axis:   layout.Horizontal,
	Align:  layout.Middle,
	Gap:    kit.Space2,
	PadX:   kit.Space4,
	PadY:   kit.Space3,
	Bg:     th.Panel,
	Border: th.Border,
	Radius: th.RadiusLg(),
	FillW:  true,
}.Layout(gtx, th,
	kit.Rigid(func(gtx layout.Context) layout.Dimensions {
		return th.Heading(gtx, "Invoices")
	}),
	kit.Flexed(1, kit.Grow), // Pushes trailing controls to the right edge
	kit.Rigid(func(gtx layout.Context) layout.Dimensions {
		return ui.Button{ID: "new", Text: "New Invoice", Icon: kit.IconPlus, Style: ui.Primary}.Layout(gtx, th, &v.newBtn)
	}),
)
```

### Common Layout Patterns

- **Spacing scale (`kit.SpaceN`):** Use `kit.Space0p5` (2dp), `kit.Space1` (4dp), `kit.Space1p5` (6dp), `kit.Space2` (8dp), `kit.Space2p5` (10dp), `kit.Space3` (12dp), `kit.Space4` (16dp), `kit.Space5` (20dp), `kit.Space6` (24dp), `kit.Space8` (32dp), `kit.Space10` (40dp), `kit.Space12` (48dp). `kit.Flex` passes `Gap` and `Pad*` through `th.Space(...)`, so changing `th.Density` scales layout spacing automatically.
- **Pushing items apart:** In a horizontal row, insert `kit.Flexed(1, kit.Grow)` as a spacer, or set `Justify: layout.SpaceBetween` with `FillW: true`. (A `Flexed` closure returning zero size claims no space.)
- **Fixed sizes:** Wrap a field or button in `kit.Fixed(240, widget)` to give it an exact width in `dp`, or use `kit.Box(gtx, size, surface, widget)` for fixed square boxes (such as custom indicators or swatches).
- **Conditional children inside `Flex`:** Because `Flex.Gap` places a spacer between every entry in `children`, omit hidden children from the slice instead of returning an empty `layout.Dimensions{}` (which would leave a double gap).
- **Wrapping tag/button bars:** Use `kit.Flow(gtx, th.Space(kit.Space2), th.Space(kit.Space2), widgets...)` to wrap items onto new lines when horizontal space runs out.
- **Aligned static columns:** Use `kit.Table{Cols: []kit.Column{...}}` (`Header`, `Row`, `Cells`) when laying out a small set of aligned key-value or summary columns without virtualization.

## Responsive Layouts and Split Panes

### Adapting to Narrow Windows

Check `gtx.Constraints.Max.X` against a `dp` threshold (such as `th.NarrowWidth`, 560dp by default, or your own breakpoint) to switch between side-by-side and stacked layouts:

```go
narrow := gtx.Constraints.Max.X < gtx.Dp(720)
if narrow {
	return kit.Col(gtx,
		kit.Rigid(v.sidebar),
		kit.Flexed(1, v.content),
	)
}
return ui.Split{
	ID:   "main-split",
	Axis: layout.Horizontal,
	Min:  th.PaneMinSize,
	A:    v.sidebar,
	B:    v.content,
}.Layout(gtx, th, &v.split)
```

`ui.Form` automatically stacks labels above fields when its available width falls below `th.NarrowWidth`.

### Resizable Panes (`ui.Split`)

`ui.Split` divides an area into two panes separated by a draggable and keyboard-focusable divider. `SplitState.Ratio` holds the split position in `(0, 1)` (defaulting to `0.5` when zero; set `v.split.Ratio = 0.25` at startup for a narrower sidebar). Nest two `ui.Split`s for a three-pane IDE or mail layout.

## Scrolling Lists

- **Standard virtualized vertical scrolling (`th.List`):**
  Keep a `kit.List` on your state struct and call `th.List(gtx, &v.list, "items", len(v.items), rowFunc)`. Only visible items are laid out, wheel notches glide smoothly, and the scrollbar overlays the edge without stealing horizontal width from rows. Call `v.list.ScrollIntoView(index)` to reveal an item programmatically.
- **Chat feeds and live queues (`th.AnchoredList`):**
  When items are prepended, inserted, or reordered above the viewport, index-based scroll positions jump. Keep a `kit.AnchoredList` and pass the slice of stable item IDs (`th.AnchoredList(gtx, &v.feed, "feed", ids, rowFunc)`) to keep the first visible item anchored in place.

## Choosing, Generating, and Customizing Themes

Create your `*kit.Theme` once at startup (constructing a theme builds a `text.Shaper`, which is too expensive to run every frame):

- **Built-in presets:** `kit.Dark()`, `kit.Light()`, `kit.Black()`, `kit.Pink()`, `kit.CatppuccinLatte()`, `kit.CatppuccinFrappe()`, `kit.CatppuccinMacchiato()`, `kit.CatppuccinMocha()`, or iterate `kit.Presets()` to build a theme switcher.
- **Generating from a brand or accent color:**
  ```go
  th := kit.Generate(kit.Seed{
  	Name:   "Ocean",
  	Accent: color.NRGBA{R: 0x22, G: 0x99, B: 0xdd, A: 0xff},
  	Dark:   true,
  })
  ```
  `kit.Generate` synthesizes all 21 `Palette` roles in OKLCH space and fits text tokens against every surface (`Palette.Legible`) so normal text meets WCAG AA contrast (>= 4.5:1).
- **High-contrast mode:**
  ```go
  th.Palette = th.Palette.WithContrast(th.Dark, 1.0) // Pushes text toward AAA (7:1) and borders to 3:1
  ```
- **Restyling a section (`th.Derive`):**
  `Derive` clones a theme's fields while sharing its `Shaper`, making it cheap to call for dense toolbars, sidebars, or custom cards:
  ```go
  dense := th.Derive(func(t *kit.Theme) {
  	t.Density = 0.85
  	t.Controls = kit.ControlSmall
  	t.Radius = 4
  })
  ```
- **Reduced motion:** Setting `th.Motion = 0` disables all `kit.Tween` transitions and renders `th.Spinner` statically. Always pass animation durations through `th.Dur(kit.DurFast)` so `Motion` applies.
- **W3C Design Tokens (DTCG):** Export any theme to JSON (compatible with Figma Tokens Studio and Style Dictionary) via `data, err := th.Tokens()`, and load token files back via `th, err := kit.ThemeFromTokens(data, kit.Dark())`.

### Palette Tokens Reference

| Group | Tokens | Typical Use |
|---|---|---|
| Surfaces | `Bg`, `Panel`, `Surface`, `Hover`, `Overlay`, `Scrim` | Window background (`Bg`), cards/sidebars (`Panel`), inputs/buttons (`Surface`), row hover (`Hover`), menus/dialogs (`Overlay`), modal backdrop (`Scrim`). |
| Text | `Fg`, `Muted`, `Dim` | Primary copy (`Fg`), secondary labels (`Muted`), placeholders and timestamps (`Dim`). |
| Borders & Ring | `Border`, `Divider`, `Focus` | Control/card outlines (`Border`), subtle hairlines (`Divider`), keyboard focus rings (`Focus`). |
| Accent | `Accent`, `AccentBg`, `AccentBorder`, `OnAccent` | Links and active indicators (`Accent`), selected/tinted fills (`AccentBg`), solid button text (`OnAccent`). |
| Status | `Good`/`GoodBg`, `Warn`/`WarnBg`, `Bad`/`BadBg` | Completed (`Good`), needs attention (`Warn`), destructive/error (`Bad`). |

## Fonts, International Text, and Icons

### Bundled Font Sets (`kit/fonts`)

`giokit` disables automatic OS font fallback so layouts and glyphs render identically on every machine. Four SIL Open Font License sets are available in `kit/fonts` (only the constructors you call are linked into your binary):

- `fonts.Go()` (default: Go Regular + Go Mono)
- `fonts.Inter()` (Inter + JetBrains Mono)
- `fonts.Plex()` (IBM Plex Sans + IBM Plex Mono)
- `fonts.Atkinson()` (Atkinson Hyperlegible + JetBrains Mono)

Apply a font set once at startup with `th.UseFonts(fonts.Inter())`. To populate a font-picker dropdown without parsing every font family upfront, list `fonts.Names()` and load the chosen set with `fonts.ByName(name)`.

### Opt-In System Fallback for CJK and International Scripts

When displaying user-authored text in scripts outside the bundled Latin/Cyrillic/Greek coverage (such as Japanese, Chinese, Korean, or Arabic), locate an installed system fallback face and rebuild the shaper with it appended after your bundled faces:

```go
set := fonts.Inter()
if cjk, err := fonts.SystemCJK(); err == nil {
	faces := append(slices.Clone(set.Faces), cjk...)
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
}
```

`fonts.SystemFallback(sampleRunes, preferredFamilies...)` does the same for any sample rune slice, renaming the returned face internally so it is used strictly to fill missing runes and never overrides your primary UI typeface.

### Typography Helpers and Vector Icons

- **Text helpers on `Theme`:** `th.Heading(gtx, s)`, `th.Caption(gtx, s)`, `th.Text(gtx, s, th.Type.Body, th.Fg, kit.Medium)`, `th.Paragraph(gtx, s, th.Fg)`, `th.Code(gtx, s, th.Type.Small, th.Fg)`, `th.CodeBlock(gtx, s, th.Type.Small, th.Fg)`, and `th.StyledText(gtx, kit.TextSpan{...})`.
- **Icons (`kit.Icon`):** Never use Unicode dingbats (`✓`, `▾`, `↻`), which are absent from bundled fonts. Pass a `kit.Icon` (`IconCheck`, `IconChevronDown/Up/Left/Right`, `IconPlus`, `IconMinus`, `IconX`, `IconArrowDown`, `IconSearch`, `IconSettings`, `IconMenu`, `IconMore`, `IconInfo`, `IconAlert`, `IconCircleCheck`, `IconCircleX`, `IconSun`, `IconLayout`) or write your own `func(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions` using filled vector paths.
