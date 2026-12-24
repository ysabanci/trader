// deno run --allow-read web/tests/labels_test.js
//
// Labels that would lie over one another: spread keeps them apart, in order,
// as near to where they belong as they fit, and lets the one that holds its
// place stand.
import { spread, between, HOLDS } from "../labels.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const box = (y, weight) => ({ y, up: 9, down: 9, weight });
const near = (a, b) => a.length === b.length && a.every((v, i) => Math.abs(v - b[i]) < 1e-3);
const apart = (items, ys) => {
  const o = items.map((_, i) => i).sort((a, b) => ys[a] - ys[b]);
  return o.every((i, k) => !k || ys[i] - ys[o[k - 1]] >= items[o[k - 1]].down + items[i].up - 1e-6);
};

check("uzak olanlar yerinde", near(spread([box(100), box(300), box(200)], 0, 500), [100, 300, 200]));
check("boş liste", spread([], 0, 100).length === 0);
check("çakışan ikisi eşit açılır", near(spread([box(100), box(106)], 0, 500), [94, 112]));
check("üçü: ortadaki yerinde kalır", near(spread([box(100), box(91), box(109)], 0, 500), [100, 82, 118]));
check("yerini tutan kıpırdamaz, ötekiler ondan kaçar", near(spread([box(100, HOLDS), box(97), box(103)], 0, 500), [100, 82, 118]));
check("aynı yükseklikte verilen sırayla", near(spread([box(50), box(50)], 0, 500), [41, 59]));
check("üst kenardan taşmaz", near(spread([box(2), box(5)], 0, 500), [9, 27]));
check("alt kenardan taşmaz", near(spread([box(498), box(499)], 0, 500), [473, 491]));
check("sığmayanlar üstten başlar", near(spread([box(5), box(6), box(7)], 0, 30), [9, 27, 45]));

// The last price keeps its place with the countdown under it: a taller box.
const last = { y: 200, up: 9, down: 24, weight: HOLDS };
check("sayaçlı son fiyat: alttaki sayacın altına iner", near(spread([last, box(204), box(196)], 0, 500), [200, 233, 182]));

// The legend lies over the top of the column, the table over its top or foot.
const two = [box(20), box(30)];
check("üstteki yazının altından başlar", near(spread(two, ...between(two, 90, 500, 500)), [99, 117]));
check("alttaki tablonun üstünde biter", near(spread([box(490)], ...between([box(490)], 0, 400, 500)), [391]));
check("sığmazsa yazının altına girer, taşmaz", near(spread(two, ...between(two, 480, 500, 500)), [473, 491]));
check("altta yer yoksa bütün boy kullanılır", between([box(1), box(2), box(3)], 0, 30, 500).join() === "0,500");

// Whatever is asked, nothing overlaps and the order is kept.
let seed = 7;
const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
let bad = "";
for (let n = 0; n < 400 && !bad; n++) {
  const items = Array.from({ length: 1 + Math.floor(rnd() * 9) }, () => ({ y: rnd() * 400, up: 6 + rnd() * 10, down: 6 + rnd() * 20, weight: rnd() < 0.2 ? HOLDS : 1 }));
  const ys = spread(items, 0, 600);
  const sorted = items.every((a, i) => items.every((b, j) => !(a.y < b.y) || ys[i] < ys[j]));
  if (!apart(items, ys) || !sorted || ys.some((v, i) => v - items[i].up < -1e-6)) bad = JSON.stringify({ items, ys });
}
check("rastgele 400 dizilişte çakışma yok, sıra korunuyor", !bad, bad.slice(0, 400));

if (failed) { console.log(`${failed} kontrol başarısız`); Deno.exit(1); }
console.log("hepsi geçti");
