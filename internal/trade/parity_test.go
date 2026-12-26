package trade

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

type referenceRow struct {
	Label, Hidden, Raw string
	IDs                []string
	Value              *float64
	Enabled            bool
	Option             any
}

type referencePreset struct {
	ID   string
	Rows []referenceRow
}

type referenceCase struct {
	Name, Raw, Active, Error string
	Presets                  []referencePreset
}

// Only the Properties block is compared. Scope, item level, quality and
// sockets are separate controls in the reference implementation.
var propertyKeys = map[string]string{
	"item.armour": "ar", "item.evasion_rating": "ev", "item.energy_shield": "es",
	"item.runic_ward": "ward", "item.physical_dps": "pdps", "item.elemental_dps": "edps",
	"item.total_dps": "dps", "item.block": "block", "item.crit": "crit", "item.aps": "aps",
	"item.spirit": "spirit", "item.reload_time": "reload_time", "item.duplicates": duplicatesKey,
	"item.map_pack_size": "map_packsize", "item.map_item_rarity": "map_iir",
	"item.map_drop_chance": "map_bonus", "item.map_rare_monsters": "map_rare_monsters",
	"item.map_magic_monsters": "map_magic_monsters",
}

func (r referenceRow) keys() []string {
	var keys []string
	for _, id := range r.IDs {
		if k := propertyKeys[id]; k != "" {
			id = k
		}
		if id == "item.has_empty_modifier" {
			id = map[string]string{"0": emptyAffix, "1": emptyPrefix, "2": emptySuffix}[fmt.Sprint(r.Option)]
		} else if r.Option != nil && strings.Contains(id, ".stat_") && !strings.Contains(id, "|") {
			id += "|" + fmt.Sprint(r.Option)
		}
		if id != "" {
			keys = append(keys, id)
		}
	}
	return keys
}

func initialProperties(s Search) []referenceRow {
	var rows []referenceRow
	extra := s.HasSecondaryRows()
	for _, r := range s.Rows {
		switch r.key {
		case "ilvl", "quality", "rune_sockets", "gem_sockets", "gem_level", "map_tier":
			continue
		}
		v := referenceRow{Label: r.Label, Raw: r.SourceText, Enabled: r.Enabled, IDs: r.ids}
		if r.key != "" {
			v.IDs = []string{r.key}
		}
		if !r.InitiallyVisible(extra) {
			v.Hidden = string(r.HiddenBy)
		}
		if r.Numeric() {
			x := r.Original()
			v.Value = &x
		}
		rows = append(rows, v)
	}
	return rows
}

type propertyDiff struct {
	visibility, selection, values, identities []string
}

// Match one row at a time, including duplicates. Prefer an identical source
// before accepting another source of the same stat. Keep that difference.
func matchScore(want, got referenceRow) int {
	score := 0
	for _, a := range want.keys() {
		for _, b := range got.IDs {
			if a == b {
				score = 8
			} else if _, x, ok := strings.Cut(a, ".stat_"); ok && strings.HasSuffix(b, ".stat_"+x) {
				score = max(score, 4)
			}
		}
	}
	if score == 0 && (len(want.IDs) == 0 || len(got.IDs) == 0) && want.Label != "" {
		label := want.Label
		if want.Value != nil && strings.Count(label, "#") == 1 {
			label = strings.Replace(label, "#", format(*want.Value), 1)
		}
		if label == got.Label || label == got.Raw || want.Label == got.Label || want.Label == got.Raw {
			score = 1
		}
	}
	if score > 0 && want.Value != nil && got.Value != nil && *want.Value == *got.Value {
		score++
	}
	return score
}

func compareProperties(want, got []referenceRow) propertyDiff {
	var d propertyDiff
	used := make([]bool, len(got))
	matches := make([]int, len(want))
	// Reserve exact sources and rolls before falling back to weaker matches.
	for _, threshold := range []int{9, 8, 5, 4, 2, 1} {
		for i, a := range want {
			if matches[i] != 0 || a.Hidden != "" {
				continue
			}
			for j, b := range got {
				if !used[j] && b.Hidden == "" && matchScore(a, b) >= threshold {
					matches[i] = j + 1
					used[j] = true
					break
				}
			}
		}
	}
	for i, a := range want {
		if a.Hidden != "" {
			continue
		}
		idx := matches[i] - 1
		if idx < 0 {
			reason := "absent"
			for _, b := range got {
				if b.Hidden != "" && matchScore(a, b) > 0 {
					reason = "hidden: " + b.Hidden
					break
				}
			}
			d.visibility = append(d.visibility, fmt.Sprintf("- %s %v (%s)", a.Label, a.keys(), reason))
			continue
		}
		b := got[idx]
		if a.Enabled != b.Enabled {
			d.selection = append(d.selection, fmt.Sprintf("%s: %t -> %t", b.Label, a.Enabled, b.Enabled))
		}
		if (a.Value == nil) != (b.Value == nil) {
			d.values = append(d.values, fmt.Sprintf("%s: numeric %t -> %t", b.Label, a.Value != nil, b.Value != nil))
		} else if a.Value != nil && math.Abs(*a.Value-*b.Value) > 0.005 {
			d.values = append(d.values, fmt.Sprintf("%s: %g -> %g", b.Label, *a.Value, *b.Value))
		}
		if !slices.Equal(a.keys(), b.IDs) {
			d.identities = append(d.identities, fmt.Sprintf("%s: %v -> %v", b.Label, a.keys(), b.IDs))
		}
	}
	for j, b := range got {
		if !used[j] && b.Hidden == "" {
			reason := "absent"
			for _, a := range want {
				if a.Hidden != "" && matchScore(a, b) > 0 {
					reason = "hidden: " + a.Hidden
					break
				}
			}
			d.visibility = append(d.visibility, fmt.Sprintf("+ %s %v (%s)", b.Label, b.IDs, reason))
		}
	}
	return d
}

