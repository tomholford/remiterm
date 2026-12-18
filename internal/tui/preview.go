package tui

import (
	"bytes"
	"context"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"remiterm/internal/api"
)

const (
	previewCardMinWidth  = 24
	previewCardMinHeight = 8
	// styleProfileCard: rounded border + Padding(1, 2). Width/Height on the
	// style include that chrome, so the image budget subtracts it.
	previewCardHPad    = 6 // left/right border + padding
	previewCardVPad    = 4 // top/bottom border + padding
	previewTitleLines  = 1
	previewFooterLines = 2 // blank row + one footer line, before wrapping
	previewFooter      = "esc close · o open original"
)

// previewModal is a Canvas overlay for in-TUI stills.
type previewModal struct {
	open    bool
	loading bool
	url     string
	hint    string
	err     string
	gen     uint64
	img     image.Image
}

type previewMsg struct {
	gen uint64
	url string
	img image.Image
	err error
}

func (m Model) openSelectedPreview() (tea.Model, tea.Cmd) {
	if m.store == nil || m.store.len() == 0 {
		m.errMsg = "no messages"
		return m, nil
	}
	idx := m.selected
	if idx < 0 {
		idx = m.store.len() - 1
	}
	list := m.store.list()
	if idx < 0 || idx >= len(list) {
		return m, nil
	}
	return m.openPreviewFor(list[idx])
}

func (m Model) openPreviewFor(msg api.Message) (tea.Model, tea.Cmd) {
	href, hint, ok := previewTarget(m.apiBase, msg)
	if href == "" && !ok {
		m.errMsg = "no media on selected message"
		return m, nil
	}
	m.preview.gen++
	m.preview.open = true
	m.preview.url = href
	m.preview.hint = hint
	m.preview.err = ""
	m.preview.img = nil
	m.showHelp = false
	if !ok {
		m.preview.loading = false
		return m, nil
	}
	m.preview.loading = true
	return m, m.fetchPreviewCmd(href, m.preview.gen)
}

func (m Model) closePreview() (tea.Model, tea.Cmd) {
	// Keep gen so a fetch still in flight cannot match the next open.
	gen := m.preview.gen
	m.preview = previewModal{gen: gen}
	return m, nil
}

func (m Model) fetchPreviewCmd(rawURL string, gen uint64) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, err := fetchPreview(ctx, rawURL, previewMaxBytes)
		if err != nil {
			return previewMsg{gen: gen, url: rawURL, err: err}
		}
		img, _, err := decodeStill(bytes.NewReader(raw), previewMaxBytes)
		if err != nil {
			return previewMsg{gen: gen, url: rawURL, err: err}
		}
		return previewMsg{gen: gen, url: rawURL, img: fitStill(img, previewMaxSide)}
	}
}

func (m Model) applyPreviewMsg(msg previewMsg) (tea.Model, tea.Cmd) {
	if !m.preview.open || msg.gen != m.preview.gen {
		return m, nil
	}
	m.preview.loading = false
	if msg.err != nil {
		m.preview.err = msg.err.Error()
		return m, nil
	}
	m.preview.img = msg.img
	return m, nil
}

func (m Model) handlePreviewKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		return m.closePreview()
	case "ctrl+c":
		return m, tea.Quit
	case "o":
		if m.preview.url == "" {
			m.preview.err = "no url to open"
			return m, nil
		}
		if err := openURL(m.preview.url); err != nil {
			m.preview.err = "open: " + err.Error()
			return m, nil
		}
		m.preview.err = ""
		return m, m.setTransientStatus("opened in browser")
	}
	return m, nil
}

func (m Model) renderPreviewOverlay(base string) string {
	w, h := m.width, m.height
	if w < 20 {
		w = 20
	}
	if h < 8 {
		h = 8
	}
	card := m.renderPreviewCard(previewCardWidth(w), previewCardHeight(h))
	cardW := lipgloss.Width(card)
	cardH := lipgloss.Height(card)
	x := (w - cardW) / 2
	y := (h - cardH) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	c := lipgloss.NewCanvas(w, h)
	c.Compose(lipgloss.NewLayer(base))
	c.Compose(lipgloss.NewLayer(card).X(x).Y(y).Z(1))
	return c.Render()
}

