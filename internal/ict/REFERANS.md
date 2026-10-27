# ICT referans tanımları (İş 1 karar belgesi)

Amaç: grafikteki ICT yapı taşlarını ICT'nin **kendi anlatımına** bağlamak, mevcut
tanımları silmeden "ICT22" adlı ikinci bir profil eklemek ve İş 2'deki olay
çalışmasından ÖNCE eşikleri sabitlemek.

## Kaynaklar ve güvenilirlik

| Kaynak | Ne | Güven |
|---|---|---|
| ICT 2022 Mentorship YouTube bölüm 2, 3, 4, 5, 6, 7 (sozai.app otomatik dökümü) | ICT'nin kendi sözleri | **Birincil** (otomatik transkript, birkaç kelime bozuk) |
| ICT 2023 "Silver Bullet Time Based Trading Model" (sozai.app dökümü) | ICT'nin kendi sözleri | **Birincil** |
| innercircletrader.net, LuxAlgo, TradingFinder, forum.ictsharks.com notları | Topluluk özetleri | İkincil; yalnız birincil kaynakta olmayan yerde (killzone tablosu, STH/ITH/LTH katmanları) |
| TradingView displacement betikleri (ATR×k gövde) | Sayısal eşik örnekleri | İkincil; ICT sayı vermiyor |

Önemli iki sınır:

1. **2022 mentorluğu endeks vadelileri (NQ/ES) için.** ICT bölüm 5'te: "the ideas of
   trading the Asian range ... they are not applicable to these markets". Forex
   killzone'ları (Londra, NY 07–10, Asya) onun 2016–17 forex anlatımından gelir.
   **Kripto için ICT referansı yok**; BTC/ETH'ye uygulamak bizim genellememiz.
2. **ICT tanımları niteldir, sayı vermez** ("energetic", "big beefy candle").
   Aşağıdaki her sayı bizim seçimimizdir; İş 2'den önce sabitlenir, sonuçlara
   bakıp oynanmaz (en çok önceden yazılı bir varyant).

## Yedi tanım: ICT ne diyor, biz ne yapıyoruz, karar

### 1. Swing (kısa vadeli tepe/dip)

- **ICT (bölüm 2, ~40:00):** "Short-term swing low. We have a candle higher to the
  left ... Then you have the low of this candle, and the next candle's higher low
  than this one. So, you have a swing low formed." → **3 mum**.
- Katmanlar (ikincil, 2016–17): STH = 3 mumluk tepe; ITH = iki yanında daha alçak STH
  olan STH; LTH = iki yanında daha alçak ITH olan ITH.
- **Bizde:** `Options.Swing = 5` (5/5).
- **Karar:** ICT22 profilinde swing = 1/1 (orta mumun tepesi iki komşudan kesin
  büyük). 5/5 eski profil olarak kalır. ITH etiketi likidite ağırlığı için eklenir.

### 2. Likidite (stop havuzları)

- **ICT (bölüm 2):** "Above old highs, buy stops. Below old lows, sell stops." Eşit
  tepeler: "a pool of liquidity engineered with these relative equal highs".
- **ICT (bölüm 3):** havuz "below an old low, some kind, it could be a double
  bottom, it could be a single low ... it's got to be trading under some retail
  idea that would be viewed as support".
- **ICT (bölüm 6):** "we will mark all significant swing highs and lows on the
  15-minute chart"; giriş 1–5 dakikada, havuz 15 dakikada.
- **ICT (Silver Bullet):** hedef/çekim listesi = önceki gün H/L, önceki hafta H/L,
  yeni hafta açılış boşluğu, eski swing'ler, eşit dipler/tepeler, fiyatın
  ötesindeki FVG.
- **Bizde:** grafik periyodundaki her 5/5 swing havuz.
- **Karar:** ICT22'de havuz = (a) PDH/PDL, PWH/PWL; (b) **bir üst periyodun**
  alınmamış 3 mumluk swing'leri (giriş 1–5m → 15m; 15m → 1h; 1h → 4h); (c) EQH/EQL
  (mevcut `EqualATR = 0.1`); (d) seans H/L (Asya, Londra) — yalnız EUR/XAU'da
  "forex" etiketiyle. Grafik periyodunun kendi küçük swing'leri havuz SAYILMAZ
  (onlar MSS'te kırılacak yapı).

### 3. Süpürme / raid

- **ICT (bölüm 6, ~19:00):** "a price delivery of a rally above an old high or
  highs and then quickly shift lower". Aynı barda geri kapanış şartı YOK; raid'in
  geçerliliğini ardından gelen MSS veriyor. Bölüm 6 örneğinde ilk "poke" geçersiz
  sayılıyor (FVG yok, swing kırılmadı), ardından gelen daha yüksek tepe asıl raid.
- **Bizde:** aynı barda ötesine geçip geri kapanış.
- **Karar:** ICT22'de raid = havuz seviyesinin ötesine işlem gören ilk bar (fitil
  yeter); raid ucu = o bardan MSS'e kadarki en uç fiyat. MSS en geç **12 bar**
  içinde gelmezse raid düşer (mevcut `SetupDefaults.Turn = 12` ile aynı). Eski
  "aynı bar" kuralı seçenek olarak kalır.

### 4. MSS (market structure shift)

- **ICT (bölüm 3):** "this short-term high here right before this low formed, when
  this high is taken out ... that's significant only, only if this run down here
  has traded into sell stops." → kırılan swing = raid'e giden bacağın **başladığı**
  kısa vadeli swing; MSS ancak raid'den sonra anlamlı.
- **ICT (bölüm 6, ~19:20):** "preferably close below that ... if we just go through
  this low a little bit like a wick and come back up, that to me is not all that
  convincing" → **kapanışla** kırılım.
- **Bizde:** son swing'in ötesinde kapanış; raid ve displacement şartı yok.
- **Karar:** ICT22 MSS = raid'den sonra, raid'den önceki son karşı STH/STL'nin
  (3 mumluk) ötesinde **kapanış** + bacakta displacement (madde 5). Displacement'sız
  kırılım "BOS/zayıf" olarak çizilir, formasyona girmez.

### 5. Displacement ve FVG

- **ICT (bölüm 6, ~21:30):** "if it's energetic, a lot of movement, a big beefy
  bearish candle that closes low below this level ... start watching to see if it
  creates a fair value gap in between this low and this candle's high ... if there
  is no fair value gap in here, guess what, you don't have a trade."
- **ICT (bölüm 6):** FVG = 3 mum; ayı FVG'de üst kenar = 1. mumun dibi, alt kenar =
  3. mumun tepesi. Aranacağı yer: "between the displacement high and the
  displacement low".
