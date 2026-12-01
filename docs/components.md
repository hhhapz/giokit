# Components

Every component in `kit/ui` and `kit/x` is a struct of props laid out with a `*kit.Theme` and a pointer to its persistent state:

```go
// 1. Handle events before layout.
if id, ok := v.lang.Update(gtx); ok {
	v.langID = id
}

// 2. Rebuild props each frame and pass state by pointer.
ui.Select{
	ID:       "lang",
	Options:  []ui.Choice{{ID: "en", Label: "English"}, {ID: "fr", Label: "Français"}},
	Selected: v.langID,
}.Layout(gtx, th, &v.lang)
```

- **Controlled values:** Props carry the current value (`Selected`, `Checked`, `On`, `Value`, `Open`). State pointers hold cross-frame interaction state (focus tags, scroll offsets, hover timing, open popups). Never copy a state struct after its first layout.
- **IDs and sub-parts:** Every interactive component takes an `ID`. Internal sub-parts use `<ID>/<part>` via `kit.Part` (such as `lang/field` or `qty/plus`). Spoken screen-reader labels default to visible text; icon-only controls require an explicit `Label`.
- **Control sizing:** `Button`, `TextField`, `NumberField`, `Select`, `Combobox`, and `DateField` accept `Size` (`kit.ControlSmall`, `kit.ControlMedium`, `kit.ControlLarge`, or `kit.ControlDefault` to inherit `th.Controls`) and share exact pixel heights at each size.

## Buttons, Toggles, and Sliders

| Component | State | Event | Notes |
|---|---|---|---|
| `ui.Button{ID, Text, Icon, Label, Style, Size}` | `*kit.Clickable` | `c.Clicked(gtx)` | Styles: `ui.Secondary` (default), `ui.Primary`, `ui.Solid`, `ui.Ghost`, `ui.Danger`, or a custom `ui.ButtonStyle`. |
| `ui.IconButton{ID, Icon, Label, Active}` | `*kit.Clickable` | `c.Clicked(gtx)` | Square icon-only button; `Label` is required. |
| `ui.Link{ID, Text}` | `*kit.Clickable` | `c.Clicked(gtx)` | Inline accent link with hover/focus underline. |
| `ui.Toolbar{ID, Actions}` | `*ui.ToolbarState` | `st.Update(gtx) (string, bool)` | Wrapping bar of `ui.ToolbarAction{ID, Text, Icon, Style, Disabled}`; sub-IDs `<ID>/<action.ID>`. |
| `ui.Checkbox{ID, Label, Checked}` | `*kit.Clickable` | `c.Clicked(gtx)` | Controlled boolean checkbox. |
| `ui.Switch{ID, Label, On}` | `*kit.Clickable` | `c.Clicked(gtx)` | Animated toggle switch. |
| `ui.Radio{ID, Label, Selected}` | `*kit.Clickable` | `c.Clicked(gtx)` | Single radio button. |
| `ui.Slider{ID, Label, Value}` | `*ui.SliderState` | `st.Update(gtx) (float32, bool)` | `[0, 1]` slider supporting drag, arrows, `Home`/`End`, and mouse wheel while focused. |
| `ui.Stepper{ID, Label, Value}` | `*ui.StepperState` | `st.Update(gtx) (int, bool)` | Step buttons (`<ID>/minus`, `<ID>/plus`) reporting `-1` or `+1`. |

To define your own button variant, pass any `func(th *kit.Theme, st kit.State) (kit.Surface, color.NRGBA)` as `Button.Style`:

```go
warnStyle := func(th *kit.Theme, st kit.State) (kit.Surface, color.NRGBA) {
	return kit.Surface{Bg: th.StateColor(th.WarnBg, st), Border: th.Warn, Radius: th.Radius}, th.Warn
}
```

## Forms, Text Fields, and Pickers

