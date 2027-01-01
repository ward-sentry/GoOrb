package trade

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func clipboardSample(t *testing.T, name string) Search {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	it, err := item.Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	before, err := s.Payload()
	if err != nil {
		t.Fatal(err)
	}
	copySearch := s
	copySearch.Rows = append([]Row(nil), s.Rows...)
	for i := range copySearch.Rows {
		copySearch.Rows[i].HiddenBy = FixedUnique
	}
	if after, err := copySearch.Payload(); err != nil || string(after) != string(before) {
		t.Fatal("visibility changed payload", err)
	}
	return s
}

func TestRareWeaponAnySources(t *testing.T) {
	s := clipboardSample(t, "wrath-grasp")
	const speed = "desecrated.stat_210067635"
	const skills = "crafted.stat_3035140377"
	var attack, level *Row
	for i := range s.Rows {
		r := &s.Rows[i]
		r.Enabled = true
		switch r.ColumnKey() {
		case "pdps":
		case speed:
			attack = r
		case skills:
			level = r
		default:
			r.Enabled = false
		}
	}
	if attack == nil || level == nil {
		t.Fatal("missing weapon filters")
	}
	full, err := s.Payload()
	if err != nil || !strings.Contains(string(full), speed) {
		t.Fatal("browser lost attack speed", string(full), err)
	}
	body, err := s.ListingPayload()
	if err != nil || strings.Contains(string(body), "210067635") ||
		!strings.Contains(string(body), `"pdps":{"min":816.75}`) || !strings.Contains(string(body), skills) {
		t.Fatal("unexpected listing filters", string(body), err)
	}
	const other = "explicit.stat_210067635"
	lots := []Listing{
		{},
		{values: map[string]*float64{speed: new(14.0), other: new(10.0)}},
		{values: map[string]*float64{speed: new(12.0), other: new(15.0)}},
		{values: map[string]*float64{speed: new(16.0)}},
	}
	if got := s.Refine(lots); len(got) != 2 {
		t.Fatalf("matched %d lots, want 2", len(got))
	}
	attack.Max = "15"
	if got := s.Refine(lots); len(got) != 1 || got[0].values[other] == nil {
		t.Fatal("expected only the explicit 15% roll")
	}
	attack.Max = "14"
	if _, err := s.ListingPayload(); err == nil {
		t.Fatal("accepted inverted local range")
	}
	attack.Max = ""
	level.Enabled = false
	if b, err := s.ListingPayload(); err != nil || !strings.Contains(string(b), other) || len(s.Refine(lots)) != len(lots) {
		t.Fatal("single Any group should stay on Trade", string(b), err)
	}
	level.Enabled = true
	attack.ToggleSource()
	if b, err := s.ListingPayload(); err != nil || !strings.Contains(string(b), speed) || strings.Contains(string(b), other) {
		t.Fatal("expected only selected speed source", string(b), err)
	}
}

func sampleRoll(t *testing.T, s Search, key string, want float64) Row {
	t.Helper()
	for _, r := range s.Rows {
		if r.ColumnKey() == key {
			if r.Original() != want {
				t.Errorf("%s = %v, want %v", key, r.Original(), want)
			}
			return r
		}
	}
	t.Fatalf("missing %s on %s", key, s.Item.Base)
	return Row{}
}

func TestRareMixedAffixOrder(t *testing.T) {
	it := item.Item{Rarity: "Rare", Class: "Rings", Base: "Gold Ring"}
	a := it.ParseMod("34(29-34)% increased Lightning Damage", item.Mod{Kind: "fractured"})
	b := it.ParseMod("11(10-12)% increased Lightning Damage", item.Mod{Kind: "explicit"})
	for _, mods := range [][]item.Mod{{a, b}, {b, a}} {
		it.Mods = mods
		s := New(it)
		combined := sampleRoll(t, s, "explicit.stat_2231156303", 45)
		part := sampleRoll(t, s, "fractured.stat_2231156303", 34)
		if combined.Secondary() || !part.Secondary() || part.FilterSource() != "fractured" ||
			combined.Range == nil || *combined.Range != [2]float64{39, 46} {
			t.Fatal(combined, part)
		}
		if *a.Value != 34 || *b.Value != 11 || a.Rolls[0].Value != 34 || b.Rolls[0].Value != 11 {
			t.Fatal("original rolls changed")
		}
	}
}

