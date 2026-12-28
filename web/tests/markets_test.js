// deno run --allow-read web/tests/markets_test.js
//
// What a firm's accounts can deal in, as the page reads it: the classes it has none of,
// those it lists, those it has all of, and nothing said of what it does not mention.
import { lacks } from "../proppick.js";

let failed = 0;
const check = (name, got, want) => { if (got !== want) { failed++; console.log(`✗ ${name}: "${got}", "${want}" bekleniyordu`); } };
const firm = { page: "https://x", has: { forex: [], metals: ["XAUUSD", "XAGUSD"], indices: ["*"] } };

check("sınıfı yok", lacks(firm, { market: "forex", listed: "EURUSD" }), "forex");
check("listede", lacks(firm, { market: "metals", listed: "XAUUSD" }), "");
check("listede değil", lacks(firm, { market: "metals", listed: "XPTUSD" }), "XPTUSD");
check("hepsi var", lacks(firm, { market: "indices", listed: "GER40" }), "");
check("firma söylemiyor", lacks(firm, { market: "crypto", listed: "BTC" }), "");
check("tanınmayan (tek hisse)", lacks(firm, { market: "", listed: "" }), "");
check("adı bilinmeyen metal", lacks(firm, { market: "metals", listed: "" }), "");
check("sınırı bilinmeyen firma", lacks(undefined, { market: "forex", listed: "EURUSD" }), "");
check("bilgisi henüz gelmemiş", lacks(firm, undefined), "");

console.log(failed ? `${failed} kontrol başarısız` : "hepsi geçti");
if (failed) Deno.exit(1);
