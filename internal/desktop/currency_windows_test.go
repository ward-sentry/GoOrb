package desktop

import (
	"runtime"
	"strings"
	"testing"

	"github.com/ward-sentry/GoOrb/internal/market"
)

func TestCurrencySymbols(t *testing.T) {
	for i, id := range []string{"exalted", "chaos", "divine"} {
		sym := currencyFor(id)
		if sym.image != id || currencyFor(market.Units[i]) != sym || currencyFor(symbols[i]) != sym {
			t.Fatalf("inconsistent currency %s: %+v", id, sym)
		}
	}
	if got := currencyFor("unlisted"); got.image != "" || got.label != "unlisted" {
		t.Fatal(got)
	}
	for _, base := range []string{"Exalted Orb", "Chaos Orb", "Regal Orb", "Orb of Transmutation", "Orb of Augmentation"} {
		for _, tier := range []string{"Greater", "Perfect"} {
			name := tier + " " + base
			got := currencyFor(strings.ReplaceAll(strings.ToLower(name), " ", "-"))
			if got.name != name || got != currencyFor(name) || !market.HasHistoryID(got.name) ||
				got.image != currencyFor(base).image || got.label == currencyFor(base).label || got.label == "" {
				t.Errorf("%s: %+v", name, got)
			}
		}
	}
}

func TestCurrencyIcons(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var u overlay
	defer u.release()
	if u.currencyIcon(currencyFor("../exalted"), 20) != 0 || len(u.currencyIcons) != 0 {
		t.Fatal("unknown currency loaded a resource")
	}
	files, err := currencyImages.ReadDir("assets/currency")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, dpi := range []int{96, 120, 144, 192} {
		u.prepare(dpi, 800)
		if len(u.currencyIcons) != 0 {
			t.Fatal("stale icons after DPI change")
		}
		for key, sym := range currencySymbols {
			icon := u.currencyIcon(sym, u.px(20))
			if icon == 0 || u.currencyIcon(sym, u.px(20)) != icon {
				t.Fatal(key, dpi, icon)
			}
		}
		if len(u.currencyIcons) != len(files) {
			t.Fatal(len(u.currencyIcons), len(files))
		}
	}
}