func TestRareRingAffixes(t *testing.T) {
	for _, tc := range []struct {
		name                                       string
		implicit, explicit, elemental, cold, chaos float64
	}{
		{"agony-finger", 14, 35, 77, 39, 20},
		{"behemoth-loop", 12, 33, 76, 38, 19},
	} {
		s := clipboardSample(t, tc.name)
		implicit := sampleRoll(t, s, "implicit"+rarityStat, tc.implicit)
		explicit := sampleRoll(t, s, "explicit"+rarityStat, tc.explicit)
		if implicit.Secondary() || implicit.FilterSource() != "implicit" || explicit.Secondary() || explicit.Min != format(tc.explicit) ||
			explicit.Range == nil || *explicit.Range != [2]float64{31, 37} {
			t.Fatal(tc.name, implicit, explicit)
		}
		sampleRoll(t, s, totalRarity, tc.implicit+tc.explicit)
		sampleRoll(t, s, totalCold, tc.cold)
		if !sampleRoll(t, s, totalElemental, tc.elemental).Enabled || !sampleRoll(t, s, totalChaos, tc.chaos).Enabled {
			t.Fatal("missing automatic resistances", tc.name)
		}
		for i := range s.Rows {
			s.Rows[i].Enabled = s.Rows[i].ColumnKey() == "explicit"+rarityStat
		}
		body, err := s.ListingPayload()
		if err != nil || strings.Count(string(body), rarityStat) != 1 || strings.Contains(string(body), "2306002879") ||
			!strings.Contains(string(body), `"explicit.stat_3917489142","value":{"min":`+format(tc.explicit)+`}`) {
			t.Fatal(tc.name, string(body), err)
		}
	}
}

func TestBehemothLoopRarity(t *testing.T) {
	s := clipboardSample(t, "behemoth-loop")
	total := sampleRoll(t, s, totalRarity, 45)
	if !total.Secondary() || total.Enabled || total.Min != "45" || total.RollText(45) != "45%" ||
		total.Range == nil || *total.Range != [2]float64{37, 52} {
		t.Fatal(total)
	}
	sources := 0
	for i := range s.Rows {
		r := &s.Rows[i]
		if strings.Contains(r.ColumnKey(), rarityStat) {
			sources++
			if r.Enabled || r.Kind == "crafted" && (r.HiddenBy != IncludedInTotal || !r.CanSwitchSource()) {
				t.Fatal("lost individual rarity filter", r)
			}
		}
		if r.ColumnKey() == totalRarity {
			r.Enabled = true
		}
	}
	if sources != 3 {
		t.Fatal(sources)
	}
	for _, build := range []func() ([]byte, error){s.Payload, s.ListingPayload} {
		b, err := build()
		body := string(b)
		if err != nil || !strings.Contains(body, `"type":"weight","value":{"min":45}`) ||
			strings.Count(body, rarityStat) != 2 || !strings.Contains(body, "implicit"+rarityStat) ||
			!strings.Contains(body, "explicit"+rarityStat) || strings.Contains(body, totalRarity) ||
			!strings.Contains(body, totalElemental) || !strings.Contains(body, totalChaos) {
			t.Fatal(body, err)
		}
	}
	for i := range s.Rows {
		s.Rows[i].Enabled = s.Rows[i].ColumnKey() == totalRarity
	}
	lot := func(crafted string) Listing {
		x := Listing{Online: true, Instant: true}
		x.setItem(offerItem{BaseType: "Gold Ring", Rarity: "Rare",
			ImplicitMods: []modLine{{Description: "12% increased Rarity of Items found"}},
			ExplicitMods: []modLine{{Description: "16% increased Rarity of Items found"}},
			CraftedMods:  []modLine{{Description: crafted + "% increased Rarity of Items found"}},
		})
		return x
	}
	lots := []Listing{lot("16"), lot("17"), lot("18")}
	for key, want := range map[string]float64{"explicit": 33, "crafted": 17, "implicit": 12} {
		if v, ok := lots[1].Roll(sampleRoll(t, s, key+rarityStat, want)); !ok || v != want {
			t.Fatal(key, v, ok)
		}
	}
	if len(s.Match(lots)) != 2 {
		t.Fatal("expected 45% and 46%")
	}
	s.SetBounds(BoundExact)
	if hits := s.Match(lots); len(hits) != 1 || *hits[0].values[totalRarity] != 45 {
		t.Fatal("exact rarity must match only 45%")
	}
}