func (m Model) renderPreviewCard(width, height int) string {
	if width < previewCardMinWidth {
		width = previewCardMinWidth
	}
	if height < previewCardMinHeight {
		height = previewCardMinHeight
	}
	var b strings.Builder
	b.WriteString(styleProfileTitle.Render("media preview"))
	b.WriteString("\n")
	if m.preview.hint != "" {
		b.WriteString(styleProfileLabel.Render(m.preview.hint))
		b.WriteString("\n")
	}

	switch {
	case m.preview.loading:
		b.WriteString(styleProfileLabel.Render("loading…"))
		b.WriteString("\n")
	case m.preview.err != "":
		b.WriteString(styleErr.Render(m.preview.err))
		b.WriteString("\n")
	case m.preview.img != nil:
		// Blank lines reserve the interior. Bubble Tea paints the picture
		// over them; the footer stays on the row below.
		_, innerH := previewImageBudget(width, height, m.preview.hint)
		if innerH > 0 {
			b.WriteString(strings.Repeat("\n", innerH))
		}
	}

	b.WriteString("\n")
	b.WriteString(styleProfileLabel.Render(previewFooter))
	return styleProfileCard.Width(width).Height(height).Render(b.String())
}

func previewCardWidth(termW int) int {
	if termW < previewCardMinWidth {
		return previewCardMinWidth
	}
	return termW
}

func previewCardHeight(termH int) int {
	if termH < previewCardMinHeight {
		return previewCardMinHeight
	}
	return termH
}

func previewImageBudget(termW, termH int, hint string) (innerW, innerH int) {
	innerW = previewCardWidth(termW) - previewCardHPad
	if innerW < 1 {
		innerW = 1
	}
	footerLines := 1 + previewWrappedLines(previewFooter, innerW)
	innerH = previewCardHeight(termH) - previewCardVPad - previewTitleLines - footerLines - previewWrappedLines(hint, innerW)
	if innerH < 1 {
		innerH = 1
	}
	return innerW, innerH
}

// previewWrappedLines is how many rows lipgloss gives s at width.
// The card wraps its body to the inner width, so the image has to start
// below the hint's wrapped rows, not below a single source line.
func previewWrappedLines(s string, width int) int {
	if s == "" {
		return 0
	}
	if width < 1 {
		width = 1
	}
	return lipgloss.Height(lipgloss.NewStyle().Width(width).Render(s))
}

// previewTerm is the canvas size renderPreviewOverlay uses.
func (m Model) previewTerm() (w, h int) {
	w, h = m.width, m.height
	if w < 20 {
		w = 20
	}
	if h < 8 {
		h = 8
	}
	return w, h
}

// previewImageSize fits img into maxCols×maxRows cells.
// Width is the budget first; height follows the picture and the terminal's
// cell size, then the other side is clamped. A zero ImageSupportMsg uses
// Bubble Tea's default 10×20 cell.
func previewImageSize(img image.Image, maxCols, maxRows int, sup tea.ImageSupportMsg) (cols, rows int) {
	if img == nil || maxCols < 1 || maxRows < 1 {
		return 0, 0
	}
	cols, rows = sup.ImageSize(img, maxCols, 0)
	if rows > maxRows {
		cols, rows = sup.ImageSize(img, 0, maxRows)
	}
	if cols > maxCols {
		cols, rows = sup.ImageSize(img, maxCols, 0)
	}
	if rows > maxRows {
		rows = maxRows
	}
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return cols, rows
}

// previewImage is the picture placed over the preview card.
// Coordinates match the card's content origin: centered card, then border
// and padding, then the title and optional hint.
func (m Model) previewImage() (tea.Image, bool) {
	if !m.preview.open || m.preview.loading || m.preview.err != "" || m.preview.img == nil {
		return tea.Image{}, false
	}
	termW, termH := m.previewTerm()
	cardW := previewCardWidth(termW)
	cardH := previewCardHeight(termH)
	cardX := max(0, (termW-cardW)/2)
	cardY := max(0, (termH-cardH)/2)
	innerW, innerH := previewImageBudget(termW, termH, m.preview.hint)
	cols, rows := previewImageSize(m.preview.img, innerW, innerH, m.imageSupport)
	if cols < 1 || rows < 1 {
		return tea.Image{}, false
	}
	x := cardX + previewCardHPad/2
	y := cardY + previewCardVPad/2 + previewTitleLines + previewWrappedLines(m.preview.hint, innerW)
	clip := image.Rect(x, y, x+cols, y+rows).Intersect(image.Rect(0, 0, termW, termH))
	if clip.Empty() {
		return tea.Image{}, false
	}
	return tea.Image{
		Image:  m.preview.img,
		X:      x,
		Y:      y,
		Width:  cols,
		Height: rows,
		Clip:   &clip,
	}, true
}

func (m Model) detailOpenPreview() (tea.Model, tea.Cmd) {
	it, ok := m.detailSelectedItem()
	if !ok || it.Kind == chainMissingParent {
		m.errMsg = "no message selected"
		return m, nil
	}
	return m.openPreviewFor(it.Msg)
}
