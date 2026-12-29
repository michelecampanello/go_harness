package session

import (
	"strings"

	"localharness/internal/config"
	"localharness/internal/llm"
)

type Session struct {
	Summary      string `json:",omitempty"`
	Summarized   int    `json:",omitempty"`
	ID, Revision int64  `json:"-"`
	Title        string `json:"-"`
	History      []llm.Message
	Thinking     bool
	Stats        llm.Stats
}

func (s *Session) FinishTurn(p string, history []llm.Message, m llm.Stats) {
	s.History = history
	for i := range s.History {
		s.History[i].Reasoning = ""
	}
	if s.Title == "" {
		s.Title = TitleFor(p)
	}
	s.AddStats(m)
}

func (s *Session) AddStats(m llm.Stats) {
	s.Stats.Requests += m.Requests
	s.Stats.Seconds += m.Seconds
	s.Stats.Input += m.Input
	s.Stats.Output += m.Output
}

func TitleFor(p string) string {
	r := []rune(strings.Join(strings.Fields(p), " "))
	if limit := config.UISettings().TitleChars; len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return string(r)
}
