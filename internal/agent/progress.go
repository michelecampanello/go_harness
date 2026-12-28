package agent

import (
	"encoding/json"
	"slices"

	"localharness/internal/llm"
)

// Compare actions and results, ignoring the fresh IDs assigned by the runner.
type observation struct {
	llm.FunctionCall
	result string
}

type Progress struct {
	recent  [][]observation
	repeats int
}

func (p *Progress) Observe(calls []llm.ToolCall, results []llm.Message) {
	batch := make([]observation, len(calls))
	for i, call := range calls {
		fn := call.Function
		var args map[string]json.RawMessage
		if json.Unmarshal([]byte(fn.Arguments), &args) == nil {
			b, _ := json.Marshal(args)
			fn.Arguments = string(b)
		}
		batch[i] = observation{fn, results[i].Content}
	}
	p.recent = append(p.recent, batch)
	if len(p.recent) > 9 {
		p.recent = p.recent[1:]
	}
	p.repeats = 1
	n := len(p.recent)
	for size := 1; size <= 3 && 2*size <= n; size++ {
		count := 1
		for count < 3 && (count+1)*size <= n {
			end := n - count*size
			if !slices.EqualFunc(p.recent[end-size:end], p.recent[n-size:], slices.Equal[[]observation]) {
				break
			}
			count++
		}
		p.repeats = max(p.repeats, count)
	}
}

func (p Progress) Request(history []llm.Message) []llm.Message {
	if p.repeats < 2 {
		return history
	}
	request := append([]llm.Message(nil), history...)
	request[0].Content += "\nStai ripetendo le stesse operazioni con risultati identici. Usa i risultati disponibili, cambia strategia o concludi spiegando cosa manca."
	return request
}

func (p Progress) Stalled() bool { return p.repeats >= 3 }