func TestCombinedExplicitRarity(t *testing.T) {
	s := clipboardSample(t, "agony-circle")
	sampleRoll(t, s, "implicit.stat_3917489142", 11)
	sampleRoll(t, s, totalElemental, 80)
	sampleRoll(t, s, totalMana, 155)
	var combined *Row
	for i := range s.Rows {
		r := &s.Rows[i]
		r.Enabled = false
		if r.Kind == "explicit" && strings.Contains(r.ColumnKey(), "3917489142") {
			if combined != nil {
				t.Fatal("duplicate rarity filter")
			}
			combined = r
		}
	}
	sampleRoll(t, s, totalRarity, 45)
	if combined == nil || combined.Secondary() || combined.Label != "34% increased Rarity of Items found" ||
		combined.Min != "34" || combined.Range == nil || *combined.Range != [2]float64{31, 37} ||
		!strings.Contains(combined.SourceText, "17(16-19)") || !strings.Contains(combined.SourceText, "17(15-18)") {
		t.Fatal(combined)
	}
	if len(s.Item.Mods) != 6 || s.Item.Mods[2].Rolls[0].Value != 17 || s.Item.Prefixes != 2 || s.Item.Suffixes != 3 {
		t.Fatal("original affixes changed")
	}
	combined.Enabled = true
	body, err := s.Payload()
	if err != nil || strings.Count(string(body), "explicit.stat_3917489142") != 1 ||
		!strings.Contains(string(body), `"explicit.stat_3917489142","value":{"min":34}`) {
		t.Fatal(string(body), err)
	}
	var lot Listing
	lot.setItem(offerItem{ExplicitMods: []modLine{{Description: "17% increased Rarity of Items found"}, {Description: "17% increased Rarity of Items found"}}})
	if v, ok := lot.Roll(*combined); !ok || v != 34 {
		t.Fatal(v, ok)
	}
}

func TestNormalClipboardBases(t *testing.T) {
	for _, tc := range []struct {
		name           string
		level, sockets float64
		min, exact     string
	}{
		{"voltaic-staff", 86, 3, "81", "86"}, {"flanged-mace", 83, 2, "82", "83"}, {"runeforged-plate", 83, 4, "82", "83"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := clipboardSample(t, tc.name)
			level := sampleRoll(t, s, "ilvl", tc.level)
			if !level.Enabled || level.Min != tc.min || !sampleRoll(t, s, "rune_sockets", tc.sockets).Enabled {
				t.Error(level)
			}
			s.SetBounds(BoundExact)
			if r := s.LevelRow(); r.Min != tc.exact || r.Max != tc.exact {
				t.Error(r)
			}
			switch tc.name {
			case "runeforged-plate":
				if !s.Item.TwiceCorrupted || s.Item.Ward != 283 || s.Item.Armour != 392 {
					t.Error(s.Item)
				}
				if r := sampleRoll(t, s, "enchant.stat_3299347043", 35); r.Enabled {
					t.Error(r)
				}
			case "voltaic-staff":
				for _, r := range s.Rows {
					if r.Kind == "skill" && r.Original() == 20 && r.Enabled {
						return
					}
				}
				t.Error("missing Lightning Bolt")
			}
		})
	}
}

func TestSanctifiedSpellRoll(t *testing.T) {
	s := clipboardSample(t, "torment-call")
	if r := sampleRoll(t, s, "skill.consecrate", 13); r.HiddenBy != LowSkillLevel || r.Enabled {
		t.Fatal(r)
	}
	const id = "explicit.stat_2254480358"
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.SourceText != "+4(5) to Level of all Cold Spell Skills" {
			continue
		}
		if !s.Item.Sanctified || r.ColumnKey() != id || r.Secondary() || r.Tier != 1 ||
			r.Original() != 4 || r.Range == nil || *r.Range != [2]float64{4, 5} {
			t.Fatalf("incorrect sanctified roll: %+v", r)
		}
		r.Enabled = true
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), id+`","value":{"min":4}`) {
			t.Fatal(string(body), err)
		}
		return
	}
	t.Fatal("missing cold spell prefix")
}

