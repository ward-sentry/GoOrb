package item

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
)

//go:embed base-defaults.tsv
var baseDefaultsTSV string

type baseDefaults struct {
	sockets  int
	implicit []string
}

var equipmentDefaults = func() map[string]baseDefaults {
	out := make(map[string]baseDefaults)
	for line := range strings.SplitSeq(strings.TrimSpace(baseDefaultsTSV), "\n") {
		name, rest, _ := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		count, ids, ok := strings.Cut(rest, "\t")
		n, err := strconv.Atoi(count)
		if !ok || err != nil || n < 0 || name == "" || ids == "" {
			panic("invalid base defaults: " + line)
		}
		entry := baseDefaults{sockets: n}
		if ids != "-" {
			entry.implicit = strings.Split(ids, ",")
		}
		out[name] = entry
	}
	return out
}()

func (it Item) BaseSockets() (int, bool) {
	entry, ok := equipmentDefaults[it.Base]
	return entry.sockets, ok
}

// Unknown bases and ambiguous local/global matches cannot prove an extra implicit.
func (it Item) ExtraImplicit(m Mod) bool {
	if m.Kind != "implicit" || len(m.IDs) == 0 {
		return false
	}
	entry, ok := equipmentDefaults[it.Base]
	if !ok {
		return false
	}
	for _, id := range m.IDs {
		n, valid := strings.CutPrefix(id, "implicit.stat_")
		if !valid || slices.Contains(entry.implicit, n) {
			return false
		}
	}
	return true
}
