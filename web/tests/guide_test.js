// deno run --allow-read web/tests/guide_test.js
//
// The guide must explain everything the terminal offers: a drawing tool or an
// indicator added later without a line in guidetext.js fails here, and so
// does a line left behind for one that was removed.
import { TOOLS } from "../tools.js";
import { INDICATORS } from "../indmath.js";
import { SECTIONS, TOOL_NOTES, INDICATOR_NOTES } from "../guidetext.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};

const railTools = Object.entries(TOOLS).filter(([, d]) => !d.generated).map(([k]) => k);
const missingTools = railTools.filter((k) => !TOOL_NOTES[k]?.trim());
check("her çizim aracının açıklaması var", missingTools.length === 0, missingTools.join(", "));
const staleTools = Object.keys(TOOL_NOTES).filter((k) => !railTools.includes(k));
check("olmayan araca açıklama yok", staleTools.length === 0, staleTools.join(", "));

const missingInd = Object.keys(INDICATORS).filter((k) => !INDICATOR_NOTES[k]?.trim());
check("her göstergenin açıklaması var", missingInd.length === 0, missingInd.join(", "));
const staleInd = Object.keys(INDICATOR_NOTES).filter((k) => !INDICATORS[k]);
check("olmayan göstergeye açıklama yok", staleInd.length === 0, staleInd.join(", "));

const ids = SECTIONS.map((s) => s.id);
check("bölüm kimlikleri benzersiz", new Set(ids).size === ids.length, ids.join(","));
check("bölüm kimlikleri bağlantıya uygun", ids.every((id) => /^[a-z0-9-]+$/.test(id)), ids.join(","));
const shapes = ["p", "h", "steps", "items", "keys", "tip", "warn", "tools", "indicators"];
for (const s of SECTIONS) {
  check(`${s.id}: başlık var`, !!s.title?.trim());
  for (const b of s.blocks) {
    check(`${s.id}: tanınan blok`, shapes.some((k) => k in b), JSON.stringify(b).slice(0, 80));
    for (const it of b.items || []) check(`${s.id}: öğe dolu`, !!it.t?.trim() && !!it.d?.trim(), JSON.stringify(it).slice(0, 80));
  }
}
check("araç ve gösterge listeleri kılavuzda", SECTIONS.some((s) => s.blocks.some((b) => b.tools)) && SECTIONS.some((s) => s.blocks.some((b) => b.indicators)));

// Unbalanced **bold** or `code` would leave raw markers on the page.
const texts = [];
for (const s of SECTIONS) {
  texts.push(s.lead || "");
  for (const b of s.blocks) {
    for (const k of ["p", "tip", "warn"]) if (b[k]) texts.push(b[k]);
    for (const st of b.steps || []) texts.push(st);
    for (const it of b.items || []) texts.push(it.t, it.d);
    for (const k of b.keys || []) texts.push(k.d);
  }
}
texts.push(...Object.values(TOOL_NOTES), ...Object.values(INDICATOR_NOTES));
const odd = texts.filter((t) => (t.match(/\*\*/g) || []).length % 2 || (t.match(/`/g) || []).length % 2);
check("kalın ve kod işaretleri kapalı", odd.length === 0, odd.map((t) => t.slice(0, 50)).join(" | "));

if (failed) {
  console.log(`${failed} kontrol başarısız`);
  Deno.exit(1);
}
console.log("hepsi geçti");