func TestUnlevelledShieldAction(t *testing.T) {
	it, err := item.Parse("Item Class: Targes\nRarity: Normal\nPolished Targe\n--------\nGrants Skill: Raise Shield")
	if err != nil {
		t.Fatal(err)
	}
	s := New(it)
	for _, r := range s.Rows {
		if r.Label == "Grants Skill: Raise Shield" && !r.InitiallyVisible(s.HasSecondaryRows()) && !r.Available() {
			return
		}
	}
	t.Fatal(s.Rows)
}

func TestEnchanterSpellSuffix(t *testing.T) {
	s := clipboardSample(t, "oblivion-rosary")
	const id = "explicit.stat_124131830"
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.Label != "+2 to Level of all Spell Skills" {
			continue
		}
		if r.Kind != "explicit" || r.Tier != 2 || r.Secondary() || !r.Available() || r.ColumnKey() != id {
			t.Fatalf("unselectable spell suffix: %+v", r)
		}
		r.Enabled = true
		body, err := s.Payload()
		if err != nil || !strings.Contains(string(body), id+`","value":{"min":2}`) {
			t.Fatal(string(body), err)
		}
		return
	}
	t.Fatal("missing spell suffix")
}

func TestRareClipboardAffixes(t *testing.T) {
	s := clipboardSample(t, "vengeance-nail")
	if s.Item.Prefixes != 3 || s.Item.Suffixes != 2 || !s.Item.Fractured || s.CraftBase {
		t.Fatal(s.Item)
	}
	sampleRoll(t, s, totalElemental, 70)
	sampleRoll(t, s, totalCold, 38)
	sampleRoll(t, s, totalAllRes, 16)
	if !sampleRoll(t, newSearch(s.Item, true), emptySuffix, 1).Enabled {
		t.Error("empty suffix not selected")
	}
	s = clipboardSample(t, "chimeric-core")
	if s.Item.Prefixes != 3 || s.Item.Suffixes != 3 || !s.Item.Fractured {
		t.Fatal(s.Item)
	}
	sampleRoll(t, s, "dps", 606.83)
	sampleRoll(t, s, "edps", 506.05)
	if sampleRoll(t, s, "pdps", 100.78).HiddenBy != MinorContribution {
		t.Error("physical contribution")
	}
	kinds := map[string]bool{}
	fire := 0
	for _, r := range s.Rows {
		if r.Kind == "affix" {
			t.Error("unexpected empty slot")
		}
		if strings.HasPrefix(r.Label, "Adds ") && r.HiddenBy == IncludedInDPS {
			fire++
			if r.Label != "Adds 280 to 418 Fire Damage" || r.Original() != 349 ||
				r.Range == nil || *r.Range != [2]float64{310, 359} {
				t.Fatal(r)
			}
		}
		if r.FilterSource() == "any" {
			kinds[r.Kind] = true
		}
	}
	if fire != 1 || !kinds["desecrated"] || !kinds["fractured"] || !kinds["crafted"] {
		t.Error(fire, kinds)
	}
}

func TestTrade2AffixGroups(t *testing.T) {
	var it offerItem
	err := json.Unmarshal([]byte(`{"explicitMods":[
 {"hash":"explicit.stat_1","mods":[{"name":"of Kindling","tier":"S2"}]},
 {"hash":"explicit.stat_2","mods":[{"name":"of Kindling","tier":"S2"}]},
 {"hash":"explicit.stat_3","mods":[{"name":"Carbonising","tier":"P1"},{"name":"Carbonising","tier":"P1"}]}
 ]}`), &it)
	if err != nil {
		t.Fatal(err)
	}
	it.BaseType, it.Rarity = "Ruby Ring", "Rare"
	var x Listing
	x.setItem(it)
	if len(listingAffixes(&it, nil)) != 3 || x.values[emptySuffix] == nil || *x.values[emptySuffix] != 2 || x.values[emptyPrefix] == nil || *x.values[emptyPrefix] != 1 {
		t.Error(x.values)
	}
	it.ExplicitMods = append(it.ExplicitMods, modLine{Description: "unknown"})
	if listingAffixes(&it, nil) != nil {
		t.Error("incomplete data should not yield slot counts")
	}
}

func TestMatchPriceCurrency(t *testing.T) {
	s := New(item.Item{Class: "Rings", Base: "Gold Ring", Rarity: "Rare"})
	s.PriceCurrency = "divine"
	x := componentLot()
	x.Currency = "divine"
	y := x
	y.Currency = "exalted"
	if got := s.Match([]Listing{y, x}); len(got) != 1 || got[0].Currency != "divine" {
		t.Error(got)
	}
}
