# Trader

Kripto, altın, endeks ve forex için canlı grafik, alarm, demo hesap ve işlem
günlüğü. Tek bir Go programı: HTTP API, canlı akış ve gömülü web paneli; veriler
SQLite'ta.

**[trader.yigitsabanci.com/demo](https://trader.yigitsabanci.com/demo)** — hesap
açmadan dene: boş ve geçici bir hesap, firmanı ve demonu kendin seçersin.

**In English:** a trading panel in a single Go program. Live charts with drawing
tools and ICT layers, alerts that reach Telegram and the phone with the page
closed, a demo account under a prop firm's own rules, and a journal that counts in
R. The page is plain JavaScript modules over Lightweight Charts, the data sits in
SQLite, prices arrive over WebSocket and go out over SSE. All of it reads in
English too: **[trader.yigitsabanci.com/demo?lang=en](https://trader.yigitsabanci.com/demo?lang=en)**
opens an empty trial account, no sign-up.

![Altın grafiği: Fibonacci çizimi, fiyat alarmı, demo işlemin giriş ve çıkışı, haber işaretleri](docs/img/grafik.webp)

<table>
<tr>
<td width="74%"><img src="docs/img/pano.webp" alt="Pano: net değer ve bakiye çizgisi, prop hesabının limitleri, demo hesap, alarmlar, izleme listesi"></td>
<td width="26%"><img src="docs/img/telefon.webp" alt="Aynı grafiğin telefondaki hâli"></td>
</tr>
</table>

- **Grafik:** canlı mumlar, çizim araçları, göstergeler, ICT katmanları, çoklu
  grafik ve geçmişi mum mum oynatma.
- **Alarm:** fiyat, çizim, anahtar seviye ve ICT olayları; sunucuda izlenir,
  Telegram'a ve cihaz bildirimine sayfa kapalıyken de gider.
- **Demo hesap:** sanal parayla canlı fiyattan işlem; emirler, SL ve TP sunucuda
  (`internal/demo`) dolar. Birkaç demo yan yana sürer; bir prop firmasının
  kurallarıyla başlatılan, limit dolunca kalır, hedef tamamlanınca geçer ve
  sonucu Journal › Denemeler'de birikir. Geçilen demo fonlanmış hesapla sürer:
  kârdan sana düşen ve ödemeler firmanın kurallarıyla hesaplanır.
- **Journal ve prop:** işlemlerin R cinsinden istatistiği, prop firması
  kurallarına uzaklık.
- **Backtest:** stratejileri maliyetleriyle sınar.

> Bu uygulama **emir göndermez** ve hiçbir borsa API anahtarı tutmaz: yalnız
> herkese açık piyasa verisini okur.
>
> **Giriş zorunludur.** Panel, API ve canlı akış oturum ister; oturumsuz
> yalnız giriş ve kayıt sayfaları, hesap açmadan denemenin kapısı ve sağlık
> denetimi görünür. Kayıt yöneticinin onayından geçer.

## Mimari

```mermaid
flowchart LR
  subgraph kaynak["Herkese açık fiyatlar"]
    YH["Yahoo"]
    HL["Hyperliquid"]
    BN["Binance spot ve vadeli"]
  end
  RSS["RSS haberleri,<br/>ekonomik takvim"]
  subgraph servis["trader (tek Go programı)"]
    MK["market, feed<br/>mumlar ve önbellek"]
    LV["live<br/>fiyat yayını"]
    AL["alerts, ictalert"]
    DM["demo<br/>emir, SL, TP"]
    NW["news, calendar"]
    SV["server<br/>HTTP API, oturum, gömülü panel"]
    DB[("SQLite")]
  end
  YH & HL & BN -- HTTP --> MK
  BN -- WebSocket --> LV
  MK --> SV
  MK --> LV
  LV --> SV & DM & AL
  RSS --> NW
  AL & DM & NW & SV <--> DB
  MK <--> DB
  SV -- "HTTP + SSE" --> PN["Panel<br/>tarayıcı, telefon"]
  AL & DM & NW --> TG["Telegram, Web Push"]
```

- **Tek süreç, tek dosya.** Panel, grafik kütüphanesi ve yazı tipi programın
  içindedir (`web/embed.go`); kurulum bir dosyayı kopyalamaktır. Arayüzde
  çatı ve derleme adımı yok, tarayıcının kendi modülleri kullanılır.
- **Fiyat bir kez gelir, herkese dağılır.** Kaç sayfa açık olursa olsun
  Binance'in spot ve vadeli yayınına birer bağlantı durur; `live.Hub` her sayfaya yalnız izlediği
  sembolleri yollar. Alarm ve demo motoru aynı fiyatı dinler, bu yüzden
  grafikte görülen fiyatla dolan emir aynıdır.
- **Küçük bir makineye göre.** Servis 300 MB bellek tavanıyla paylaşılan
  çekirdekli bir sunucuda çalışır; mumlar SQLite'ta önbelleklenir ve yalnız
  eksik parça indirilir. Ölçümler: [Kaç sayfa kaldırır](#kaç-sayfa-kaldırır).
- **Her satırın bir sahibi var.** Hesapların verisi `owner` sütunuyla ayrılır;
  hesapsız ziyaretçiler ayrı bir izin listesinin arkasındadır.
- **Kurulum kendini geri alır.** `deploy.sh` testleri koşar, yedek alır,
  kurar, doğrular; doğrulama düşerse önceki sürüme döner.
- **Testler.** Yüzlerce Go testi ve gerçek Chrome'da 28 set
  (`e2e/`), her PR'da; tarayıcı setleri uydurma fiyatlarla, piyasaya çıkmadan
  koşar.

## Çalıştırma

```bash
go build -o trader ./cmd/trader
./trader
# trader hazır: http://127.0.0.1:8711  (db: ~/.trader/trader.db)

# ikinci terminalde, servis çalışırken:
./trader user add --email sen@ornek.com
```

Bayraklar:

| Bayrak          | Varsayılan            | Açıklama                              |
|-----------------|-----------------------|---------------------------------------|
| `-addr`         | `127.0.0.1:8711`      | Dinlenecek adres                      |
| `-db`           | `~/.trader/trader.db` | SQLite veritabanı yolu                |
| `-backup-every` | `24h`                 | Otomatik yedek aralığı; `0` kapatır   |
| `-backup-keep`  | `7`                   | Tutulacak yedek sayısı                |
| `-guest`        | `true`                | Giriş sayfasındaki "Hesap açmadan dene" ve örnek hesap; `-guest=false` kapatır |
| `-markets`      | `live`                | `synthetic`: uydurma fiyatlar, tarayıcı testleri için |
| `-calendar-url` | ForexFactory haftası  | Ekonomik takvimin XML adresi          |

## Yedekler

Servis veritabanının tutarlı bir kopyasını her gün kendi klasörüne alır
(`VACUUM INTO`, son 7 kopya). Sunucu kaybolursa bunlar da gider; bu yüzden
`deploy/offsite/` en yenisini her gün **sunucu dışına** taşır:

- `trader-offsite-backup.timer` her gün 04:30 UTC'de en yeni kopyayı
  `zstd` ile sıkıştırır, sahibinin **age** açık anahtarına şifreler ve Oracle
  Object Storage'daki gizli `trader-backups` deposuna yükler; 30 günden
  eskileri siler. Hata olursa Telegram'a yazar. Sonucu servisin klasörüne
  de bırakır (`offsite-ok` / `offsite-err`); yöneticinin **Sistem** ekranı
  dış yedeği oradan okur.
- Sunucu yalnız açık anahtarı bilir; gizli anahtar sunucuda değil, sahibinin
  bilgisayarındadır. Depoyu ya da sunucuyu ele geçiren yedeği okuyamaz.
  **Gizli anahtar kaybolursa yedekler de açılamaz:** bir kopyası parola
  yöneticisinde durmalı.
- Sunucunun yetkisi bir dinamik grup (`trader-backup-dg`) ve yalnız bu
  depodaki nesnelere izin veren bir politikayla (`trader-backup-pol`) sınırlı;
  anahtar ya da parola tutmaz (instance principal).
- Kurulum: `AGE_PUB=… AGE_LINUX=… ./deploy/offsite/kur.sh`.
- Geri yükleme provası: `./deploy/offsite/geri-yukle.sh` en yeni yedeği
  indirir, çözer, bütünlük denetimini yapar ve tablolarını sayar.
- Silinmiş bir hesap, silinmeden önceki yedeklerde durur: dış yedekler ve
  `deploy.sh`'ın aldığı kopyalar 30 günde silinir. **Eski bir yedek geri
  yüklenirse o hesap da döner;** yedekten sonra silinenler yeniden silinmeli.
  Numaraları eski veritabanının `deleted_accounts` tablosunda, servis logunda
  (`hesap silindi: user:N`) ve Telegram'daki bildirimde yazar.

## Sistem ekranı

Yönetici hesap menüsündeki **Sistem**'den sunucunun her parçasını tek
tabloda görür: sürüm ve açık kalma süresi, son 24 saatin 5xx sayısı, yerel ve
dış yedek, disk ve veritabanı boyutu, Binance akışları, fiyat okuyucu,
ekonomik takvim, Telegram, e-posta, tarayıcı bildirimi, her haber kaynağı,
bekleyen kayıt istekleri ve alarmlar. Her satırda durum (iyi / uyarı / hata /
kapalı), son başarı ve son hata. Parçalar çalışırken durumlarını bildirir;
bir süre başarı bildirmeyen parça (ör. 36 saattir yedek alınmamışsa) hata
görünür. Kaynak: `GET /api/admin/health` (yalnız yönetici).

On dakika hatada kalan satır Telegram'a (sunucu mesajları) bir kez yazılır,
düzelince bir kez daha; uyarılar yalnız ekranda kalır.

### Prop firma kuralları

Hazır prop profilleri (`internal/prop/presets*.go`) 44 firmanın kendi
sayfalarından okunmuş hedef, limit ve ücretlerdir; işlem komisyonları
`internal/prop/costs.go` içindedir ve demo hesap onları keser: bir firmanın
kurallarıyla süren demo o firmanınkini, serbest demo izlenen prop hesabının
firmasınınkini (Demo hesap → Komisyon'dan değişir). Fonlanmış hesabın kâr payı,
ödeme aralığı ve koşulları `internal/prop/payouts.txt`, firmaların kaldıraçları
`internal/prop/leverage.txt` içindedir; demo, kaldıracın yetmediği lotu açmaz.
Bu ikisi elle okunur, aşağıdaki günlük okumaya girmez. `internal/propwatch` hedef ve ücret
sayfalarını günde bir kez yeniden okur (sayfa başına bir istek, robots.txt'ye
uyarak) ve bizdeki sayılarla karşılaştırır. Firma başına okuyucu yoktur: her
sayfa fiyatlarına ve kural satırlarına indirgenir, ücretlerimizin durduğu yer
ilk okumada öğrenilir. **Sistem → Prop firma kuralları → Aç**:

- Sayfası değişen firma en üste çıkar; hangi ücretin ne olduğu ve hangi kural
  satırının değiştiği yazar. Yeni ücret tek basışla alınır, program **Düzelt**
  ile elle değiştirilir. İkisi de yeni sürüm gerektirmez, veritabanında durur
  ve koddaki sayılar daha yeni bir tarihte okunana kadar onların yerine geçer.
- **Sayılar doğru**: sayfaya bakıldı, bizdeki sayılar geçerli.
- Komisyonun yazdığı sayfada kullandığımız rakam artık yoksa o da değişiklik
  sayılır.
- Otomatik okumayı geri çeviren ya da fiyatını düz sayfada göstermeyen
  firmalar elle izlenir; 30 gün bakılmayan uyarı olur.

Değişiklik Telegram'a bir kez yazılır, o firmayı seçen kullanıcıya da formda
sayıların eskimiş olabileceği söylenir. Uçlar `/api/admin/prop-rules` altında
ve yalnız yöneticiye açıktır.

Hesap menüsündeki **Firma bilgileri** (yalnız yönetici) firmaları alfabetik
sıralar ve her birinin kural, ücret, sıfırlama saati, piyasa, komisyon, kaldıraç,
swap ve ödeme bilgisini işaretler: bulundu, kısmen, bulunamadı
(`internal/prop/facts.go`). Firma açılınca değerler sayfaları ve okundukları
günle görünür; bakılan değer **Doğru** diye işaretlenir ya da yanına not düşülür.
İşaret, değer değişince kendiliğinden kalkar. Kural, ücret ve saat buradan da
düzeltilir; gerisi kodla gelen tablolardadır, notlar oraya yeni sürümle işlenir.

## Canlı akış

Sayfalar fiyatları, alarmları ve demo dolumlarını `/api/live` olay
akışından alır. Akış gzip'le gider; bir akışın sıkıştırıcısı akış açık
kaldıkça ~0,8 MB tutar, bu yüzden aynı anda en çok `TRADER_LIVE_GZIP_MAX`
(varsayılan 64) akış sıkıştırılır, gerisi sıkıştırmasız gider.
`TRADER_LIVE_GZIP=0` ya da `TRADER_LIVE_GZIP_MAX=0` sıkıştırmayı kapatır.
Sunucuda `sudo systemctl edit trader` → `[Service]` altına
`Environment=TRADER_LIVE_GZIP_MAX=…`.

- 64 sıkıştırıcı ~51 MB eder, servisin bellek tavanı 300 MB (`MemoryMax`):
  sayıyı artırmadan önce o payı hesaba kat (128 akış ~102 MB).
- Daha hafif bir seviye yer açmıyor. İki dakikalık, panelinkine benzeyen bir
  akışta (her olaydan sonra flush) yazıcı başına bellek ve oran: varsayılan
  seviye 795 KB / 6,2×, seviye 2 794 KB / 5,0×, BestSpeed 1.177 KB / 2,4×,
  HuffmanOnly 719 KB / 1,3×. İşlemci maliyeti olay başına ~7 µs; sınırı
  bellek koyuyor.

### Kaç sayfa kaldırır

`cmd/livebench` servisi ayrı bir süreçte (GOMAXPROCS=2, GOMEMLIMIT ayarlı)
açar, N akış bağlar, fiyat yayımlar; işlemciyi, belleği, gecikmeyi ve
veritabanı okumalarını ölçer: herkes aynı anda bağlanırken, herkes
dururken ve on hesap grafik ve liste değiştirirken.

```bash
go build -o /tmp/livebench ./cmd/livebench
caffeinate -i /tmp/livebench -n 100,500,1000   # -rate 12: gerçek akış hızı
```

Yalnız Go sürecini görür: nginx, TLS ve Cloudflare sayılarda yok. Gerçek
akış hızında (akış başına ~5 olay/s) Mac'te 1000 akış çekirdeğin
%11–14'ünü, 2000 akış %18–22'sini tuttu. Canlı sunucu (paylaşılan 2 vCPU'lu
küçük bir makine, boştayken bile %12–35 steal) aynı JSON işini ~10 kat yavaş
yapıyor; bu çarpanla 1000 akış orada ~1–1,5 vCPU eder. Tahmin: sınırı
önce işlemci koyar, rahat ~500 akış, makine boştayken ~1000; bellek 2000
akışa yetiyor.

- **Bellek:** Go'nun çöp toplayıcısı `MemoryMax=300M`'ı bilmez;
  `GOMEMLIMIT=240MiB` ona tavanın altında sıkı toplamasını söyler. Bu
  sınırla 2000 akış 241 MB'ta kaldı, 3000'de çöp toplayıcı boğuldu (istek
  p99 ~200 ms). `deploy/systemd/trader.service`'te var ama deploy birimi
  kurmaz; sunucuda bir kez: `sudo systemctl edit trader` → `[Service]`
  altına `Environment=GOMEMLIMIT=240MiB`, sonra
  `sudo systemctl restart trader`.
- **nginx:** her akış nginx'te iki bağlantı tutar (Cloudflare'den gelen ve
  servise giden). 2 işçi × `worker_connections 1024` ile: işçiler
  eşit bölüşse ~1000 akışta, biri payından fazlasını alırsa daha önce yeni
  bağlantılar reddedilir (`worker_connections are not enough`). Öneri:
  sunucunun `nginx.conf`'unda (depoda değil)
  `events { worker_connections 4096; }`, sonra
  `sudo nginx -t && sudo systemctl reload nginx`. Boş yuvalar işçi başına
  ~2 MB (hesap); `worker_rlimit_nofile 65535` zaten yeterli, servisin kendi
  dosya sınırını (yumuşak 1024) Go açılışta sert sınıra (524288) çıkarır.
  Bağlantı başına TLS belleği ölçülmedi.

## Giriş ve hesaplar

- **Giriş:** e-posta ya da kullanıcı adı ve şifreyle. Şifre argon2id ile
  saklanır; en az 12 karakter, en yaygın şifreler reddedilir, karmaşıklık kuralı
  yoktur.
- **Oturum:** sunucuda tutulur, veritabanında yalnız anahtarın özeti durur.
  24 saat hareketsizlikte ya da en geç 7 günde biter. Çerez `__Host-session`
  (HttpOnly, Secure, `SameSite=Strict`); yerelde düz HTTP'de `trader_session`.
- **Hatalı giriş:** e-posta yanlış da olsa şifre yanlış da olsa aynı mesaj ve
  aynı süre. Hesap ve IP başına artan bekleme (1 sn → 15 dk), kalıcı kilit yok.
  Sınır hesaba göre tutulur; adı ve adresi ayrı ayrı denemek ek hak kazandırmaz.
- **Kayıt:** `/register` — kullanıcı adı, ad, soyad, e-posta, şifre. Başvuru
  hesap değildir: yönetici panelde (👤 → Kayıt istekleri) onaylar, başvurana
  7 gün geçerli tek kullanımlık etkinleştirme bağlantısı gider, bağlantıya
  tıklanınca hesap açılır ve oturum başlar. Reddedilene e-posta gitmez.
  Kayıt ve "şifremi unuttum" bir adresin kayıtlı olup olmadığını hiçbir
  yanıtta söylemez; kullanıcı adı alınmışsa söylenir.
- **Şifremi unuttum:** `/forgot` → 30 dakika geçerli tek kullanımlık bağlantı →
  `/reset`. Şifre değişince hesabın bütün oturumları kapanır.
- **E-posta:** yalnız iki tür gider — etkinleştirme ve sıfırlama. Resend
  (`TRADER_RESEND_KEY`, `TRADER_MAIL_FROM`, bağlantılar için `TRADER_PUBLIC_URL`;
  sunucuda `/etc/trader/mail.env`, root 0600). Günde en çok 80. Anahtar yoksa
  e-posta kapalıdır ve onay açıkça reddedilir; yerelde `TRADER_MAIL_LOG=1`
  e-postaları loga yazar.
- **Profil sayfası:** kullanıcı adı, ad, soyad; şifre değiştirme (mevcut şifre
  sorulur, yanlışı giriş deneme sınırına sayılır; diğer cihazlar kapanır, bu
  cihaz açık kalır); açık oturumlar ve "diğer cihazlardan çık". E-posta buradan
  değiştirilemez.
- **Hesap silme:** Profil → Hesabı sil (şifreyle) ya da, e-postayla gelen bir
  talep için, `trader user delete`. Sahibi o hesap olan her satır, oturumlar,
  başvurular ve giriş kayıtları tek işlemde silinir; dosyadaki yerleri sıfırla
  yazılır. Yalnız hesabın numarası ve silinme anı kalır (`deleted_accounts`),
  numara bir daha verilmez. Tek yönetici silinemez.
- **Hesap açmadan deneme:** giriş sayfasındaki "Hesap açmadan dene" ya da
  `/demo`. Her ziyaretçi kendine ait, boş bir hesap alır (`guest:` ile başlayan
  sahip); üç saat açılmazsa, bir gün dolunca, çıkınca ya da servis yeniden
  başlayınca satırları silinir. Okuma için `guestReads`, yazma için
  `guestWrites` listesindeki uçlar açıktır; listeye konmayan yeni bir uç kapalı
  doğar. Yalnız başlangıç izleme listesinin sembolleri, son 5000 mumla açılır;
  bir ziyaretçi en çok 500 satır yazar. Aynı anda en çok 40 açık sayfa, bir
  adresten saatte 10. Oturum bellektedir, kim olduğuna dair hiçbir şey yazılmaz.
  "Dolu hâlini gör" ise herkesin gezdiği salt okunur örnek hesaptır (`guest`);
  verisi gerçek 1 saatlik mumlardan iki düz kuralla üretilir, günde bir yenilenir
  (`internal/server/guestsample.go`).
- **Kullanıcılar:** yöneticinin hesap menüsünde; kim ne zaman geldi, ikinci
  haftasında (kayıttan sonraki 7.–13. gün) kim döndü. `activity` tablosunda
  hesap başına yalnız gün durur, 180 gün sonra silinir; hesapsız denemeler
  `guest_visits`'te gün başına bir sayıdır.
- **Hesap yönetimi:** `trader user add | passwd | profile | logout-all | delete |
  list | pending | approve | reject | log`. İlk açılan hesap yöneticidir.
  Komut veritabanını açmaz, çalışan servise veritabanının yanındaki
  `admin.sock` (0600) üzerinden konuşur. Sunucuda `sudo trader user …`.
  İlk açılan hesap, hesaplardan önceki `local` sahipli verileri devralır.
- **Bildirim:** `TRADER_TELEGRAM_TOKEN` ve `TRADER_TELEGRAM_CHAT` ortam
  değişkenleri verilirse her giriş, şifre değişimi ve saatlik başarısız
  deneme özeti Telegram'a gider. Sunucuda `/etc/trader/telegram.env`
  (root, 0600) dosyasından okunur; yoksa servis bildirimsiz çalışır.

## Semboller

Sembol `sağlayıcı:sembol` biçiminde yazılır; öneksiz yazarsan uygun sağlayıcı
otomatik seçilir.

| Sağlayıcı | Kapsam                            | Örnek             |
|-----------|-----------------------------------|-------------------|
| `binance` | Spot kripto                       | `BTCUSDT`, `ETHUSDT` |
| `binancef` | Binance vadeli: altın (her gün spot seviyesine çekilir; [nasıl yapıldığı](https://github.com/ysabanci/gold-at-spot)), gümüş, petrol, doğalgaz, bakır, platin | `binancef:XAUUSDT` (panelde XAUUSD), `binancef:CLUSDT` (USOIL) |
| `hl`      | Hyperliquid: S&P 500 ve Nasdaq 100 | `hl:SP500` (US500), `hl:XYZ100` (NAS100) |
| `yahoo`   | Forex, endeks, hisse, borsa vadelileri | `yahoo:EURUSD=X`, `yahoo:USDTRY=X`, `yahoo:GC=F` (vadeli altın), `yahoo:^GSPC` |

Hepsi anahtarsız, herkese açık uçlar. Yahoo tarayıcı benzeri bir `User-Agent`
istiyor (istemci bunu gönderiyor), ötekiler istemiyor.

Periyotlar: `1m 5m 15m 30m 1h 4h 1d 1w`; Binance spotta `1s` de var. Yahoo'nun
4 saatlik barı yoktur, saatliklerden burada kurulur; geçmişi de sınırlıdır
(1 dakikalık ~7 gün, 5–30 dakikalık ~2 ay, saatlik ~2 yıl): istemci istenen
aralığı bu sınırlara kırpar.
Panel periyot menüsünü sembolün sağlayıcısına göre kurar (`/api/resolve`), böylece
çalışmayacağı baştan belli bir kombinasyon seçtirilmez.

Öneksiz sembollerin hangi sağlayıcıya gideceği tahminle değil, Binance'in gerçek
spot sembol listesiyle belirlenir (açılışta `exchangeInfo` bir kez çekilir).
`USDTRY` bu yüzden Binance'e değil Yahoo'ya gider. Liste çekilemezse son ek
sezgisine düşülür ve durum log'a yazılır.

Bir istek en fazla **7300 gün** ve **200.000 bar** isteyebilir. Sınırı aşan istek
sessizce kırpılmaz, açık bir hatayla reddedilir — kısaltılmış seri döndürmek
ekrana yanlış sayı düşürmenin en sinsi yoludur.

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
- Açığa satış varsayılan kapalı; açıldığında "pozisyonsuz kal" sinyali short olur.
- Sonda açık kalan pozisyon son kapanışa göre **değerlenir**, kapatılmış gibi
  ücret yazılmaz — böylece işlemlerin toplam K/Z'si sermaye eğrisiyle birebir
  tutar (`TestTradePnLMatchesEquityChange` bunu doğruluyor).
- Sermaye sıfıra inerse hesap **kalıcı olarak kapanır**; sonraki fiyat hareketi
  onu diriltemez.
- Yıllıklandırma sabit 365 gün varsaymaz, **serinin gerçek bar yoğunluğunu ölçer**.
  Kripto 7/24 işlem gördüğü için ~365, forex ve hisse ~252 bar/yıl çıkar; sabit
  365 kullanmak FX tarafında oynaklığı ve Sharpe'ı ~%20 şişiriyordu.

Metrikler: toplam getiri, al-tut karşılaştırması, CAGR, maksimum düşüş, Sharpe,
Sortino, yıllık oynaklık, piyasada kalma oranı, kazanma oranı, kâr faktörü,
en iyi/en kötü işlem, ödenen komisyon; stop'lu işlemlerde R beklentisi ve
stop/hedef çıkış sayıları.

### Risk ve çıkışlar (isteğe bağlı)

Hepsi sıfırken simülasyon yukarıdaki gibidir: tüm sermaye sinyal yönünde,
çıkış yalnız sinyal değişince. Bu kip bir sinyalin avantajı olup olmadığını
sorar. Aşağıdakiler bir prop hesabının sorusunu sorar: işlem başına sabit bir
pay riske eden, stop'lu bir hesaba bu sinyal ne yapar?

| Alan | Ne yapar |
|---|---|
| `stopAtr` | Girişten bu kadar ATR uzağa stop. ATR sinyal barının kapanışındaki değerdir; ısınma bitmeden giriş yapılmaz |
| `atrPeriod` | ATR periyodu (Wilder), varsayılan 14 |
| `takeProfitR` | Stop mesafesinin bu katında hedef |
| `riskPct` | Stop çalışırsa sermayenin bu yüzdesi kaybedilecek şekilde boyut; stop ister |
| `maxLeverage` | Risk boyutlamasında pozisyon / sermaye üst sınırı (varsayılan 30) |
| `testPct` | Son bu yüzde bar sınav dönemi olarak ayrı raporlanır (`split.dev`, `split.test`) |

- Stop ve hedef giriş barından itibaren barın aralığına karşı denetlenir.
  Aynı bar ikisine de değerse **stop** sayılır (bar içi sıra bilinemez; kötümser okuma).
- Seviyenin ötesinden açılan bar **açılıştan** dolar: boşluk seviyenin değil, hesabın kaybıdır.
- Stop ya da hedeften sonra aynı sinyal yeniden girmez; strateji fikrini değiştirene kadar beklenir.
- Bir short bar içinde hesabı aşan zarar ederse hesap o barın kapanışında
  sıfırda kapanır; eğri sıfırın altına inmez.
- Sınav dönemi kendi başladığı sermayeden ölçülür. Parametreler yalnız geçmişe
  uyuyorsa fark orada görünür.

## Portföy

Panelde sayfası yoktur, API'den kullanılır: alım ve satımları `/api/trades` ile
eklersin, `/api/portfolio` durumu verir. Maliyet **FIFO** yöntemiyle hesaplanır.
Alımın komisyonu maliyeti yükseltir, satımınki hasılatı düşürür — yani
gerçekleşmiş K/Z komisyondan arındırılmıştır. Açığa satış (elde olmayanı satmak)
desteklenir, pozisyon eksi miktarla görünür.

Güncel fiyat alınamayan sembol maliyetiyle değerlenir ve yanıta uyarı eklenir;
uydurma kâr/zarar gösterilmez.

Toplam getiri yüzdesi, **o güne kadar işe koşulmuş tüm sermayeye** (`deployed`)
göre hesaplanır — yalnız açık pozisyonların maliyetine değil. Aksi hâlde bütün
pozisyonlar kapandığında payda sıfırlanıp kâr dururken getiri %0 görünür.

## API

Giriş, kayıt ve `/api/health` dışında bütün uçlar oturum ister. Sık
kullanılanlar (hepsi `internal/server` içinde):

| Uç | Açıklama |
|---|---|
| `GET /api/meta` | Periyotlar, sağlayıcılar, stratejiler ve parametre şemaları |
| `GET /api/candles?symbol=&interval=&days=` | Mumlar (`start`/`end` de kabul edilir) |
| `GET /api/quote?symbol=` | Son fiyat |
| `POST /api/backtest` | Simülasyon çalıştırır, sonuç + metrik + işlem listesi döner |
| `GET /api/resolve?symbol=` | Sembolün sağlayıcısı ve o sağlayıcının periyotları |
| `GET/POST /api/trades`, `DELETE /api/trades/{id}` | Portföyün alım ve satımları |
| `GET /api/portfolio` | Pozisyonlar, K/Z, dağılım |

```bash
# giriş: oturum çerezi "cerez" dosyasına yazılır
curl -s -c cerez localhost:8711/api/auth/login -H 'Content-Type: application/json' \
  -d '{"login":"sen@ornek.com","password":"…"}'

curl -s -b cerez localhost:8711/api/backtest -H 'Content-Type: application/json' -d '{
  "symbol":"BTCUSDT","interval":"1d","days":730,
  "strategy":"sma_cross","params":{"fast":20,"slow":50},
  "initialCash":10000,"feeBps":10,"slippageBps":5
}'
```

## Veri önbelleği

Önbellek yalnız mumları değil, **hangi pencerelerin indirildiğini** de tutar
(`candle_ranges`). Böylece "sağlayıcıda bu aralıkta veri yok" ile "biz hiç
sormadık" birbirinden ayrılır: serinin ortasında kalan bir boşluk fark edilip
doldurulur, kapalı piyasa günleri ise boşuna tekrar tekrar sorulmaz. Yalnız
oluşmakta olan son bar her seferinde tazelenir.

Ağ kesikse ve önbellekte o pencereye ait veri varsa o sunulur, durum log'a düşer;
başarısız indirme aralığı **kapsanmış olarak işaretlenmez**, yani bir sonraki
istekte yeniden denenir.

## İki dil

Arayüz Türkçe yazılır; İngilizcesi `internal/lang/en/*.txt` sözlüğünden, servis
açılırken bir kez üretilir. Betiklerdeki, sayfalardaki ve sunucunun
cevaplarındaki her Türkçe metnin karşılığı orada iki satırlık bir girdidir:

```
Alarm kur…
Set an alert…

`${n} alarm`
`${n} alert${n === 1 ? "" : "s"}`
```

Her ziyaretçi yalnız bir dili indirir, Türkçe panel olduğu gibi kalır. Metin
eklerken yapılacak tek iş girdisini yazmaktır: karşılığı olmayan metni
`go test ./internal/lang` satırıyla söyler. Aynı sözcük iki yerde iki anlama
geliyorsa (Kapat: *Close*, *Turn off*) girdisi `places.txt`'e o yerin altına
yazılır.

"Evet", "Asya", "Faz 1" gibi saklanan ve karşılaştırılan sözcükler
(`words.txt`) veritabanında hep Türkçedir: İngilizce okuyana çevrilerek gider,
ondan gelince geri çevrilir (`internal/server/language.go`). Dil değiştirmek
böylece hiçbir kaydı ikiye bölmez. `e2e/english.mjs` İngilizce paneli baştan
sona gezer ve ekranda Türkçe bir sözcük kalmışsa söyler.

## Geliştirme

```bash
go test ./...
go test ./... -cover
go vet ./...
gofmt -l .
```

Ağ ile konuşan katmanlar sahte sağlayıcı ve `httptest` ile test edilir; hiçbir
test gerçek borsaya çıkmaz.

Panelin hesap yapan parçalarının kendi testleri var (`web/tests/`): göstergeler,
anahtar seviyeler, ICT, Journal ve deneme istatistikleri, prop limitleri, tema
kontrastları, üst üste binmeyen etiketler. Bir örneği çizim katmanındaki bölge
dolum taraması, yani FVG/order block/breaker'ın "fiyat geri geldi mi" kararı.
Gözle denetlenemeyecek kadar sessiz bir mantık: yanlış olduğunda grafik hangi
seviyelerin hâlâ geçerli olduğu konusunda yanlış bilgi verir, ama hata vermez.
Çalıştırmak `deno` ister (Go tarafı bunu gerektirmez):

```bash
deno run --allow-read web/tests/zonefill_test.js
```

Bütün web testleri: `for f in web/tests/*_test.js; do deno run --allow-read "$f"; done`.
GitHub Actions (`.github/workflows/ci.yml`) her PR'da ve master'a her push'ta
`gofmt`, `go vet`, `go test`, web testlerini ve tarayıcı testlerini çalıştırır.

**Tarayıcı testleri** (`e2e/`): gerçek Chrome'da paneli uçtan uca dener —
demo hesap ve denemeler, Journal, prop firmaları, katmanlar ve ⌘K, sekmeler ve
Pano, TradingView görünümü, dar pencere ve telefon, gezinme, odak modu, alarmlar,
kılavuz, çoklu grafik. `./e2e/run.sh` programı
derler, boş bir veritabanıyla geçici bir sunucu ve test hesabı açar, setleri
sırayla çalıştırır ve temizler; `./e2e/run.sh demo journal` yalnız istenenleri.
Node ve Chrome ister, piyasa için internet istemez: sunucu `-markets synthetic` ile
zamanın sabit bir fonksiyonu olan fiyatlarla, takvimi `e2e/fixtures.mjs`'ten
alarak ve her bağlantıyı reddeden bir proxy arkasında açılır; sonuç o günün
piyasasına ya da sağlayıcıların cevap vermesine bağlı değildir. Proxy'nin
dışında yalnız push servisleri kalır: bildirim testi deneme mesajının FCM
üzerinden tarayıcıya dönüşünü dener.
`E2E_MARKETS=live` gerçek sağlayıcılarla çalıştırır. `E2E_KEEP=1` ekran
görüntülerini ve logları bırakır. `E2E_SHARD=k` yalnız `e2e/shards.txt`'in
k. satırındaki setleri çalıştırır: CI setleri on bir paralel işe böyle böler, her
biri kendi sunucusuyla (sırayla on beş dakikadan uzun sürer). Yeni bir set `run.sh`'in
`ALL` listesine ve `shards.txt`'in bir satırına eklenir.

**Değişiklik notları:** bir PR, kullanıcının gördüğü bir şeyi değiştiriyorsa
CHANGELOG.md'yi değil `changelog.d/` altında kendi dosyasını yazar
(`./changelog.sh new <ad> feature|fix`); böylece paralel PR'lar aynı satırlarda
çakışmaz. `./changelog.sh show` bir sonraki sürümün notlarını gösterir,
`./changelog.sh release 1.17.0 "Başlık"` onları CHANGELOG.md'ye yazar, sürüm
sabitini günceller ve dosyaları siler.

Testler `web/tests/` altında durur, `web/` kökünde değil: `web/embed.go` kökteki
`*.js` dosyalarını binary'ye gömer, oraya konan bir test dosyası panele servis
edilirdi.

Panel `web/` altında, binary'ye gömülür (`web/embed.go`). Mumları
lightweight-charts (`web/lib`) çizer; çizimler, katmanlar ve istatistik
grafikleri kendi canvas kodumuzdur.

Renkler `web/themes.css` içindedir ve elle yazılmaz: 16 temanın paleti
`web/themes/build.mjs` dosyasındadır, `node web/themes/build.mjs` dosyayı yazar.
`web/tests/themes_test.js` her temada yazının zemininde en az 4,5:1 kontrastta
kaldığını ve dosyanın betikle aynı olduğunu denetler. Bir stil kuralı ya da
canvas kodu kendi rengini yazmaz, jetonu okur (`css("--up")`).

## Haklar

© 2026 Yiğit Sabancı. Tüm hakları saklıdır. Kod okunmak ve incelenmek üzere
paylaşılmıştır; yazılı izin olmadan kullanılamaz. Ayrıntısı [LICENSE](LICENSE)
dosyasındadır. Üçüncü taraf bileşenler kendi lisanslarına tabidir.

*All rights reserved. The source is published for reading and review only; see
[LICENSE](LICENSE).*
