# Trader

Kripto ve forex/emtia için yerel çalışan **strateji backtest** ve **portföy takip**
servisi. Tek bir Go binary'si: HTTP API + gömülü web paneli, veriler yerel SQLite'ta.

> Bu uygulama **emir göndermez** ve hiçbir borsa API anahtarı tutmaz. Sadece
> herkese açık piyasa verisini okur ve senin elle girdiğin işlem defterini tutar.

## Çalıştırma

```bash
go build -o trader ./cmd/trader
./trader
# trader hazır: http://127.0.0.1:8711  (db: ~/.trader/trader.db)
```

Bayraklar:

| Bayrak  | Varsayılan            | Açıklama                      |
|---------|-----------------------|-------------------------------|
| `-addr` | `127.0.0.1:8711`      | Dinlenecek adres              |
| `-db`   | `~/.trader/trader.db` | SQLite veritabanı yolu        |

## Semboller

Sembol `sağlayıcı:sembol` biçiminde yazılır; öneksiz yazarsan uygun sağlayıcı
otomatik seçilir.

| Sağlayıcı | Kapsam                            | Örnek             |
|-----------|-----------------------------------|-------------------|
| `binance` | Spot kripto pariteleri            | `BTCUSDT`, `ETHUSDT` |
| `yahoo`   | Forex, emtia, endeks, hisse       | `yahoo:EURUSD=X`, `yahoo:USDTRY=X`, `yahoo:GC=F` (altın), `yahoo:CL=F` (petrol), `yahoo:^GSPC` |

İkisi de anahtarsız, herkese açık uçlar. Yahoo tarayıcı benzeri bir `User-Agent`
istiyor (istemci bunu gönderiyor), Binance kısıtsız.

Periyotlar: `1m 5m 15m 30m 1h 4h 1d 1w`. Yahoo'da `4h` yok ve geçmişi sınırlı
(1 dakikalık ~7 gün, saatlik ~2 yıl); istemci istenen aralığı bu sınırlara kırpar.

## Stratejiler

| Anahtar | Ne yapar |
|---|---|
| `buy_hold` | İlk bardan sona tam pozisyon; referans çizgisi |
| `sma_cross` | Hızlı SMA yavaş SMA'yı yukarı keserse long |
| `ema_cross` | Aynısının EMA'lı, daha tepkili hâli |
| `rsi_reversion` | RSI aşırı satımda long, aşırı alımda çık |
| `donchian_breakout` | N barın tepesi kırılınca long, M barın dibinde çık |
| `bollinger_reversion` | Alt bandın altında long, orta banda dönünce çık |

Yeni strateji eklemek için `internal/backtest/strategy.go` içindeki `init`'e bir
`register(Strategy{...})` eklemek yeterli: parametreleri panelde otomatik form
olarak çıkar.

### Simülasyonun kuralları

- **İleriye bakış yok.** Sinyal bar *i*'nin kapanışında okunur, bar *i+1*'in
  açılışında doldurulur.
- **İşlem sadece sinyal değişince** yapılır; duran pozisyon her barda yeniden
  ölçeklenmez (yoksa kendi komisyonuyla dönüp durur).
- Komisyon ve kayma **bps** cinsinden, her iki yönde ayrı ayrı uygulanır.
- Açığa satış varsayılan kapalı; açıldığında flat sinyaller short olur.
- Sonda açık kalan pozisyon son kapanışa göre **değerlenir**, kapatılmış gibi
  ücret yazılmaz — böylece işlemlerin toplam K/Z'si sermaye eğrisiyle birebir
  tutar (`TestTradePnLMatchesEquityChange` bunu doğruluyor).

Metrikler: toplam getiri, al-tut karşılaştırması, CAGR, maksimum düşüş, Sharpe,
Sortino, yıllık oynaklık, piyasada kalma oranı, kazanma oranı, kâr faktörü,
en iyi/en kötü işlem, ödenen komisyon.

## Portföy

İşlemleri panelden elle eklersin; maliyet **FIFO** yöntemiyle hesaplanır.
Alımın komisyonu maliyeti yükseltir, satımınki hasılatı düşürür — yani
gerçekleşmiş K/Z komisyondan arındırılmıştır. Açığa satış (elde olmayanı satmak)
desteklenir, pozisyon eksi miktarla görünür.

Güncel fiyat alınamayan sembol maliyetiyle değerlenir ve panelde uyarı çıkar;
uydurma kâr/zarar gösterilmez.

## API

| Uç | Açıklama |
|---|---|
| `GET /api/meta` | Periyotlar, sağlayıcılar, stratejiler ve parametre şemaları |
| `GET /api/candles?symbol=&interval=&days=` | Mumlar (`start`/`end` de kabul edilir) |
| `GET /api/quote?symbol=` | Son fiyat |
| `POST /api/backtest` | Simülasyon çalıştırır, sonuç + metrik + işlem listesi döner |
| `GET/POST /api/trades`, `DELETE /api/trades/{id}` | İşlem defteri |
| `GET /api/portfolio` | Pozisyonlar, K/Z, dağılım |

```bash
curl -s localhost:8711/api/backtest -H 'Content-Type: application/json' -d '{
  "symbol":"BTCUSDT","interval":"1d","days":730,
  "strategy":"sma_cross","params":{"fast":20,"slow":50},
  "initialCash":10000,"feeBps":10,"slippageBps":5
}'
```

## Veri önbelleği

İndirilen mumlar SQLite'a yazılır; sonraki isteklerde sadece eksik baş ve hâlâ
oluşmakta olan son kısım ağdan çekilir. Ağ kesikse önbellekteki veri sunulur, bu
durum log'a düşer.

## Geliştirme

```bash
go test ./...   # gösterge, backtest motoru ve portföy testleri
go vet ./...
gofmt -l .
```

Panel `web/` altında, binary'ye gömülür (`web/embed.go`). Grafikler dış kütüphane
olmadan canvas üzerine çizilir; renk paleti açık ve koyu tema için ayrı ayrı
seçilmiş ve renk körlüğü ayrımı doğrulanmıştır.
