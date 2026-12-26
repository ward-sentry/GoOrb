// Executed inside the pinned reference renderer, using its own Vitest setup.
import fs from "node:fs";
import { test } from "vitest";
import { setupTests } from "@specs/vitest.setup";
import { createTestCreateOptions } from "@specs/helper";
import * as examples from "@specs/Parser/items";
import { init } from "@/assets/data";
import { parseClipboard, ItemCategory, ItemRarity } from "@/parser";
import { createPresets } from "@/web/price-check/filters/create-presets";

// Stress the text matching path. These combinations need not drop in game.
function syntheticCases(path: string) {
  const headers: Record<string, string[]> = {
    explicit: ["Prefix Modifier", "Префикс"],
    implicit: ["Implicit Modifier", "Собственное свойство"],
    enchant: ["Enhancement", "Улучшение"],
    crafted: ["Crafted Prefix Modifier", "Ремесленное Префикс"],
    desecrated: ["Desecrated Prefix Modifier", "Очернённое Префикс"],
    fractured: ["Fractured Prefix Modifier", "Расколотое Префикс"],
  };
  return fs.readFileSync(path, "utf8").trimEnd().split(/\r?\n/).map((line, i) => {
    const [label, context] = line.split("\t");
    const ru = /[а-яё]/i.test(label);
    const weapon = context.startsWith("weapon.");
    const kind = context.split(".").at(-1)!;
    const base = ru
      ? [weapon ? "Двуручные мечи" : "Кольца", weapon ? "Святой длинный меч" : "Золотое кольцо"]
      : [weapon ? "Two Hand Swords" : "Rings", weapon ? "Holy Longsword" : "Gold Ring"];
    const text = label.replaceAll("#", "12");
    const mod = kind === "rune" ? text + " (rune)" : "{ " + headers[kind][Number(ru)] + " }\n" + text;
    const raw = [(ru ? "Класс предмета: " : "Item Class: ") + base[0],
      ru ? "Редкость: Редкий" : "Rarity: Rare", ru ? "Проверка" : "Test", base[1],
      "--------", ru ? "Уровень предмета: 82" : "Item Level: 82", "--------", mod].join("\n");
    return {name: "stats.tsv:" + (i + 1) + "/" + context, raw};
  });
}

test("export initial properties", async () => {
  const file = process.env.GOORB_REFERENCE!;
  const templates = process.env.GOORB_TEMPLATES;
  let cases = templates ? syntheticCases(templates) : JSON.parse(fs.readFileSync(file, "utf8"));
  if (!templates) {
    for (const [name, sample] of Object.entries(examples)) {
      if (sample && typeof sample === "object" && "rawText" in sample && typeof sample.rawText === "string")
        cases.push({name: "ee/" + name, raw: sample.rawText});
    }
    const seen = new Set<string>();
    cases = cases.filter((c: {raw: string}) => {
      const key = c.raw.trim().replaceAll("\r\n", "\n");
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    });
  }
  for (const language of ["en", "ru"]) {
    setupTests({language});
    await init(language);
    for (const c of cases) {
      if ((/^(Класс предмета|Редкость):/.test(c.raw) ? "ru" : "en") !== language) continue;
      try {
        const parsed = parseClipboard(c.raw);
        if (parsed.isErr()) throw Error(JSON.stringify(parsed.error));
        const item = parsed.value;
        const { active, presets } = createPresets(item, createTestCreateOptions());
        c.active = active;
        c.presets = presets.map(p => ({
          id: p.id,
          rows: p.stats.map(s => ({
            label: s.text, ids: s.tradeId, value: s.roll?.value, option: s.option?.value,
            hidden: s.hidden || "", enabled: !s.disabled, kind: s.tag
          }))
        }));
        if (item.category !== ItemCategory.Sentinel &&
            !(item.category === ItemCategory.Map && item.rarity === ItemRarity.Unique)) {
          for (const m of item.unknownModifiers)
            for (const p of c.presets)
              p.rows.push({label:m.text, ids:[], enabled:false, kind:m.type});
        }
      } catch (e) {
        c.error = String(e);
      } finally {
        performance.clearMarks();
        performance.clearMeasures();
      }
    }
  }
  fs.writeFileSync(file, JSON.stringify(cases));
}, 60000);
