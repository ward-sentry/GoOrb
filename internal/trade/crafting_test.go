package trade

import (
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestMagicCraftBaseDefault(t *testing.T) {
	s := clipboardSample(t, "impervious-cuirass")
	it := s.Item
	if !s.CraftBase || !s.SameBase || s.Rarity != Magic || it.Base != "Abyssal Cuirass" || !s.LevelRow().Enabled || s.LevelRow().Min != "79" {
		t.Fatalf("unexpected scope: %+v", s)
	}
	key := strings.Join(it.Mods[0].IDs, ",")
	mod := sampleRoll(t, s, key, 300)
	slot := sampleRoll(t, s, emptySuffix, 1)
	if mod.Secondary() || !mod.Enabled || mod.Tier != 1 || slot.Secondary() || !slot.Enabled || sampleRoll(t, s, "rune_sockets", 1).Enabled {
		t.Fatal(s.Rows)
	}
	body, err := s.Payload()
	if err != nil || !strings.Contains(string(body), emptySuffix) || !strings.Contains(string(body), "stat_3484657501") || strings.Contains(string(body), `"ar":`) {
		t.Fatal(string(body), err)
	}
	it.Prefixes = 0
	it.Quality = 20
	it.Level = 12
	plain := New(it)
	if !plain.CraftBase || !sampleRoll(t, plain, key, 300).Enabled {
		t.Fatal(plain.Rows)
	}
	for _, row := range plain.Rows {
		if row.Kind == "affix" {
			t.Fatal("cannot infer an empty suffix without affix metadata")
		}
	}
	it.Prefixes, it.Suffixes = 1, 1
	it.Mods = append(it.Mods, it.ParseMod("+25% to Fire Resistance", item.Mod{Kind: "explicit", Tier: 2}))
	full := New(it)
	if !full.CraftBase || !sampleRoll(t, full, key, 300).Enabled || !sampleRoll(t, full, strings.Join(it.Mods[1].IDs, ","), 25).Enabled {
		t.Fatal(full.Rows)
	}
}

func TestCraftBaseAffixes(t *testing.T) {
	it, err := item.Parse(`Item Class: Rings
Rarity: Rare
Ember Loop
Ruby Ring
--------
Item Level: 85
--------
{ Prefix Modifier "Hybrid" (Tier: 4) }
+30 to maximum Life
+14 to maximum Mana
{ Suffix Modifier "Cold" (Tier: 4) }
+20% to Cold Resistance`)
	if err != nil || it.Prefixes != 1 || it.Suffixes != 1 {
		t.Fatal(it, err)
	}
	s := New(it)
	if s.CraftBase {
		t.Fatal("ordinary rare equipment should use totals")
	}
	for _, r := range s.Rows {
		if r.Kind == "affix" && (r.Enabled || !r.Secondary()) {
			t.Fatal(r)
		}
	}
	base := newSearch(s.Item, true)
	body, err := base.Payload()
	if err != nil || !base.SameBase || !base.CraftBase || base.LevelRow().Min != "82" || !strings.Contains(string(body), emptyAffix+`","value":{"min":4}`) || strings.Contains(string(body), totalLife) {
		t.Fatal(string(body), err)
	}
	for _, tc := range []struct {
		p, q int
		want string
	}{{3, 2, emptySuffix}, {2, 3, emptyPrefix}, {3, 3, ""}, {0, 0, ""}} {
		it.Prefixes, it.Suffixes = tc.p, tc.q
		base = newSearch(it, true)
		var got string
		for _, r := range base.Rows {
			if r.Kind == "affix" && r.Enabled {
				got = r.ColumnKey()
			}
		}
		if got != tc.want {
			t.Fatal(tc, got)
		}
	}
	it.Corrupted = true
	if New(it).CraftBase {
		t.Fatal("corrupted crafting base")
	}
}

func TestPropertyVisibility(t *testing.T) {
	it := item.Item{Base: "Jade Amulet", Class: "Amulets", Rarity: "Unique", Name: "Choir of the Storm"}
	for _, tc := range []struct {
		kind, text string
		hidden     bool
	}{
		{"explicit", "Grants Skill: Level 18 Lightning Bolt", true},
		{"explicit", "Grants Skill: Level 19 Lightning Bolt", false},
		{"rune", "+30 to Spirit", true},
		{"enchant", "Allocates Shatter Palm", true},
		{"enchant", "Allocates Zarokh's Gift", false},
		{"implicit", "+10 to Dexterity", true},
		{"implicit", "+10(10-15) to Dexterity", false},
	} {
		it.Mods = []item.Mod{it.ParseMod(tc.text, item.Mod{Kind: tc.kind})}
		r := New(it).Rows[0]
		if !r.Available() || r.Secondary() != tc.hidden || r.Enabled && tc.hidden {
			t.Fatal(tc, r)
		}
	}
	it.Name = "Morior Invictus"
	it.Mods = []item.Mod{it.ParseMod("+30 to Spirit", item.Mod{Kind: "rune"})}
	if New(it).Rows[0].Secondary() {
		t.Fatal("variable socketable hidden")
	}
	it.Class, it.Base = "Jewels", "Diamond"
	it.Mods = []item.Mod{it.ParseMod("+10 to Dexterity", item.Mod{Kind: "implicit"})}
	if New(it).Rows[0].Secondary() {
		t.Fatal("jewel implicit hidden")
	}
}

func TestEquipmentCoverage(t *testing.T) {
	it := item.Item{Class: "Helmets", Base: "Test Helmet", Rarity: "Rare", Armour: 400, Evasion: 120}
	it.Mods = []item.Mod{item.ParseMod("+50(48-55) to Armour", item.Mod{Kind: "explicit"})}
	s := New(it)
	key := strings.Join(it.Mods[0].IDs, ",")
	mod := sampleRoll(t, s, key, 50)
	if !sampleRoll(t, s, "ar", 480).Enabled || !sampleRoll(t, s, "ev", 144).Enabled || mod.HiddenBy != IncludedInDefence || mod.Enabled {
		t.Fatal(s.Rows)
	}
	it.Armour = 0
	if sampleRoll(t, New(it), key, 50).Secondary() {
		t.Fatal("hidden without a matching total")
	}
	it.Rarity = "Normal"
	it.Base = "Closed Helm"
	it.Level = 81
	it.Mods = []item.Mod{item.ParseMod("+10 to Dexterity", item.Mod{Kind: "implicit"})}
	s = New(it)
	if !s.SameBase || !s.LevelRow().Enabled || !sampleRoll(t, s, strings.Join(it.Mods[0].IDs, ","), 10).Enabled {
		t.Fatal(s)
	}
}

func TestCrossbowExclusion(t *testing.T) {
	s := New(item.Item{Class: "Crossbows", Base: "Infernal Crossbow", Rarity: "Rare"})
	body, err := s.Payload()
	if err != nil || !strings.Contains(string(body), cannonID) || !strings.Contains(string(body), `"type":"not"`) {
		t.Fatal(string(body), err)
	}
	lots := []Listing{{base: "Trarthan Cannon", rarity: "Rare", Online: true}, {base: "Infernal Crossbow", rarity: "Rare", Online: true}}
	if hits := s.Match(lots); len(hits) != 1 || hits[0].base != "Infernal Crossbow" {
		t.Fatal(hits)
	}
	s = New(item.Item{Class: "Crossbows", Base: "Trarthan Cannon", Rarity: "Rare"})
	body, err = s.Payload()
	if err != nil || strings.Contains(string(body), cannonID) || !s.SameBase || len(s.Match(lots)) != 1 {
		t.Fatal(string(body), err)
	}
}