| Component | State | Event / Value | Notes |
|---|---|---|---|
| `ui.TextField{ID, Placeholder, Label, Icon, Password, Size}` | `*widget.Editor` | `editor.Text()` | Single-line text input (masked when `Password: true`). |
| `ui.TextArea{ID, Placeholder, Label, Lines}` | `*widget.Editor` | `editor.Text()` | Multi-line editor sized to at least `Lines`. |
| `ui.NumberField{ID, Placeholder, Label, Min, Max, Step, Size}` | `*ui.NumberFieldState` | `st.Update(gtx) (float64, bool)` | Numeric editor with `-`/`+` buttons, arrow stepping, and range validation when `Max > Min`. Initialize with `st.SetValue(v)`. |
| `ui.Select{ID, Options, Selected, Option, Size}` | `*ui.SelectState` | `st.Update(gtx) (string, bool)` | Dropdown over `[]ui.Choice`. Trigger `<ID>/field`, options `<ID>/<choice.ID>`. |
| `ui.Combobox{ID, Placeholder, Options, Size}` | `*ui.ComboboxState` | `st.Editor.Text()` | Free-text editor with filtered popup suggestions (`<ID>/opt/<choice.ID>`). |
| `ui.DateField{ID, Value, Placeholder, Format, SundayFirst, Size}` | `*ui.DateFieldState` | `st.Update(gtx) (time.Time, bool)` | Date input with day/month/year popover calendar (`<ID>/view`, `<ID>/prev`, `<ID>/next`, `<ID>/YYYY-MM-DD`). |
| `ui.Form{ID, Fields}` | Stateless | None | Lays out `[]ui.FormField{ID, Label, Help, Error, Control}` in two columns, or stacked below `th.NarrowWidth`. |
| `ui.FieldError{Message}` | Stateless | None | Standalone validation error line below a control when not using `ui.Form`. |

### Pattern: Responsive Form with Validation

```go
nameCheck := th.Required("name", v.nameEditor.Text())
portErr := v.portState.Error()

ui.Form{
	ID: "server-form",
	Fields: []ui.FormField{
		{
			ID:    "name-row",
			Label: "Host name",
			Help:  "Shown in the connection switcher.",
			Error: nameCheck.Message,
			Control: func(gtx layout.Context) layout.Dimensions {
				return ui.TextField{ID: "name", Placeholder: "prod-db"}.Layout(gtx, th, &v.nameEditor)
			},
		},
		{
			ID:    "port-row",
			Label: "Port",
			Error: portErr,
			Control: func(gtx layout.Context) layout.Dimensions {
				return ui.NumberField{ID: "port", Min: 1, Max: 65535, Step: 1}.Layout(gtx, th, &v.portState)
			},
		},
	},
}.Layout(gtx, th)
```

## Menus, Modal Dialogs, and Toasts

| Component | State | Event | Notes |
|---|---|---|---|
| `ui.Menu{ID, Items, Trigger}` | `*ui.MenuState` | `st.Update(gtx) (string, bool)` | Anchored menu of `[]ui.MenuItem{ID, Label, Icon, Shortcut, Danger, Disabled, Divider}`. |
| `ui.ContextMenu{ID, Items, Content}` | `*ui.MenuState` | `st.Update(gtx) (string, bool)` | Opens on right-click at pointer or `Shift+F10` on the focused control. |
| `ui.CommandPalette{ID, Actions, Page}` | `*ui.CommandPaletteState` | Runs `Action.Run` | Fuzzy-searchable modal command picker; open with `st.Open()`. |
| `ui.DialogContent{Title, Body, Actions}` | Stateless | None | Standard dialog layout placed inside `th.Modal`. |
| `ui.ToastHost{ID, Page, Duration}` | `*ui.Toasts` | Auto-dismisses | Stacked status notifications pushed via `toasts.Push(status, title, body)`. |
| `ui.Tooltip{ID, Text, Content}` | `*ui.TooltipState` | None | Floating label shown on hover delay or keyboard focus; `Escape` hides it. |

### Pattern: Modal Confirmation Dialog and Toasts

Wrap your root page in `ui.ToastHost` and `th.Modal` so dialogs dim the window, disable background controls, and trap `Tab` focus automatically:

```go
// In handle(gtx):
if v.openDeleteBtn.Clicked(gtx) {
	v.confirmDelete.Show()
}
if v.cancelBtn.Clicked(gtx) {
	v.confirmDelete.Hide()
}
if v.confirmBtn.Clicked(gtx) {
	v.deleteRecord()
	v.confirmDelete.Hide()
	v.toasts.Push(kit.StatusGood, "Record deleted", "")
}

// In layout(gtx):
ui.ToastHost{Page: func(gtx layout.Context) layout.Dimensions {
	return th.Modal(gtx, &v.confirmDelete, "delete-modal", v.pageContent, func(gtx layout.Context) layout.Dimensions {
		return ui.DialogContent{
			Title: "Delete this record?",
			Body: func(gtx layout.Context) layout.Dimensions {
				return th.Paragraph(gtx, "This action cannot be undone.", th.Muted)
			},
			Actions: []layout.Widget{
				func(gtx layout.Context) layout.Dimensions {
					return ui.Button{ID: "cancel", Text: "Cancel"}.Layout(gtx, th, &v.cancelBtn)
				},
				func(gtx layout.Context) layout.Dimensions {
					return ui.Button{ID: "confirm", Text: "Delete", Style: ui.Danger}.Layout(gtx, th, &v.confirmBtn)
				},
			},
		}.Layout(gtx, th)
	})
}}.Layout(gtx, th, &v.toasts)
```

