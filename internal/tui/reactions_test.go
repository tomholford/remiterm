package tui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"remiterm/internal/api"
)

func TestReactionPickerToggleAndPrecedence(t *testing.T) {
	t.Parallel()
	yes := true
	no := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/global-chat/messages/42/reactions" {
			t.Fatalf("path %s", r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		on, _ := body["is_reacted"].(bool)
		count := 2
		if on {
			count = 3
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"message_id": "42", "emoji": body["emoji"], "is_reacted": on, "count": count},
		})
	}))
	t.Cleanup(srv.Close)

	m := New(api.New(srv.URL, "tok"), 5*time.Second)
	m.width = 80
	m.height = 24
	m.ready = true
	m.focus = focusMessages
	m.selected = 0
	m.store.upsert(api.Message{
		ID:        "42",
		Author:    api.Author{Handle: "alice"},
		Text:      "hi",
		CreatedAt: time.Now().UnixMilli(),
		Reactions: []api.Reaction{{Emoji: "🔥", Count: 2, IsReacted: &no}},
	})

	// Open picker with 'e'.
	next, _ := m.handleKey(tea.KeyPressMsg{Code: 'e', Text: "e"})
	m = next.(Model)
	if !m.reaction.open || m.reaction.messageID != "42" {
		t.Fatalf("picker did not open: %+v", m.reaction)
	}
	if !strings.Contains(m.View().Content, "react") {
		t.Fatal("expected reaction overlay in view")
	}

	// Quick-select 5 (🔥) to add reaction.
	next, cmd := m.handleKey(tea.KeyPressMsg{Code: '5', Text: "5"})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected reaction command")
	}
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(Model)
	if m.reaction.open {
		t.Fatal("expected picker closed after success")
	}
	got, _ := m.store.get("42")
	if !m.isMyReaction(got, "🔥") {
		t.Fatal("expected 🔥 to be active")
	}
	if len(got.Reactions) != 1 || got.Reactions[0].Count != 3 {
		t.Fatalf("unexpected reactions: %+v", got.Reactions)
	}

	// Server is_reacted precedence when no local override exists.
	msg2 := api.Message{
		ID:        "99",
		Reactions: []api.Reaction{{Emoji: "👍", Count: 1, IsReacted: &yes}},
	}
	if !m.isMyReaction(msg2, "👍") {
		t.Fatal("expected server is_reacted=true to be honored")
	}

	// Error clears sending state and records errMsg.
	m.reaction = reactionModal{open: true, messageID: "42", sending: true}
	next, _ = m.applyReactionMsg(reactionMsg{messageID: "42", emoji: "🔥", isReacted: false, err: context.DeadlineExceeded})
	m = next.(Model)
	if m.reaction.open || m.errMsg == "" {
		t.Fatalf("expected closed picker and errMsg, got %+v err=%q", m.reaction, m.errMsg)
	}
}

func TestUpdateReactionSlice(t *testing.T) {
	t.Parallel()
	countZero := 0
	in := []api.Reaction{{Emoji: "🔥", Count: 1}, {Emoji: "👍", Count: 2}}
	added := updateReactionSlice(in, "🔥", true, nil)
	if len(added) != 2 || added[1].Emoji != "🔥" || added[1].Count != 2 {
		t.Fatalf("added=%+v", added)
	}
	removed := updateReactionSlice(added, "🔥", false, &countZero)
	if len(removed) != 1 || removed[0].Emoji != "👍" {
		t.Fatalf("removed=%+v", removed)
	}
}
