// deno run --allow-read web/tests/markets_test.js
//
// What a firm's accounts can deal in, as the page reads it: the classes left out, the
// ones it has only some of, and nothing said of a firm that leaves nothing out.
import { lacks, marketText } from "../proppick.js";

let failed = 0;
const check = (name, got, want) => { if (got !== want) { failed++; console.log(`✗ ${name}: "${got}", "${want}" bekleniyordu`); } };
const breakout = { crypto: [], metals: ["binancef:XAUUSDT", "binancef:XAGUSDT"], indices: ["hl:XYZ100"] };

check("forex yok", lacks(breakout, "forex", "yahoo:EURUSD=X"), "forex");
check("yen çifti de forex", lacks(breakout, "forex_jpy", "yahoo:USDJPY=X"), "forex");
check("kripto var", lacks(breakout, "crypto", "binance:BTCUSDT"), "");
check("altın var", lacks(breakout, "metal", "binancef:XAUUSDT"), "");
check("platin yok", lacks(breakout, "metal", "binancef:XPTUSDT"), "bu sembol");
check("DAX yok", lacks(breakout, "index", "yahoo:^GDAXI"), "bu sembol");
check("tek hisse reddedilmez", lacks(breakout, "index", "yahoo:AAPL"), "");
check("petrol yok", lacks(breakout, "energy", "binancef:CLUSDT"), "enerji");
check("bilinmeyen sınıf reddedilmez", lacks(breakout, undefined, "x"), "");
check("sınırı bilinmeyen firma", lacks(undefined, "forex", "yahoo:EURUSD=X"), "");
check("yazıyla", marketText(breakout), "metal (XAUUSD, XAGUSD), endeks (NAS100), kripto");
check("yazacak bir şey yok", marketText(null), "");

console.log(failed ? `${failed} kontrol başarısız` : "hepsi geçti");
if (failed) Deno.exit(1);