## Collections: Lists, Trees, Tables, and Reordering

All collections act as a single `Tab` stop (`kit.FocusGroup`) with arrow keys, `Home`/`End`, and alphanumeric type-ahead. Setting `Multiple: true` on `SelectableList`, `Tree`, or `DataTable` enables multi-selection (`Cmd`/`Ctrl`+click toggles, `Shift`+click and `Shift`+Up/Down select ranges, `Cmd`/`Ctrl`+A selects all).

| Component | State | Event | Notes |
|---|---|---|---|
| `ui.SelectableList{ID, Items, Selected, Chosen, Multiple, Item}` | `*ui.SelectableListState` | `st.Update(gtx) (ui.SelectionEvent, bool)` | Virtualized list of `[]ui.Choice`; custom row content via `Item`. |
| `ui.Tree{ID, Roots, Selected, Chosen, Multiple, Node}` | `*ui.TreeState` | `st.Update(gtx) (ui.SelectionEvent, bool)` | Hierarchical `[]ui.TreeNode{ID, Label, Children}`. `Right`/`Left` expand and collapse; `st.SetExpanded(id, open)` controls expansion in code. |
| `ui.DataTable{ID, Columns, Rows, Selected, Chosen, Multiple, Cell}` | `*ui.DataTableState` | `st.Update(gtx) (ui.SelectionEvent, bool)` | Virtualized table with sticky sortable headers (`<ID>/sort/<col.ID>`). |
| `ui.ReorderList{ID, Items, Item}` | `*ui.ReorderListState` | `st.Update(gtx) (from, to int, ok bool)` | Drag and keyboard reorderable list; apply moves with `ui.Move(slice, from, to)`. |

### Pattern: Custom Cell Rendering and Numeric Sorting in `DataTable`

Strings in `DataRow.Cells` serve as the spoken accessibility label, type-ahead text, and sort input. Set `DataColumn.Compare` for numeric or date columns, and `DataTable.Cell` to render badges or custom widgets in specific columns:

```go
ui.DataTable{
	ID: "jobs",
	Columns: []ui.DataColumn{
		{ID: "name", Title: "Job"},
		{ID: "duration", Title: "Seconds", Width: 100, Align: layout.E, Compare: compareFloatStrings},
		{ID: "status", Title: "Status", Width: 120},
	},
	Rows:     v.rows,
	Selected: v.selectedJob,
	Cell: func(gtx layout.Context, r ui.DataRow, col int) layout.Dimensions {
		if col == 2 {
			return ui.Badge{Status: statusFor(r.Cells[2]), Text: r.Cells[2]}.Layout(gtx, th)
		}
		return th.Text(gtx, r.Cells[col], th.Type.Body, th.Fg, kit.Regular)
	},
}.Layout(gtx, th, &v.jobsTable)
```

## Navigation, Display, and Specialized Widgets

