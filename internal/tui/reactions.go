package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"remiterm/internal/api"
)

// reactionModal holds state for picking an emoji reaction on a message.
type reactionModal struct {
	open      bool
	messageID string
	selected  int
	sending   bool
}

type reactionMsg struct {
	messageID string
	emoji     string
	isReacted bool
	result    api.ReactionResult
	err       error
}

func reactionKey(messageID, emoji string) string {
	return messageID + "\x00" + emoji
}

func (m Model) isMyReaction(msg api.Message, emoji string) bool {
	if m.myReactions != nil {
		if on, ok := m.myReactions[reactionKey(msg.ID, emoji)]; ok {
			return on
		}
	}
	for _, r := range msg.Reactions {
		if r.Emoji == emoji && r.IsReacted != nil {
			return *r.IsReacted
		}
	}
	return false
}

func (m Model) openReactionPicker(msgID string) (tea.Model, tea.Cmd) {
	if msgID == "" || m.store == nil {
		return m, nil
	}
	if _, ok := m.store.get(msgID); !ok {
		return m, nil
	}
	m.reaction = reactionModal{
		open:      true,
		messageID: msgID,
		selected:  0,
	}
	m.showHelp = false
	return m, nil
}

func (m Model) openSelectedReactionPicker() (tea.Model, tea.Cmd) {
	if m.store == nil || m.store.len() == 0 {
		m.errMsg = "no message selected"
		return m, nil
	}
	idx := m.selected
	if idx < 0 {
		idx = m.store.len() - 1
	}
	id := m.store.idAt(idx)
	if id == "" {
		return m, nil
	}
	return m.openReactionPicker(id)
}

func (m Model) handleReactionKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.reaction.sending {
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	}
	key := msg.String()
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q", "e":
		m.reaction = reactionModal{}
		return m, nil
	case "up", "k", "left", "h":
		if m.reaction.selected > 0 {
			m.reaction.selected--
		}
		return m, nil
	case "down", "j", "right", "l":
		if m.reaction.selected < len(api.ReactionEmojis)-1 {
			m.reaction.selected++
		}
		return m, nil
	case "enter":
		if m.reaction.selected >= 0 && m.reaction.selected < len(api.ReactionEmojis) {
			return m.submitReaction(api.ReactionEmojis[m.reaction.selected])
		}
		return m, nil
	case "1", "2", "3", "4", "5":
		idx, err := strconv.Atoi(key)
		if err == nil && idx >= 1 && idx <= len(api.ReactionEmojis) {
			return m.submitReaction(api.ReactionEmojis[idx-1])
		}
	}
	return m, nil
}

func (m Model) submitReaction(emoji string) (tea.Model, tea.Cmd) {
	msgID := m.reaction.messageID
	msg, ok := m.store.get(msgID)
	if !ok || m.client == nil {
		m.reaction = reactionModal{}
		return m, nil
	}
	next := !m.isMyReaction(msg, emoji)
	m.reaction.sending = true
	m.status = "reacting…"
	return m, m.sendReaction(msgID, emoji, next)
}

func (m Model) sendReaction(msgID, emoji string, isReacted bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := m.client.SetGlobalChatReaction(ctx, msgID, emoji, isReacted)
		return reactionMsg{
			messageID: msgID,
			emoji:     emoji,
			isReacted: isReacted,
			result:    res,
			err:       err,
		}
	}
}

func (m Model) applyReactionMsg(msg reactionMsg) (tea.Model, tea.Cmd) {
	m.reaction = reactionModal{}
	if msg.err != nil {
		m.errMsg = "react: " + msg.err.Error()
		_ = m.setTransientStatus("")
		return m, nil
	}
	m.errMsg = ""
	on := msg.isReacted
	if msg.result.IsReacted != nil {
		on = *msg.result.IsReacted
	}
	if m.myReactions == nil {
		m.myReactions = make(map[string]bool)
	}
	m.myReactions[reactionKey(msg.messageID, msg.emoji)] = on
	if target, ok := m.store.get(msg.messageID); ok {
		target.Reactions = updateReactionSlice(target.Reactions, msg.emoji, on, msg.result.Count)
		m.store.upsert(target)
		m.persistMessages([]api.Message{target})
	}
	label := "reacted " + msg.emoji
	if !on {
		label = "removed " + msg.emoji
	}
	cmd := m.setTransientStatus(label)
	m.redraw()
	return m, cmd
}

func updateReactionSlice(reactions []api.Reaction, emoji string, isReacted bool, serverCount *int) []api.Reaction {
	prevCount := 0
	out := make([]api.Reaction, 0, len(reactions)+1)
	for _, r := range reactions {
		if r.Emoji == emoji {
			prevCount += r.Count
			continue
		}
		out = append(out, r)
	}
	nextCount := prevCount
	if serverCount != nil && *serverCount >= 0 {
		nextCount = *serverCount
	} else if isReacted {
		nextCount = prevCount + 1
	} else if prevCount > 0 {
		nextCount = prevCount - 1
	}
	if nextCount > 0 {
		on := isReacted
		out = append(out, api.Reaction{Emoji: emoji, Count: nextCount, IsReacted: &on})
	}
	return out
}

func (m Model) formatReactions(msg api.Message) string {
	if len(msg.Reactions) == 0 {
		return ""
	}
	parts := make([]string, 0, len(msg.Reactions))
	for _, r := range msg.Reactions {
		chip := fmt.Sprintf("%s%d", r.Emoji, r.Count)
		if m.isMyReaction(msg, r.Emoji) {
			parts = append(parts, styleProfileBadge.Render(chip))
		} else {
			parts = append(parts, styleTime.Render(chip))
		}
	}
	return strings.Join(parts, " ")
}

func (m Model) renderReactionOverlay(base string) string {
	w, h := m.width, m.height
	if w < 20 {
		w = 20
	}
	if h < 8 {
		h = 8
	}
	card := m.renderReactionCard()
	x := max(0, (w-lipgloss.Width(card))/2)
	y := max(0, (h-lipgloss.Height(card))/2)
	c := lipgloss.NewCanvas(w, h)
	c.Compose(lipgloss.NewLayer(base))
	c.Compose(lipgloss.NewLayer(card).X(x).Y(y).Z(1))
	return c.Render()
}

func (m Model) renderReactionCard() string {
	target, hasTarget := m.store.get(m.reaction.messageID)
	var b strings.Builder
	b.WriteString(styleProfileTitle.Render("react"))
	b.WriteString("\n\n")
	for i, emoji := range api.ReactionEmojis {
		active := hasTarget && m.isMyReaction(target, emoji)
		row := fmt.Sprintf("%d  %s", i+1, emoji)
		if active {
			row += " ✓"
		}
		if i == m.reaction.selected {
			b.WriteString(styleSelected.Render(row))
		} else if active {
			b.WriteString(styleProfileBadge.Render(" " + row + " "))
		} else {
			b.WriteString(" " + row + " ")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if m.reaction.sending {
		b.WriteString(styleProfileLabel.Render("sending…"))
	} else {
		b.WriteString(styleProfileLabel.Render("1-5/enter toggle · esc close"))
	}
	return styleProfileCard.Render(b.String())
}