- **Giriş (bölüm 6, ~17:20):** "the easiest entry would be trading just above
  candle number three's high ... put a limit order right there" → **FVG'nin yakın
  kenarı**. Stop: "above the high of candle number two or ... candle number one
  which creates a swing high".
- **Bizde:** her boşluk ≥ 0,1 ATR; displacement yalnız bir bayrak
  (`DisplaceATR = 1.0` gövde); giriş CE (%50).
- **Karar:** ICT22'de FVG yalnız raid ucu ile MSS kapanışı arasındaki bacakta
  oluşan boşluk; ≥ 0,1 ATR gürültü tabanı korunur. Displacement = bu bacakta
  gövdesi ≥ **1,0 × ATR(14)** olan en az bir mum + FVG var. Önceden yazılı varyant:
  1,5 × ATR. Giriş: **yakın kenar** (ICT bölüm 6) birincil, CE varyant. Stop: raid
  ucu (+ mevcut tampon).

### 6. Killzone (New York yerel saati, yaz saatine uyar)

| Pencere | Saat | Kaynak |
|---|---|---|
| Londra açılış | 02:00–05:00 | ikincil, tutarlı |
| NY açılış (forex) | 07:00–10:00 | ikincil (2016–17 forex) |
| NY AM (endeks) | 08:30–11:00 | ikincil; ICT bölüm 6: "we start looking for our setup at 8:30" |
| Silver Bullet | 03–04, 10–11, 14–15 | **birincil** (2023 Silver Bullet) |
| NY öğle (uzak dur) | 12:00–13:00 | ikincil (bölüm 5 forum notu) |
| NY PM | 13:30–16:00 | ikincil (bölüm 5 forum notu: "starts ... at 1:30 pm") |
| Asya | 20:00–00:00 (kaynaklar 19–22 ile 20–00 arasında değişiyor) | ikincil, tutarsız |

- **Bizde:** NY AM 09:30–11:00 (TFO, `journal.SessionAt` tablosu).
- **Karar:** ICT22'de EUR/XAU = forex saatleri (Londra 02–05, NY 07–10); BTC/ETH
  için ICT referansı olmadığından aynı forex saatleri varsayılan. İş 2 zaten saat
  profili ölçeceği için kripto saati veriden okunur, sonradan seçilmez. TFO
  09:30–11:00 eski profil olarak kalır. `journal.Sessions` tablosu DEĞİŞMEZ;
  killzone ayrı bir tablo olur (günlük ve anahtar seviyeler etkilenmesin).

### 7. Premium / discount (dealing range)

- **ICT (bölüm 2, ~41:00):** "This here is your range. This is the low of the day,
  and this is the high of the day, thus far ... anything above that 50 level ... is
  a premium market ... If you're ever going short, you want to look at the previous
  range. Where are you at inside that range?" → **günün o ana kadarki aralığı**.
- **ICT (bölüm 4 ve 6):** "we have this price run from this low to this high.
  That's our range ... get your equilibrium" → hedef için **bacak aralığı**
  (displacement aralığı), hedef = EQ altı ya da eski dip/dengesizlik.
- **Bizde:** formasyon süzgecinde dünkü aralığın yarısı.
- **Karar:** ICT22'de giriş süzgeci = NY 00:00'dan beri günün aralığı; satış
  premium yarıda, alış discount yarıda. Bacak aralığının EQ'su hedef adayı olarak
  eklenir. "Dünkü aralık" ve "swing'den swing'e" seçenek olarak kalır. (Önceki
  notumuzdaki "ICT = swing'den swing'e" kısmen yanlıştı; 2022 anlatımında ICT
  ikisini kullanıyor.)

## ICT22 formasyonu (sıra)

1. Havuz (madde 2) alınır → raid (3)
2. 12 bar içinde raid'den önceki karşı STH/STL kapanışla kırılır, bacakta
   displacement var → MSS (4)
3. Bacakta FVG yoksa formasyon yok (5)
4. Giriş FVG yakın kenarına limit; stop raid ucunun ötesi; hedef karşı havuz
5. Süzgeçler: killzone (6), günün aralığında doğru yarı (7)

## İş 2'ye etkisi

- Eşikler bu belgede sabit: swing 1/1, raid penceresi 12 bar, displacement gövdesi
  1,0 ATR (varyant 1,5), FVG tabanı 0,1 ATR, giriş yakın kenar (varyant CE).
- Olay çalışması her taşı iki profilde ölçer (eski / ICT22); yalnız 2020–2023
  verisi, 2024–2026 kilitli.
- Grafikte eski profil varsayılan kalır; ICT22 profili ölçüm sonucu gelene kadar
  "deneysel" etiketiyle seçilebilir.

## Kör test ön kaydı (2026-10-27, sonuçlar görülmeden yazıldı)

Kullanıcının isteği: açık soruları en az 100'er kör işlemle sınayıp karara
bağlamak. Aşağıdakiler kod ve sonuç görülmeden sabitlendi; sonradan
değiştirilirse bu belgede gerekçesiyle yazılır.

**Veri ve dönem.** 5 dakikalık bar; BTC, ETH, PAXG (XAU yerine), EURUSDT.
Geliştirme dönemi: Known zamanı 2020-01-01 – 2023-12-31 olan işlemler; seri
2024-01-03'te kesilir. **2024 ve sonrası KİLİTLİ**: yalnız K4'e kalan tek aday
için bir kez açılır.

**Kör okuma.** ICT22 dedektörü seriyi bar bar okur ve her kararı yalnız o
kapanışa kadarki barlarla verir. Kesilen serinin tam seriyle aynı formasyonları
verdiği birim testiyle kanıtlanır. Rastgele 100 örnek yerine dönemdeki
**bütün** sinyaller alınır (her biri kör); varlık başına 100'ün altında kalan
varyant "düşük güç" diye işaretlenir.

**İşlem kuralları** (eski A ile aynı, karşılaştırma yalnız tanımları ölçsün):
emir 12 bar bekler, işlem en çok 96 bar tutulur, stop raid ucu + 0,1 ATR, hedef
en yakın alınmamış karşı havuz, R < 2 ise formasyon yok, aynı barda belirsizlikte
kötü olan varsayılır.