| Component | State | Notes |
|---|---|---|
| `ui.Tabs{ID, Items, Selected, Style}` | `*ui.TabsState` | `ui.TabsUnderline` or `ui.TabsSegmented`; single `Tab` stop navigated with `Left`/`Right`. |
| `ui.Disclosure{ID, Title, Trailing, Open, Body}` | `*ui.Collapsible` | Single expandable section with animated chevron (`c.Clicked(gtx)`). |
| `ui.Accordion{ID, Sections, Open}` | `*ui.AccordionState` | Mutually exclusive expandable `[]ui.AccordionSection{ID, Title, Body}`. |
| `ui.Breadcrumbs{ID, Path}` | `*ui.BreadcrumbsState` | Clickable trail of `[]ui.Breadcrumb{ID, Label}`; final crumb is plain text. |
| `ui.NavItem{ID, Label, Trailing, Active}` | `*kit.Clickable` | Sidebar item with active bar and optional badge text. |
| `ui.Badge{Status, Text}` / `ui.Banner{Status, Title, Body}` | Stateless | Status pills and callouts (`kit.StatusInfo`, `StatusGood`, `StatusWarn`, `StatusBad`). |
| `ui.Stat{Title, Value, ValueColor}` / `ui.EmptyState{...}` | Stateless / `*kit.Clickable` | Metric summary cards and empty-list placeholders. |
| `ui.Kbd{Chord}` / `ui.ShortcutList{Groups}` | Stateless | Keycap badges and multi-group keyboard shortcut help tables. |
| `ui.Artwork{ID, Label, Size}` | `*kit.Image` | Cached bitmap (`img.Set(rgba)`) with rounded frame and `kit.RoleImage` alt-text. |
| `x.LogView{ID, Buffer}` (`kit/x`) | `*x.LogViewState` | Virtualized monospace log viewer over a ring `x.LogBuffer` with incremental `Filter` and `MinLevel`, auto-tailing, and a floating `<ID>/jump` button. |
| `x.Lyrics{ID, Lines, At}` (`kit/x`) | `*x.LyricsState` | Time-synced scrolling transcript that highlights `x.ActiveLyric` and pauses `Follow` on manual scroll. |

## Building Your Own Custom Components

Components in `kit/ui` have no private access to `kit`; you build custom controls from the exact same primitives.

### 1. Custom Clickable Control (`th.Press`)

`th.Press` turns any drawing into a pointer-pressable, keyboard-focusable (`Tab`, `Enter`, `Space`), motion-animated control and passes the current frame's `kit.State{Hovered, Pressed, Focused, Hover}` into your callback:

```go
type ColorSwatch struct {
	ID    string
	Label string
	Color color.NRGBA
}

func (s ColorSwatch) Layout(gtx layout.Context, th *kit.Theme, c *kit.Clickable) layout.Dimensions {
	return th.Press(gtx, c, s.ID, func(gtx layout.Context, st kit.State) layout.Dimensions {
		kit.RoleButton.Add(gtx.Ops)
		semantic.LabelOp(s.Label).Add(gtx.Ops)
		fill := th.StateColor(s.Color, st)
		return kit.Box(gtx, 28, th.Styled(kit.Surface{
			Bg:     fill,
			Border: th.Border,
			Radius: th.RadiusSm(),
			Focus:  st.Focused,
		}), nil)
	})
}
```

Rules for custom controls:
- Read `st.Hovered`, `st.Pressed`, and `st.Focused` inside `th.Press`'s callback, never before layout.
- Emit a `kit.Role` (`kit.RoleButton.Add(gtx.Ops)`) and a human `semantic.LabelOp` inside the callback so screen readers and `kittest.ByRole` see it.
- If your control has custom state with an `Update(gtx)` method (instead of `*kit.Clickable`), record `!gtx.Enabled()` during `Layout` and ignore events in `Update` while disabled so `th.Disable` blocks all input.
- Add a `conform.Case` (`kittest/conform`) in your tests to verify hover, click, `Tab`, `Enter`/`Space`, focus ring visibility, disabled behavior, and contrast across themes and scales.

### 2. Custom Single-Tab-Stop Composite (`kit.FocusGroup`)

To make a custom grid, sidebar, or canvas act as one `Tab` stop navigated with arrow keys:
1. Call `grp.Join(&itemClickable, isItemActive)` for each member in your `handle` pass.
2. Wrap the container in `kit.KeyContext`, register `kit.OnAction` handlers (`ActMoveUp`, `ActMoveDown`, `ActConfirm`, etc.), and call `grp.Layout(gtx, id, widget)`:

```go
// In handle(gtx):
for i, item := range v.items {
	c := v.clicks.Get(item.ID)
	v.group.Join(c, item.ID == v.activeID)
	if c.Clicked(gtx) {
		v.activeID = item.ID
	}
}

// In layout(gtx):
kit.KeyContext(gtx, "palette-grid", func(gtx layout.Context) layout.Dimensions {
	step := func(delta int) func() {
		return func() {
			idx := max(0, min(len(v.items)-1, v.indexOf(v.activeID)+delta))
			v.activeID = v.items[idx].ID
		}
	}
	kit.OnAction(gtx, kit.ActMoveUp, step(-1))
	kit.OnAction(gtx, kit.ActMoveDown, step(1))
	return v.group.Layout(gtx, "grid", v.drawGridItems)
})
```
