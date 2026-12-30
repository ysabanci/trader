// deno run --allow-read web/tests/booksets_test.js
//
// The ready-made sets put their names on the Journal's lists and take back only
// what is theirs and nobody uses.
import { SETS, isOn, turned } from "../booksets.js";
import { sessionOf } from "../bookmath.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const set = (name) => SETS.find((s) => s.name === name);
const unused = () => false;

// A new account (internal/server/book.go), and one that began with the ICT names.
const fresh = { setup: ["Kırılım", "Geri çekilme", "Trend devamı", "Dönüş", "Yatay piyasa", "Haber", "Diğer"], session: ["Asya", "Londra", "New York", "Seans dışı"], tf: ["5m"] };
const old = { setup: ["MMXM Buy Model", "MMXM Sell Model", "Sweep + CHoCH + FVG", "Order Block retest", "Silver Bullet FVG", "Diğer"],
  session: ["Asya", "London KZ", "NY AM KZ", "Silver Bullet", "London Close", "NY PM", "Killzone dışı"] };
const on = (lists) => SETS.filter((s) => isOn(s, lists)).map((s) => s.name).join();
check("yeni hesap Genel ile, eskisi ICT ile açılıyor", on(fresh) === "Genel" && on(old) === "ICT", `${on(fresh)} | ${on(old)}`);

let l = turned(fresh, set("Fibonacci"), unused);
check("açılan setin adları Diğer'in önüne geliyor", same(l.setup.slice(-4), ["61.8 geri çekilme", "78.6 geri çekilme", "Uzatma hedefi", "Diğer"]) && same(l.session, fresh.session) && l.tf === fresh.tf, l.setup.join());
check("aynı anda ikisi açık", on(l) === "Genel,Fibonacci", on(l));
check("kapatınca eski hâli", same(turned(l, set("Fibonacci"), unused), fresh));

l = turned(fresh, set("ICT"), unused);
check("ICT seans adlarını da getiriyor", l.session.includes("NY AM KZ") && l.session.filter((v) => v === "Asya").length === 1, l.session.join());
l = turned(l, set("ICT"), unused);
check("öteki setin ortak adı kalıyor", same(l, fresh), JSON.stringify(l));

l = turned({ ...fresh, setup: ["Benim setup'ım", ...fresh.setup] }, set("Genel"), (k, v) => k === "setup" && v === "Dönüş");
check("kendi yazdığın ve işlemde kullanılan ad kalıyor", same(l.setup, ["Benim setup'ım", "Dönüş", "Diğer"]), l.setup.join());
check("seans listesi boş kalmıyor", same(turned(old, set("ICT"), unused).session, fresh.session));

l = turned({ ...fresh, setup: ["order BLOCK"] }, set("SMC"), unused);
check("büyük küçük harf ayırmadan ikinci kez eklenmiyor", l.setup.length === 5 && isOn(set("SMC"), l), l.setup.join());

const names = SETS.flatMap((s) => [...s.setup, ...(s.session || [])]);
check("adlar 60 karakteri ve virgülü geçmiyor", names.every((n) => n.length <= 60 && !n.includes(",")));
const all = SETS.reduce((lists, s) => (isOn(s, lists) ? lists : turned(lists, s, unused)), fresh);
check("hepsi açıkken liste sınırın altında", all.setup.length < 80 && on(all) === SETS.map((s) => s.name).join(), String(all.setup.length));

// A trade nobody filed gets the session its hour falls in, by the names in use.
const at = (session, lists) => sessionOf({ session }, lists.session);
check("saatten bulunan seans listenin adıyla yazılıyor", ["Londra", "NY AM", "NY öğle", "seans dışı"].map((s) => at(s, fresh)).join() === "Londra,New York,New York,Seans dışı"
  && ["Londra", "NY AM", "NY öğle", "seans dışı"].map((s) => at(s, old)).join() === "London KZ,NY AM KZ,Killzone dışı,Killzone dışı");
check("elle seçilen seans olduğu gibi", sessionOf({ session: "Londra", sessionTag: "NY PM" }, fresh.session) === "NY PM" && sessionOf({}, fresh.session) === "");

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
