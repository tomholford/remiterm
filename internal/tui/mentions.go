package tui

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"

	"remiterm/internal/api"
)

func isHandleRune(r rune) bool {
	return (r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') ||
		r == '_' || r == '.' || r == '-'
}

// findMentionSpans returns byte ranges [start, end) for every case-insensitive
// @handle or ~handle mention with handle-char boundaries.
func findMentionSpans(text, handle string) [][2]int {
	h := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(handle), "@"), "~"))
	if h == "" || text == "" {
		return nil
	}
	lower := strings.ToLower(text)
	// Walk original text indices only when byte lengths match; fall back safely on rare Unicode case folding.
	if len(lower) != len(text) {
		return nil
	}
	var spans [][2]int
	hLen := len(h)
	for i := 0; i < len(lower); {
		ch := lower[i]
		if ch != '@' && ch != '~' {
			i++
			continue
		}
		if i > 0 {
			prev, _ := utf8.DecodeLastRuneInString(lower[:i])
			if isHandleRune(prev) {
				i++
				continue
			}
		}
		end := i + 1 + hLen
		if end <= len(lower) && lower[i+1:end] == h {
			if end < len(lower) {
				next, _ := utf8.DecodeRuneInString(lower[end:])
				if isHandleRune(next) {
					i++
					continue
				}
			}
			spans = append(spans, [2]int{i, end})
			i = end
			continue
		}
		i++
	}
	return spans
}

// mentionsHandle reports whether text mentions handle via @handle or ~handle.
func mentionsHandle(text, handle string) bool {
	return len(findMentionSpans(text, handle)) > 0
}

// highlightMentions styles matched @handle and ~handle tokens inside text.
func highlightMentions(text, handle string, style lipgloss.Style) string {
	spans := findMentionSpans(text, handle)
	if len(spans) == 0 {
		return text
	}
	var b strings.Builder
	pos := 0
	for _, sp := range spans {
		b.WriteString(text[pos:sp[0]])
		b.WriteString(style.Render(text[sp[0]:sp[1]]))
		pos = sp[1]
	}
	b.WriteString(text[pos:])
	return b.String()
}

func (m Model) visibleMessages() []api.Message {
	if m.store == nil {
		return nil
	}
	all := m.store.list()
	if !m.mentionsOnly {
		return all
	}
	out := make([]api.Message, 0, len(all))
	for _, msg := range all {
		if mentionsHandle(msg.Text, m.meHandle) {
			out = append(out, msg)
		}
	}
	return out
}

func (m Model) selectedMessageID() string {
	list := m.visibleMessages()
	if m.selected < 0 || m.selected >= len(list) {
		return ""
	}
	return list[m.selected].ID
}

func (m *Model) restoreSelectedMessageID(keepID string) {
	list := m.visibleMessages()
	if len(list) == 0 {
		m.selected = -1
		return
	}
	if keepID != "" {
		for i, msg := range list {
			if msg.ID == keepID {
				m.selected = i
				return
			}
		}
	}
	if m.selected >= len(list) {
		m.selected = len(list) - 1
	}
}

func (m *Model) toggleMentionsOnly() {
	if m.meHandle == "" {
		m.errMsg = "handle unknown yet"
		return
	}
	m.setMentionsOnly(!m.mentionsOnly)
}

func (m *Model) setMentionsOnly(on bool) {
	if m.mentionsOnly == on {
		return
	}
	keepID := ""
	if list := m.visibleMessages(); m.selected >= 0 && m.selected < len(list) {
		keepID = list[m.selected].ID
	}
	m.mentionsOnly = on
	m.errMsg = ""
	next := m.visibleMessages()
	m.selected = -1
	if len(next) > 0 {
		if keepID != "" {
			for i, msg := range next {
				if msg.ID == keepID {
					m.selected = i
					break
				}
			}
		}
		if m.selected < 0 {
			m.selected = len(next) - 1
		}
	}
	m.redraw()
	m.ensureSelectedVisible()
}