**Maliyet** (gidiş-dönüş, fiyatın yüzdesi, R'ye çevrilir): BTC/ETH %0,07,
PAXG/EUR %0,02.

**Kontrol grubu.** Her formasyon için 5 sahte işlem: aynı varlık, dönem içinden
rastgele başka bir gün aynı saat, aynı yön, giriş/stop/hedef aynı uzaklıkta
(ATR biriminde), aynı takip kuralları.

**Sorular** (çekirdek = yakın kenar giriş, displacement 1,0, süzgeç yok):

| | Soru | Varyantlar |
|---|---|---|
| S1 | Giriş | yakın kenar / CE |
| S2 | Displacement eşiği | 1,0 / 1,5 ATR |
| S3 | Killzone | yok / forex (Londra 02–05, NY 07–10) / eski TFO tablosu |
| S4 | Premium/discount | yok / günün aralığında doğru yarı |
| S5 | Tam ICT22 | yakın kenar + 1,0 + forex KZ + PD |
| — | Taban | eski model A (süzgeçsiz), aynı dönem |

**Karar kuralları.**

- **K1** (bir soruda varyant seçimi): dört varlık birlikte maliyetli ortalama
  R farkı en az 1 standart hata VE dört varlığın en az üçünde aynı yönde ise o
  varyant seçilir. Değilse "fark yok" sayılır ve ICT referans seçeneği kalır
  (yakın kenar, 1,0, forex KZ, PD açık).
- **K2** ("bilgi taşıyor" demek için hepsi): maliyetli ortalama R > 0 ve
  t ≥ 2; kontrol grubundan farkın t'si ≥ 2; dört varlığın en az üçünde artı;
  tek bir yıl toplam kârın yarısını geçmiyor; en büyük 5 kazanç çıkarılınca hâlâ
  artı.
- **K3**: K2'yi geçen yoksa ICT22 grafikte "deneysel" kalır, kilitli dönem
  açılmaz.
- **K4**: K2'yi geçen tek aday kilitli 2024–2026'da bir kez sınanır; orada
  maliyetli ortalama R > 0 değilse reddedilir.

## Kör test sonucu (2026-10-27)

`ICT22BLIND=… ICT22BLIND_OLD=1 go test ./internal/ict -run TestICT22Blind -v`
(bd939e3). 4 varlık, 2020–2023, her işlem kör; maliyetli ortalama R.

| Varyant | İşlem | Brüt R | Maliyetli R | t | Kontrol | Kontrol farkı t |
|---|---|---|---|---|---|---|
| Çekirdek (yakın kenar, disp 1,0) | 2800 | +0,052 | −0,237 | −6,7 | −0,338 | +2,6 |
| S1 CE | 3847 | +0,022 | −0,300 | −9,5 | −0,366 | +1,9 |
| S2 disp 1,5 | 1254 | +0,090 | −0,225 | −3,8 | −0,381 | +2,4 |
| S3 forex KZ | 835 | +0,113 | −0,177 | −2,6 | −0,309 | +1,8 |
| S3 eski KZ | 1304 | +0,013 | −0,273 | −5,5 | −0,293 | +0,4 |
| S4 PD | 1930 | +0,061 | −0,220 | −5,1 | −0,304 | +1,8 |
| S5 tam | 638 | +0,099 | −0,193 | −2,4 | −0,354 | +1,8 |
| Taban eski A | 1797 | +0,033 | −0,216 | −4,8 | −0,330 | +2,3 |

Varlık başına en az 100 işlem; tek istisna S5'te PAXG (95, düşük güç).

**K1:** CE çekirdekten kötü (−0,063R, 1 SH 0,048, 4 varlığın 0'ında iyi) →
**giriş yakın kenar**. Displacement 1,5, forex KZ, eski KZ, PD ve tam ICT22'de
fark 1 standart hatanın altında → ICT referans seçenekleri kalır (1,0, forex
KZ, PD). ICT22 çekirdeği eski A'dan ayırt edilemiyor (+0,021R eski lehine,
1 SH 0,058).

**K2:** hiçbir varyant geçmedi; hiçbir varlıkta maliyetli ortalama artı değil.
**K3** uygulanır: ICT22 grafikte "deneysel" kalır, 2024–2026 açılmadı.

**Okuma.** Formasyonlar aynı geometrideki rastgele işlemlerden yaklaşık 0,1R
iyi (çekirdek t 2,6; en güçlü EURUSDT). Yani tanımlar bir miktar bilgi taşıyor,
ama brüt kenar 0 ile +0,1R arasında. 5 dakikalıkta stop çok dar olduğu için
maliyet işlem başına 0,15–0,35R tutuyor ve kenarı aşıyor. Yıllar 2020'den
2023'e kötüleşiyor (2023'te volatilite düştü, stoplar daraldı, maliyetin R'deki
payı büyüdü).

**Not.** Doğrulama sırasında bir döküm testi yanlış dosya deseniyle 2025
verisinden iki formasyonun yapısını gösterdi (sonuç/R/istatistik değil);
karar kurallarına etkisi yok.

