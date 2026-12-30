package trade

import "slices"

func (r Row) CanSwitchSource() bool { return len(r.sources) > 1 }

// The clipboard kind and column preference stay tied to the original item.
func (r Row) FilterSource() string {
	if r.anySource {
		return "any"
	}
	return r.Kind
}

func (r *Row) ToggleSource() {
	if !r.CanSwitchSource() {
		return
	}
	r.anySource = !r.anySource
	r.Enabled = true
}

func (r Row) filterIDs() []string {
	if r.anySource {
		return r.sources
	}
	return r.ids
}

// Trade can reject combinations of Any groups (e.g. 6 speed + 3 skill
// sources). Six is a conservative planning budget, not an API limit.
// Keep at least one group on Trade and move the widest ones to Refine.
func (s Search) localSourceRows() []int {
	if s.Item.Rarity != "Rare" {
		return nil
	}
	const budget = 6
	var rows []int
	total := 0
	for i, r := range s.Rows {
		if r.Enabled && r.anySource && r.Available() && r.Numeric() && !r.Local() && r.key == "" {
			rows = append(rows, i)
			total += len(r.sources)
		}
	}
	if total <= budget || len(rows) < 2 {
		return nil
	}
	slices.SortStableFunc(rows, func(i, j int) int {
		return len(s.Rows[i].sources) - len(s.Rows[j].sources)
	})
	keep := len(rows)
	for keep > 1 && total > budget {
		keep--
		total -= len(s.Rows[rows[keep]].sources)
	}
	return rows[keep:]
}
