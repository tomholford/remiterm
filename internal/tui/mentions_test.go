package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"remiterm/internal/api"
)

func TestMentionsHandleBoundaries(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text   string
		handle string
		want   bool
	}{
		{"gm ~alice", "alice", true},
		{"gm @ALICE!", "alice", true},
		{"(@alice) check this", "alice", true},
		{"~alice.", "alice", false},
		{"~alice2", "alice", false},
		{"foo~alice", "alice", false},
		{"email user@alice.net", "alice", false},
		{"no mention here", "alice", false},
		{"gm @alice", "", false},
	}
	for _, tc := range cases {
		if got := mentionsHandle(tc.text, tc.handle); got != tc.want {
			t.Errorf("mentionsHandle(%q, %q) = %v, want %v", tc.text, tc.handle, got, tc.want)
		}
	}
}

func TestHighlightMentionsPreservesText(t *testing.T) {
	t.Parallel()
	in := "hi ~Alice and @alice, not ~alice2"
	got := highlightMentions(in, "alice", styleMention)
	if stripANSI(got) != in {
		t.Fatalf("plain text changed: got %q want %q", stripANSI(got), in)
	}
	spans := findMentionSpans(in, "alice")
	if len(spans) != 2 {
		t.Fatalf("expected 2 spans, got %v", spans)
	}
}

func TestMentionsOnlyFilterToggleAndEmptyState(t *testing.T) {
	t.Parallel()
	m := New(nil, 5*time.Second)
	m.width = 80
	m.height = 24
	m.ready = true
	m.focus = focusMessages
	m.meHandle = "alice"
	m.store.upsert(api.Message{ID: "1", Author: api.Author{Handle: "bob"}, Text: "general chatter", CreatedAt: 100})
	m.store.upsert(api.Message{ID: "2", Author: api.Author{Handle: "carol"}, Text: "hey ~Alice!", CreatedAt: 200})
	m.selected = 1
	m.redraw()

	// Toggle on with '@'.
	next, _ := m.handleKey(tea.KeyPressMsg{Code: '@', Text: "@"})
	m = next.(Model)
	if !m.mentionsOnly {
		t.Fatal("expected mentionsOnly=true")
	}
	if got := stripANSI(m.renderHeader()); !strings.Contains(got, "@mentions") {
		t.Fatalf("header missing @mentions badge: %q", got)
	}
	vis := m.visibleMessages()
	if len(vis) != 1 || vis[0].ID != "2" {
		t.Fatalf("unexpected visible messages: %+v", vis)
	}
	if !strings.Contains(stripANSI(m.content), "hey ~Alice!") || strings.Contains(stripANSI(m.content), "general chatter") {
		t.Fatalf("unexpected filtered content: %q", stripANSI(m.content))
	}

	// Clearing via Esc preserves selected message ID in the full list.
	next, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = next.(Model)
	if m.mentionsOnly {
		t.Fatal("expected Esc to clear mentionsOnly")
	}
	if m.focus != focusMessages {
		t.Fatal("expected Esc clearing mentionsOnly to keep messages focus")
	}
	if m.selected != 1 {
		t.Fatalf("expected selected=1, got %d", m.selected)
	}

	// Empty state when no message mentions the user.
	m.meHandle = "nobody"
	m.setMentionsOnly(true)
	if !strings.Contains(stripANSI(m.content), "no mentions yet") {
		t.Fatalf("expected empty state message, got %q", stripANSI(m.content))
	}
}