**Sonraki adım önerisi** (yeni ön kayıt ister): aynı tanımlar 15m/1h'de; stop
en az 4 × maliyet olan işlemler (iş 3'teki H1).

## Hacim profili kör testi — ön kayıt (2026-10-27, sonuçlar görülmeden)

Kullanıcının isteği: girişten önceki hacim profiline bakmak ICT22 ile
birleşir mi; 15m ile birlikte, BTC ve ETH yeterli.

**Varlık ve periyot.** BTC, ETH (hacmin anlamlı olduğu iki varlık; PAXG ve
EURUSDT'de bar başına hacim 2 bin ve 68 bin $, profil anlamsız). 5m ve 15m;
15m barlar 5m'den türetilir. Dönem, maliyet, kontrol grubu ve işlem
kuralları önceki ön kayıttaki gibi; 2024+ kilitli.

**ICT22 15m'de.** Üst periyot havuzları 1 saatlik 3 mumluk swing'ler (5m'de
15m). Turn 12, GapAfter 2, emir 12 bar, tutma 96 bar: aynı bar sayıları.

**Profil.** Önceki New York gününün 5m barlarından (gün NY gece yarısında
kapanır; o andan sonra bilinir). Kova genişliği günün ilk açılışının
%0,05'i; her barın hacmi düşük–yüksek arasındaki kovalara eşit yayılır. POC =
en çok hacimli kova(nın ortası). Değer alanı POC'tan başlar, iki yandaki
komşulardan hacmi büyük olan eklenerek toplamın %70'ine varınca durur; VAH /
VAL onun üst / alt sınırı.

**Varyantlar** (çekirdek = ICT22 yakın kenar + displacement 1,0, havuz hedefi
R ≥ 2; her biri kendi periyodunun çekirdeğiyle kıyaslanır):

| | Soru | Kural |
|---|---|---|
| S0 | Periyot | 15m çekirdek ile 5m çekirdek |
| S6 | Değer PD | alış girişi önceki gün POC'unun altında, satış üstünde |
| S7 | Açık artırma raid'i | satışta raid ucu önceki gün VAH'ın üstünde, alışta VAL'ın altında |
| S8 | Hacimli displacement | bacakta (uçtan MSS'e) hacmi, uçtan önceki 20 barın ortancasının en az 2 katı olan bir bar; gövde/ATR şartının YERİNE |
| S9 | POC hedefi | hedef önceki gün POC'u (girişin doğru yanında olmalı), R ≥ 2 |
| S10 | Birleşik | S6 + S7 + S8 (havuz hedefi) |

**Karar kuralları** (iki varlığa uyarlandı):

- **K1:** periyot içinde çekirdeğe karşı birleşik maliyetli ortalama R farkı en
  az 1 standart hata VE iki varlıkta aynı yönde → varyant (ya da çekirdek)
  daha iyi; değilse fark yok.
- **K2:** maliyetli ortalama > 0 ve t ≥ 2; kontrolü t ≥ 2 ile yener; iki
  varlıkta da artı; tek yıl toplam kârın yarısını geçmez; en büyük 5 kazanç
  çıkınca hâlâ artı.
- **K3 / K4** önceki gibi: K2'yi geçen yoksa kilit açılmaz; geçen tek aday
  2024–2026'da bir kez sınanır.

## Hacim profili kör testi — sonuç (2026-10-27)

`ICT22VP=… go test ./internal/ict -run TestICT22VP -v` (3a05604 + loadLab
hacim düzeltmesi: okuyucu hacim alanını atlıyordu, ilk koşuda hacim sıfır
geldi; kural değişmedi). BTC + ETH birlikte, maliyetli ortalama R.

| Periyot · varyant | İşlem | Brüt | Maliyetli | Kontrol | Çekirdeğe fark (1 SH) | K1 |
|---|---|---|---|---|---|---|
| 5m çekirdek | 1743 | −0,001 | −0,305 | −0,297 | — | — |
| 5m S6 değer PD | 968 | −0,004 | −0,293 | −0,288 | +0,012 (0,071) | fark yok |
| 5m S7 VA dışı raid | 669 | +0,066 | −0,148 | −0,342 | +0,157 (0,081) | **varyant iyi** |
| 5m S8 hacimli disp | 1281 | −0,056 | −0,309 | −0,286 | −0,004 (0,066) | fark yok |
| 5m S9 POC hedefi | 2881 | −0,000 | −0,210 | −0,239 | +0,095 (0,057) | **varyant iyi** |
| 5m S10 S6+S7+S8 | 531 | +0,065 | −0,123 | −0,299 | +0,182 (0,088) | **varyant iyi** |
| 15m çekirdek | 488 | −0,088 | −0,195 | −0,155 | S0: +0,110 (0,084), 1/2 | fark yok |
| 15m S6 değer PD | 315 | −0,092 | −0,184 | −0,079 | +0,011 (0,113) | fark yok |
| 15m S7 VA dışı raid | 276 | −0,139 | −0,227 | −0,099 | −0,032 (0,115) | fark yok |
| 15m S8 hacimli disp | 413 | −0,078 | −0,182 | −0,130 | +0,012 (0,107) | fark yok |
| 15m S9 POC hedefi | 440 | +0,079 | −0,005 | −0,133 | +0,190 (0,108) | **varyant iyi** |
| 15m S10 S6+S7+S8 | 234 | −0,182 | −0,265 | −0,173 | −0,071 (0,121) | fark yok |

**K2:** hiçbiri geçmedi; **K3:** kilit açılmadı. En yakını 15m S9 (ETH +0,044,
BTC −0,066, birlikte −0,005R, t −0,06; kontrolden +0,13R, t 1,4).

**Okuma.**
- Önceki gün POC'unu hedef almak (S9) iki periyotta ve iki varlıkta da
  çekirdekten iyi: tek tutarlı bulgu. İsabet %27–28'den %32'ye çıkıyor.
- "Değer alanı dışında raid" (S7) 5m'de iyi, 15m'de değil; tutarlı değil.
- Değer PD (S6) ve hacimli displacement (S8) hiçbir şey eklemiyor.
- 15m'de maliyetin payı 5m'nin üçte biri (BTC brüt−net farkı 0,12R ↔ 0,34R),
  ama 15m'de brüt kenar da yok (ETH −0,17R).
- K1 1 standart hata ile verildi; kazananlar 1,7–2,1 SH. 11 karşılaştırmada
  bu düzey şansla da çıkabilir: aday, kanıt değil.

**Sonraki adım önerisi** (yeni ön kayıt): 15m ICT22 + POC hedefi (S9) yalnız
bu kuralla, yeni ve bağımsız kripto varlıklarda (SOL, BNB, XRP, ADA, DOGE)
2020–2023'te tekrar. Orada da artıysa kilitli 2024–2026 açılır.

## İsabet artırma kör testi — ön kayıt (2026-10-27, sonuçlar görülmeden)

Kullanıcının isteği: isabeti artıracak iyileştirme. İsabet tek başına
yanıltır (hedef yakınlaştıkça artar ama beklenti düşebilir), bu yüzden her
varyant **isabet ve maliyetli ortalama R birlikte** okunur.

**Taban.** ICT22 çekirdek (yakın kenar, displacement 1,0) + önceki NY günü
POC'u hedef, R ≥ 2 (önceki testin S9'u). BTC + ETH; 15m (ana) ve 5m. Dönem,
maliyet, kontrol grubu, takip kuralları önceki gibi; 2024+ kilitli. Taban
aynı veride seçildiği için buradaki her sonuç ADAYDIR; doğrulama yeni
varlıklarda ya da kilitli dönemde yapılır.

| | Varyant | Kural |
|---|---|---|
| W1 | Günlük yön | NY günlük mumlarından (5m'den kurulur) 3'lü swing kırılımlarıyla trend (TrendAt); yalnız Known anındaki günlük trend yönünde işlem |
| W2 | Önemli likidite | raid PDH/PDL ya da PWH/PWL aldı (yalnız üst periyot swing'i değil) |
| W3 | SMT | satışta: diğer varlık raid barı ve önceki 2 barda, kendi önceki 24 barının en yükseğini AŞMADI (alışta en düşüğünün altına inmedi) |
| W4 | Onaylı giriş | Known'dan sonra 12 bar içinde FVG'ye değip FVG'nin dışında, işlem yönünde kapanan ilk bar; giriş o kapanışta, stop/hedef aynı, R ≥ 1 |
| W5 | Başa baş stop | fiyat +1R'ye varınca stop girişe taşınır (aynı barda belirsizlikte kötü olan) |
| W6 | Geniş stop | stop tamponu 0,1 yerine 0,5 ATR |
| W7 | W1 + W2 | ICT'nin özü: günlük yön + önemli likidite |

**Karar.** "İsabeti artıran iyileştirme": isabet tabandan en az 3 puan yüksek
VE K1'e göre maliyetli ortalama R tabandan kötü değil (fark −1 SH'den büyük).
"Gerçek iyileştirme": K1'e göre ortalama R'de de iyi (≥ 1 SH, iki varlıkta
aynı yön). K2 önceki gibi (iki varlıkta artı dahil); geçen olursa yeni
varlıklarda tekrar ön kaydıyla doğrulanır.

## İsabet artırma kör testi — sonuç (2026-10-27)

`ICT22WIN=… go test ./internal/ict -run TestICT22Win -v` (af7386b). BTC + ETH
birlikte; taban = ICT22 + POC hedefi.

| Periyot · varyant | İşlem | İsabet | Maliyetli R | Tabana göre isabet / R (1 SH) | Karar |
|---|---|---|---|---|---|
| 15m taban | 440 | %32,3 | −0,005 | — | — |
| 15m W1 günlük yön | 192 | %32,3 | +0,047 | +0,0 / +0,052 (0,148) | değil |
| 15m W2 önemli likidite | 162 | **%37,0** | +0,060 | **+4,8** / +0,065 (0,147) | isabet ↑, R bozulmuyor |
| 15m W3 SMT | 191 | %33,0 | +0,114 (iki varlıkta artı) | +0,7 / +0,118 (0,155) | değil (R farkı < 1 SH) |
| 15m W4 onaylı giriş | 354 | **%36,4** | +0,005 | **+4,2** / +0,009 (0,114) | isabet ↑, R bozulmuyor |
| 15m W5 başa baş stop | 440 | %18,2 | −0,112 | −14,1 / −0,107 | değil |
| 15m W6 geniş stop | 359 | %33,7 | −0,021 | +1,4 / −0,017 | değil |
| 15m W7 W1+W2 | 65 | %33,8 | +0,112 | +1,6 / +0,117 (0,221) | değil (düşük güç) |
| 5m taban | 2881 | %27,4 | −0,210 | — | — |
| 5m W2 önemli likidite | 280 | %32,1 | −0,208 | +4,8 / +0,002 | isabet ↑, R bozulmuyor |
| 5m W4 onaylı giriş | 2262 | %31,3 | −0,147 | +3,9 / **+0,063 (0,053)**, 2/2 | **gerçek iyileştirme** |
| 5m diğerleri (W1, W3, W5, W6, W7) | | | | ≤ +1,7 ya da düşüş | değil |

**K2:** hiçbiri geçmedi; kilit kapalı.

**Okuma.**
- İsabeti gerçekten artıran iki kural: **önemli likidite** (yalnız
  PDH/PDL/PWH/PWL raid'i, iki periyotta da +4,8 puan) ve **onaylı giriş**
  (FVG'ye değip dışında kapanınca gir, +4 puan; 5m'de beklentiyi de artırıyor).
- Başa baş stop isabeti ve beklentiyi düşürüyor: 1R'ye gidip girişe dönen
  işlemlerin çoğu sonra hedefe gidiyordu.
- Günlük yön tek başına isabeti değiştirmiyor.
- 15m SMT, iki varlıkta da artı olan tek varyant (+0,10 / +0,13R), ama 191
  işlemle istatistiksel olarak ayırt edilemiyor.
- 14 karşılaştırma yapıldı; bu kazançlar aday, kanıt değil.

**Sonraki adım önerisi** (yeni ön kayıt, tek birleşik kural): 15m ICT22 + POC
hedefi + önemli likidite + onaylı giriş (+ SMT ayrı satır), yeni kriptolarda
(SOL, BNB, XRP, ADA, DOGE) 2020–2023.

## Kural kitabı — ön kayıt (2026-10-27, sonuçlar görülmeden)

Amaç (kullanıcı): önemli seviyelerin ve formasyonların kurallarını belirlemek.
Bir işlem modelinin kârı değil, her ICT kavramının kendisi ölçülür: fiyat
ona rastgeleden farklı davranıyor mu? Ortak çerçeve: BTC, ETH, PAXG,
EURUSDT; 15m ve 1h (5m'den türetilir); 2020–2023; ATR(14) o periyodun;
her nesne yalnız bilindiği andan sonra okunur (kör); 2024+ kilitli.

### Aşama 1 — seviyeler

**Seviye türleri** (her biri bilindiği barda doğar):

| Kod | Tanım |
|---|---|
| PDH/PDL | önceki NY gününün tepe/dibi (NY gece yarısında) |
| PWH/PWL | önceki ISO haftanın (NY) tepe/dibi |
| ASYA H/L | 20:00–00:00 NY aralığının tepe/dibi (gece yarısında) |
| LONDRA H/L | 02:00–05:00 NY aralığının tepe/dibi (05:00'te) |
| STH/STL | 3 mumluk swing tepe/dip (onaylandığı barda) |
| ITH/ITL | iki yanında daha alçak STH olan STH (sağdaki onaylanınca); dip için tersi |
| EQH/EQL | yeni STH, alınmamış önceki bir STH'ye 0,1 ATR yakın: fiyat ikisinin uç değeri |
| MOPEN | NY gece yarısı açılışı |
| FVG | 3 mumluk boşluk ≥ 0,1 ATR (bölge); FVG-D: orta mum gövdesi ≥ 1 ATR |
| CE | FVG'nin %50 çizgisi |
| IFVG | kapanışla delinmiş FVG, ters işlevli bölge (delindiği barda) |

**Kurma.** Seviye, fiyat ondan en az 0,5 ATR uzakta kapanınca kurulur; o
taraf seviyenin rolünü belirler (altındaysa direnç, üstündeyse destek).
Bölgeler (FVG, IFVG) doğuşta kurulu sayılır.

**Ölçümler.**
- **Çekim:** kurulduktan sonra 96 bar içinde fiyat seviyeye değiyor mu?
- **Tepki:** değdiği bardan sonra 48 bar içinde fiyat seviyeden 1 ATR geri
  dönüyor mu (dönüş), yoksa 1 ATR öteye geçiyor mu (kırılım)? Değme barında
  yalnız kırılım sayılır, aynı barda ikisi birden olursa kırılım sayılır.
  Tepki oranı = dönüş / (dönüş + kırılım). Bölgede dönüş yakın kenardan,
  kırılım uzak kenardan ölçülür.
- **Kontrol:** her seviye için 5 sahte seviye: rastgele başka bir gün aynı
  saatte, doğduğu andaki kapanışa aynı uzaklıkta (ATR birimiyle; bölgede aynı
  genişlikte). Aynı kurma ve ölçüm kuralları uygulanır.

**Hüküm** (her tür × periyot × ölçüm için; dört varlık birlikte):
- fark (gerçek − kontrol) ≥ 3 puan, iki oran z-testi z ≥ 3 ve dört varlığın
  en az üçünde aynı yönde → **önemli**;
- 2 ≤ z < 3 → **olası**;
- değilse → **önemsiz** (bu periyotta).

Yaklaşık 50 karşılaştırma yapıldığı için z ≥ 2 tek başına yetmez; z ≥ 3
istenir.

### Aşama 2 — yapı ve formasyonlar

Olay bittiği barın kapanışında bilinir ve bir yön söyler. Ölçüm: o
kapanıştan sonra 48 bar içinde fiyat söylenen yönde 1 ATR mi gidiyor, yoksa
ters yönde 1 ATR mi (aynı barda ikisi birden olursa ters sayılır)? Kontrol:
rastgele başka gün aynı saat, aynı yön, ×5. Hüküm aşama 1'deki gibi.

| Olay | Söylediği yön |
|---|---|
| Süpürme (aynı barda geri kapanış) — PDH/PDL, PWH/PWL, Asya, Londra, EQH/EQL, STH/STL ayrı ayrı | ters yön |
| Raid (fitil) + 12 bar içinde MSS (ICT22) | MSS yönü |
| BOS (trend yönünde 3 mumluk swing kapanış kırılımı) | kırılım yönü |
| MSS (trende karşı kırılım, raid şartsız) | kırılım yönü |
| Displacement mumu (gövde ≥ 1 ve ≥ 1,5 ATR) | mum yönü |
| CISD (mevcut FindCISD) | CISD yönü |
| CRT (mevcut FindCRT, 1h/4h) | CRT yönü |
| SMT (BTC–ETH, W3 tanımı; yalnız kripto) | ters yön |
| ICT22 formasyonu (çekirdek) | formasyon yönü |

Order block, breaker, OTE ve NWOG kodda yok. Tanımları ICT kaynağından
çıkarılıp ayrı ön kayıtla ölçülür.

## Kural kitabı aşama 1 — sonuç: seviyeler (2026-10-27)

`ICTBOOK=… go test ./internal/ict -run TestBookLevels -v` (2ee3331 + sınıf
dökümü). Tepki = değince 1 ATR dönüş / (dönüş + 1 ATR kırılım); kontrol aynı
uzaklıktaki rastgele seviye.

**Ön kayıtlı hüküm** (dört varlık birlikte, 4'ün ≥3'ünde aynı yön, z ≥ 3):
yalnız 15m EQH/EQL çekimi "önemli" çıktı. O da PAXG/EUR'dan geliyor; kriptoda
fark 0. Diğer her şey "olası" ya da "önemsiz", çünkü **kripto ile PAXG/EUR ters
yönde** davranıyor ve dört varlığı birlikte okumak bu farkı siliyor.

**Keşif** (ön kayıtta yok): varlık sınıfına göre tepki farkı, puan (z).

| Seviye | Kripto 15m | Kripto 1h | PAXG+EUR 15m | PAXG+EUR 1h |
|---|---|---|---|---|
| PDH / PDL | −10,9 (−7,5) / −10,5 (−6,6) | −5,7 / −5,6 | +11,0 / +10,3 | +5,7 / +5,5 |
| PWH / PWL | −8,4 / −15,6 (n<100) | −4,3 / −11,5 (n<200) | +15,5 / +13,6 | +7,0 / +1,5 |
| Asya H / L | −6,2 / −5,7 | −2,1 / −2,2 | +10,8 / +10,3 | +4,0 / +5,2 |
| Londra H / L | −3,2 / −5,4 | −3,2 / −0,6 | +10,9 / +9,6 | +3,5 / +5,9 |
| STH / STL | −2,1 / −3,3 | −2,7 / −2,6 | +9,1 / +10,1 | +5,6 / +6,7 |
| ITH / ITL | −6,0 / −7,6 | −7,3 / −7,2 | +11,4 / +11,4 | +5,7 / +5,4 |
| EQH / EQL | −5,1 / −7,4 | −6,4 / −5,7 | +14,3 / +14,9 | +9,2 / +11,2 |
| Midnight open | −0,2 | +2,1 | +5,6 | +1,2 |
| FVG / FVG-D | +1,8 (+6,4) / +0,5 | +1,1 / +0,3 | −3,9 / −5,1 | −3,8 / −6,3 |
| CE | +3,4 (+11,7) | +3,2 (+5,0) | −5,2 | −6,7 |
| IFVG | +0,2 | +0,2 | −4,8 | −6,9 |

Çekim (96 barda değme) kriptoda hiçbir seviyede kontrolden farklı değil
(±1 puan). PAXG/EUR'da her seviye +2…+6 puan.

**Okuma (kripto).**
- Likidite seviyeleri **kırılma** seviyeleridir. Değildiğinde rastgele
  seviyeden 5–11 puan daha sık 1 ATR öteye gidiliyor. En güçlüsü PDH/PDL
  (dönüş %33–35, kontrol %43–45), sonra ITH/ITL ve EQH/EQL. Bu, ICT'nin
  "likidite alınır" iddiasıyla uyumlu; "seviyeden dönülür" okumasıyla değil.
- FVG'ler kriptoda zayıf destek/direnç: kenardan +1–2 puan; **CE (%50) daha
  belirgin, +3 puan** (z 5–12). FVG-D ve IFVG'nin ek bilgisi yok.
- Midnight open nötr.
- "Çekim" (fiyatın likiditeye gitmesi) rastgeleden ayırt edilemiyor.

**Okuma (PAXG/EUR).** Her seviye tutuyor, FVG tutmuyor. Bu iki Binance çifti
çok sığ (PAXG bar başına ~2 bin $). Kontrol seviyelerinde bile dönüş oranı
%50'nin üstünde, yani fiyat gürültüde gidip geliyor. Bulgu gerçek altın ve
EUR/USD için **geçerli sayılmaz**; gerçek XAUUSD/EURUSD verisiyle (ör.
Dukascopy) yeniden ölçülmeli.

## Kural kitabı aşama 2 — sonuç: yapı ve formasyonlar (2026-10-27)

`ICTBOOK=… go test ./internal/ict -run TestBookEvents -v` (d2cc1f3). Oran =
olaydan sonra söylenen yöne 1 ATR, ters yöne 1 ATR'den önce; kontrol
rastgele an, aynı yön (beklenen ~%49).

| Olay | Kripto 15m | Kripto 1h | PAXG+EUR 15m | Ön kayıtlı hüküm (4 varlık) 15m / 1h |
|---|---|---|---|---|
| Süpürme PDH/PDL | %49,5 (49,5) | 46,8 (49,1) | 47,7 (49,3) | önemsiz / önemsiz |
| Süpürme PWH/PWL | 47,1 (48,0) | 43,8 (49,8) | 49,4 (46,5) | önemsiz / önemsiz |
| Süpürme Asya / Londra | 48,6 / 48,2 | 48,3 / 47,2 | 47,3 / 46,7 | önemsiz–olası |
| Süpürme EQH/EQL | 47,7 (49,8) | 46,3 (48,3) | 48,5 | olası / önemsiz |
| Süpürme STH/STL | 48,4 (49,4) | 48,4 (49,0) | 48,3 | olası / önemsiz |
| Raid + MSS | 49,5 (49,5) | 49,4 (49,1) | **35,0** (49,4) | TERS / TERS |
| ICT22 formasyonu | 47,6 (50,1) | 46,7 (50,6) | 44,0 | olası / önemsiz |
| BOS | 47,3 (49,3) z −5 | 46,5 (49,3) z −3,6 | **38,7** | TERS / TERS |
| MSS (raid şartsız) | 48,3 (49,5) | 47,7 (49,0) | **36,3** | TERS / TERS |
| Displacement ≥1 ATR | **50,3** (49,3) z +3,0 | **50,7** (49,1) z +2,4 | 36,6 | olası / olası |
| Displacement ≥1,5 ATR | **51,6** (49,5) z +3,4 | **53,2** (49,5) z +3,2 | 36,5 | olası / önemsiz |
| CISD | 51,4 (49,4) z +2,6 | 49,8 (49,2) | 33,9 | olası / olası |
| CRT | 49,2 (49,3) | 49,2 (48,8) | 45,0 | olası / önemsiz |
| SMT (BTC–ETH) | 50,1 (49,3) | 50,1 (48,7) | — | önemsiz / önemsiz |

**Okuma (kripto).**
- Süpürme, raid+MSS, ICT22, CRT, SMT tek başına **yön söylemiyor**: kontrolden
  farkları 0–3 puan, çoğu anlamsız. Süpürmeden sonra dönüş beklentisi
  ölçülmüyor; aşama 1 ile tutarlı (seviyeler kırılmaya meyilli, geri
  kapanırsa sonrası yazı-tura).
- BOS ve MSS'ten sonra hafif **ters** hareket (−1…−3 puan): 3 mumluk
  swing kırılımı devam değil, küçük bir geri dönüş habercisi.
- Displacement mumu tek tutarlı pozitif sinyal: mum yönünde devam
  +1…+4 puan, büyük mumda (≥1,5 ATR) daha belirgin.
- CISD 15m'de zayıf pozitif (+2 puan).

**Okuma (PAXG/EUR).** Her "devam" olayının ardından güçlü geri dönüş (devam
%34–40). Aşama 1'deki gibi sığ Binance çiftlerinin mikro yapısı; gerçek
altın ve EUR/USD için geçerli sayılmaz.

**Sınırlar.** Olaylar ve 48 barlık pencereler çakışıyor; z değerleri şişkin
olabilir, 2–3 düzeyindeki farklar gürültü olabilir. Ufuk 1 ATR: ICT'nin daha
uzak hedefleri (karşı likidite) için önceki işlem testleri de kenar bulmadı.

## Kural kitabı — özet (kripto, 15m/1h, 2020–2023)

| Kavram | Kural | Hüküm |
|---|---|---|
| PDH/PDL, ITH/ITL, EQH/EQL | değince rastgeleden 5–11 puan daha sık 1 ATR öteye gider | **kırılma seviyesi**, dönüş seviyesi değil |
| Asya/Londra H/L, STH/STL | aynı yönde, daha zayıf (2–6 puan) | zayıf kırılma seviyesi |
| PWH/PWL | yön aynı, örnek küçük | belirsiz |
| Midnight open | fark yok | önemsiz |
| FVG kenarı / FVG-D / IFVG | +0…+2 puan tutma | zayıf / önemsiz |
| CE (%50) | +3 puan tutma (z 5–12) | **zayıf destek/direnç** |
| Süpürme (geri kapanış) | sonrası yazı-tura | tek başına önemsiz |
| Raid + MSS, ICT22, CRT, SMT | sonrası yazı-tura | tek başına önemsiz |
| BOS / MSS | sonrası hafif ters | devam sinyali değil |
| Displacement | mum yönünde +1…+4 puan | **zayıf devam sinyali** |
| Çekim (likiditeye gitme) | rastgeleden farksız | ölçülmedi/önemsiz |

**Sırada.** (1) Gerçek XAUUSD ve EURUSD verisiyle (ör. Dukascopy) iki aşamayı
tekrarlamak. (2) Order block, breaker, OTE, NWOG'u ICT kaynağından tanımlayıp
aynı ölçümden geçirmek. (3) Kriptoda bulunan iki kuralı (likidite = kırılma,
displacement = devam) kilitli 2024–2026'da bir kez doğrulamak.

## Ön kayıt — eksik kavramlar ve kilitli dönem doğrulaması (2026-10-27, sonuçlar görülmeden)

### A. Order block, breaker, OTE, NWOG (geliştirme dönemi 2020–2023)

Kaynak: ICT 2022 bölüm 3 ("these down closed candles … that's all one
continuous order block … where's the open on that series … that's your buy")
ve bölüm 21 (order block'un dibi, açılışı, "mean threshold halfway", tepesi
"less likely to be traded to"). Breaker, OTE ve NWOG ICT'nin bilinen
tanımlarıyla (ikincil kaynaklar).

| Kod | Tanım (yükseliş; düşüş tersi) | Rol |
|---|---|---|
| OB | 3 mumluk swing tepesinin kapanışla kırıldığı ve bacakta gövdesi ≥ 1 ATR mum olan yükselişte: bacağın dibine (son 20 barın en düşüğü) en yakın, en çok 5 bar önceki son düşüş mumu ve ondan geriye kesintisiz düşüş mumları dizisi. Bölge = dizinin dibi–tepesi, kırılım barında doğar | destek |
| OB-AÇILIŞ | dizinin ilk mumunun açılışı (çizgi) | destek |
| OB-MT | dizinin gövde ortası: (ilk açılış + son kapanış) / 2 | destek |
| OB-FVG | OB, bacak ayrıca FVG bırakmışsa | destek |
| BREAKER | dip A, sonra tepe B (3 mumluk); fiyat A'nın altına iner, sonra B'nin üstünde kapanır: B'deki son yükseliş mumu ve geriye kesintisiz yükseliş mumları; B üstü kapanışta doğar | destek |
| OTE | yukarı kırılım + displacement sonrası ilk onaylanan swing tepesi H, bacağın dibi L: bölge H − 0,79·(H−L) … H − 0,62·(H−L); H onaylanınca doğar | destek |
| NWOG | Cuma 17:00 NY son fiyatı ile Pazar 18:00 NY ilk açılış arası (≥ 0,1 ATR) | kurulma tarafı |
| NDOG | her gün 17:00 kapanışı ile 18:00 açılışı arası (≥ 0,1 ATR) | kurulma tarafı |

Kripto ve Binance çiftleri 7/24 işlem gördüğü için NWOG ve NDOG burada vadeli
piyasadaki gerçek boşluğun karşılığı; o saatlerdeki fiyat farkından kurulur.

Ölçüm, kontrol ve rapor aşama 1'deki gibi. PAXG/EUR aşama 1'de geçersiz
çıktığı için hüküm **yalnız kripto** üzerinden verilir: BTC+ETH birlikte, fark
≥ 3 puan, z ≥ 3 ve iki varlıkta aynı yön → önemli; 2 ≤ |z| < 3 → olası;
diğerleri → önemsiz. PAXG/EUR yalnız bilgi olarak raporlanır.

### B. Kilitli dönemde tek doğrulama (2024-01-01 – veri sonu, yalnız kripto)

Geliştirmede bulunan iki kural, aynı kod ve parametrelerle **bir kez** sınanır.
Sonuç ne çıkarsa çıksın kural değiştirilip yeniden sınanmaz.

- **R1 — likidite = kırılma.** PDH, PDL, ITH, ITL, EQH, EQL birlikte, her
  periyotta (15m, 1h): tepki oranı kontrolden en az 3 puan düşük, z ≤ −2, BTC
  ve ETH ikisinde de düşük.
- **R2 — displacement = devam.** Gövdesi ≥ 1,5 ATR mum, her periyotta:
  söylenen yöne gitme oranı kontrolden yüksek, z ≥ 2, BTC ve ETH ikisinde de
  yüksek. (≥ 1 ATR bilgi için raporlanır.)

Hüküm: iki periyotta da geçerse **doğrulandı**, birinde geçerse **kısmen**,
hiçbirinde geçmezse **reddedildi**.

## Sonuç — kilitli dönem doğrulaması (2024-01-01 – 2026-10-26, bir kez)

`ICTBOOK=… ICTBOOK_LOCKED=1 go test ./internal/ict -run TestBookConfirm -v`
(9ee325a; kod kilit açılmadan commit'lendi).

| Kural | 15m | 1h | Hüküm |
|---|---|---|---|
| R1 likidite = kırılma (PDH/PDL/ITH/ITL/EQH/EQL) | tepki %41,0 vs %45,9 = −4,9, z −14,7, BTC ve ETH | %40,7 vs %45,6 = −4,9, z −8,4, BTC ve ETH | **DOĞRULANDI** |
| R2 displacement ≥1,5 ATR = devam | %49,9 vs %48,5 = +1,4, z +2,1, BTC ve ETH | %52,9 vs %49,0 = +4,0, z +3,0, BTC ve ETH | **DOĞRULANDI** (15m kıl payı) |

Bilgi: ≥1 ATR displacement 15m'de etkisiz (%49,6 vs %49,6), 1h'de +1,8 (z +2,3).

## Sonuç — order block, breaker, OTE, NWOG/NDOG (2020–2023, kripto hükmü)

`ICTBOOK=… go test ./internal/ict -run TestBookOB -v` (6ff8686). Tepki farkı
puan (z); PAXG+EUR yalnız bilgi.

| Kavram | 15m tepki | 1h tepki | Hüküm |
|---|---|---|---|
| OB (bölge) | +0,2 (+0,6) | +1,1 (+1,4) | önemsiz |
| OB-AÇILIŞ | +2,2 (+5,3) | +3,2 (+3,9) | 15m olası, **1h önemli (tutar)** |
| **OB-MT** (gövde ortası) | **+3,5 (+8,3)** | **+5,6 (+6,5)** | **önemli (tutar), iki periyotta** |
| OB-FVG | +0,7 (+1,7) | +2,4 (+2,6) | önemsiz / olası |
| BREAKER | −0,6 (−2,2) | −2,7 (−4,8) | olası (hafif kırılır) |
| OTE (%62–79) | +1,7 (+4,3) | +3,3 (+4,1) | 15m olası, **1h önemli (tutar)** |
| NWOG | −4,4 (−1,8), çekim −6,4 (z −3,3) | −8,4 (−3,1), n 335 | rastgeleden **az çeker**, 1h'de kırılır; örnek küçük |
| NDOG | +0,2 | −0,5 | önemsiz |

**Okuma.**
- Order block'un **kendisi** (mumun tüm aralığı) rastgele bir bölgeden farksız.
  Bilgi, ICT'nin işaret ettiği iki çizgide: **açılış** ve özellikle **mean
  threshold**. ICT bölüm 21'deki sıralamayla uyumlu.
- Ortak tema **%50 noktaları**: FVG'nin CE'si (+3), OB'nin MT'si (+3,5…+5,6) ve
  OTE (+1,7…+3,3) kriptoda zayıf ama tutarlı destek/direnç.
- Breaker beklenenin tersine biraz daha sık kırılıyor.
- NWOG fiyatı rastgele bir bölgeden daha az çekiyor. 7/24 piyasada gerçek
  boşluk olmadığı için zayıf bir karşılık; örnek de küçük.
- Bu bulgular geliştirme dönemine ait. Kilitli dönemde sınanmadılar; yeni bir
  ön kayıtla bir kez sınanabilirler.

## Kural kitabı — güncel özet (kripto)

| Kavram | Kural | Kanıt düzeyi |
|---|---|---|
| PDH/PDL, ITH/ITL, EQH/EQL | değince rastgeleden ~5 puan daha sık kırılır | **kilitli dönemde doğrulandı** |
| Displacement (≥1,5 ATR) | mum yönünde devam, +1,4…+4 puan | **kilitli dönemde doğrulandı** (15m zayıf) |
| OB mean threshold | değince +3,5…+5,6 puan daha sık tutar | geliştirmede önemli |
| OB açılışı, OTE (1h) | +2…+3 puan daha sık tutar | geliştirmede önemli/olası |
| FVG CE | +3 puan daha sık tutar | geliştirmede önemli |
| Asya/Londra H/L, STH/STL | hafif kırılır | geliştirmede olası |
| FVG kenarı, OB bölgesi, IFVG, NDOG, midnight open | rastgeleden farksız | önemsiz |
| Breaker | hafif kırılır | olası |
| Süpürme, raid+MSS, ICT22, CRT, SMT | sonrası yazı-tura | önemsiz |
| BOS/MSS | sonrası hafif ters | olası |