func TestCompareProperties(t *testing.T) {
	a := referenceRow{IDs: []string{"explicit.stat_1"}, Label: "A"}
	b := referenceRow{IDs: []string{"crafted.stat_1"}, Label: "B", Enabled: true}
	hidden := referenceRow{IDs: []string{"ar"}, Hidden: "included"}
	d := compareProperties([]referenceRow{a, a, {IDs: []string{"item.armour"}}}, []referenceRow{b, a, hidden})
	if len(d.visibility) != 1 || !strings.Contains(d.visibility[0], "hidden: included") || len(d.selection) != 1 || len(d.identities) != 1 {
		t.Fatal(d)
	}
	d = compareProperties([]referenceRow{a}, []referenceRow{a, a})
	if len(d.visibility) != 1 || !strings.HasPrefix(d.visibility[0], "+") {
		t.Fatal("duplicate lost", d)
	}
	d = compareProperties([]referenceRow{a, b}, []referenceRow{b})
	if len(d.visibility) != 1 || !strings.HasPrefix(d.visibility[0], "- A") || len(d.identities) != 0 {
		t.Fatal("fallback consumed exact match", d)
	}
	value := 51.0
	a.Label, a.Value = "#% increased Charges", &value
	d = compareProperties([]referenceRow{a}, []referenceRow{{Label: "51% increased Charges"}})
	if len(d.visibility) != 0 || len(d.identities) != 1 {
		t.Fatal("visible but unmapped", d)
	}
}

func TestPropertyParity(t *testing.T) {
	dir := os.Getenv("GOORB_PARITY")
	if dir == "" {
		t.Skip("run tools/parity/run.ps1")
	}
	data, err := os.ReadFile(filepath.Join(dir, "reference.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []referenceCase
	if err = json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatal("invalid reference", err)
	}
	var diff, info, unmapped strings.Builder
	var same, empty, failed, missing, extra, selection, values, identities int
	for _, c := range cases {
		it, err := item.Parse(c.Raw)
		pos := slices.IndexFunc(c.Presets, func(p referencePreset) bool { return p.ID == c.Active })
		if err != nil || c.Error != "" || pos < 0 {
			fmt.Fprintf(&diff, "%s: EE2 %s / GoOrb %v\n", c.Name, c.Error, err)
			failed++
			continue
		}
		s := New(it)
		rows := initialProperties(s)
		d := compareProperties(c.Presets[pos].Rows, rows)
		name := fmt.Sprintf("%s | %s | EE2 %s | GoOrb exact=%t", c.Name, it.Base, c.Active, s.exactSearch())
		for _, row := range rows {
			if row.Hidden == "" && len(row.IDs) == 0 {
				fmt.Fprintf(&unmapped, "%s | %s\n", name, row.Label)
			}
		}
		if len(d.visibility) == 0 {
			same++
			if !slices.ContainsFunc(rows, func(r referenceRow) bool { return r.Hidden == "" }) {
				empty++
			}
		} else {
			fmt.Fprintln(&diff, name)
			for _, line := range d.visibility {
				fmt.Fprintln(&diff, " ", line)
				if line[0] == '-' {
					missing++
				} else {
					extra++
				}
			}
			for j, p := range c.Presets {
				if j == pos {
					continue
				}
				n := len(compareProperties(p.Rows, rows).visibility)
				if n < len(d.visibility) {
					fmt.Fprintf(&diff, "  alternate %s: %d differences\n", p.ID, n)
				}
			}
			fmt.Fprintln(&diff)
		}
		for _, group := range []struct {
			kind  string
			lines []string
		}{{"checkbox", d.selection}, {"roll", d.values}, {"ids", d.identities}} {
			for _, line := range group.lines {
				fmt.Fprintf(&info, "%s | %s | %s\n", name, group.kind, line)
			}
		}
		selection += len(d.selection)
		values += len(d.values)
		identities += len(d.identities)
	}
	for file, content := range map[string]string{"differences.txt": diff.String(), "details.txt": info.String(), "unmapped.txt": unmapped.String()} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("visible properties: %d/%d identical (%d both empty), %d parse errors, %d missing, %d extra; checkbox: %d, roll: %d, IDs: %d", same, len(cases), empty, failed, missing, extra, selection, values, identities)
	if failed > 0 || (os.Getenv("GOORB_PARITY_STRICT") == "1" && same != len(cases)) {
		t.Fatal("see differences.txt in", dir)
	}
}
