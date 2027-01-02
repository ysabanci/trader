// The guide's words: every tab, button, panel and idea in the terminal, in
// plain Turkish. Data only — guide.js renders it — so the coverage test can
// check without a browser that each drawing tool and indicator is explained:
//
//   deno run --allow-read web/tests/guide_test.js
//
// Block shapes, rendered in order within a section:
//   {p}        a paragraph               {h}      a sub-heading
//   {steps}    numbered steps            {items}  term → description rows
//   {keys}     shortcut rows             {tip} / {warn}  call-outs
//   {tools}    the drawing tools, from tools.js with TOOL_NOTES
//   {indicators} the indicators, from indmath.js with INDICATOR_NOTES
// An item is {ui, t, d}: ui is what the control looks like on screen (text,
// or "svg:name" for one of guide.js's icons), t its name, d what it does.
// **bold** and `code` work inside any text.

export const SECTIONS = [
  {
    id: "baslarken",
    title: "Başlarken",
    lead: "Terminal; canlı grafikleri, çizimleri, göstergeleri, alarmları, işlem günlüğünü ve strateji testlerini tek ekranda toplayan işlem panelin. Bu kılavuz sitedeki her düğmeyi ve kavramı, nerede durduğu ve nasıl kullanıldığıyla anlatır. Aradığını hızlıca bulmak için yukarıdaki arama kutusunu kullan.",
    blocks: [
      { h: "Ekranın bölümleri" },
      {
        items: [
          { t: "Üst çubuk", d: "Sekmeler, bağlantı durumu, saat, tema, kılavuz ve hesap menüsü." },
          { t: "Yan panel", d: "Grafiğin sağında; en sağdaki ikon şeridinden bölme seçilir: **İzleme listesi**, **Demo hesap** (pozisyonlar, emirler, geçmiş), **Alarmlar** ve **Ekonomik takvim**. Bir anda bir bölme açık durur; aynı ikona yeniden tıklamak paneli kapatır, grafik genişliği geri alır. Açık bölme sayfa yenilenince de hatırlanır." },
          { t: "Telefonda", d: "Alttaki çubukta dört sayfa durur: **Pano**, **Grafik**, **Pozisyonlar** ve **Journal**. Açık sayfanın düğmesine yeniden basmak o bölümün ilk sayfasına döndürür. Alarmlar grafiğin üstündeki zilde, izleme listesi, yıldız ve son bakılanlar sembolün adındadır; ikisi de alttan açılan bir bölmedir. Bölme ekranın yarısında açılır: tutamacı yukarı çekmek onu iki çubuğun arasına büyütür, aşağı çekmek yarıya döndürür, yarıdan aşağı çekmek ya da karartılmış yere dokunmak kapatır. Alarm formu açılınca bölme kendiliğinden tam boy olur. **ChartGo** ve **Kayıtlı grafikler** grafiğin **…** menüsündedir. Journal işlemleri kart olarak listeler, dokunulan işlem tam ekran açılır (**← Liste** geri döner), **+** düğmesi sağ altta yüzer." },
          { t: "İzleme listesi", d: "Yan panelin bölmesi; takip ettiğin semboller ve anlık fiyatları. Kısayolu **W**." },
          { t: "Araç çubuğu", d: "Grafiğin üstünde; sembol, periyot, grafik tipi ve grafik araçları. Grafik daraldıkça (yanda bölme açıkken ya da küçük pencerede) önce tekrar eden fiyat gizlenir, sonra periyotlar tek düğmede toplanır: **15m ▾**'e basınca hepsi açılır." },
          { t: "Çizim rayı", d: "Grafiğin solundaki dikey şerit; çizim araçları, geri al/ileri al ve çizim listesi." },
          { t: "Grafik alanı", d: "Mumlar, göstergeler, seans kutuları ve çizimler. Sol üstte bilgi satırı; son fiyatın altında, fiyat ekseninde bar sayacı durur. Son barın sağında TradingView'deki gibi boşluk bırakılır: anahtar seviyelerin ve ICT nesnelerinin adları orada, mumların dışında yazar." },
          { t: "Alt çubuk", d: "Grafiğin altında; tarih aralıkları (**1G**…**Tümü**), çizim sayısı, saat, saat dilimi ve **log**." },
          { t: "Durum çubuğu", d: "Grafiğin altında; imlecin üzerindeki barın zamanı ve hacmi, çizim sayısı, **Çizimleri temizle**." },
        ],
      },
      { h: "İlk beş dakika" },
      {
        steps: [
          "Soldaki izleme listesinden bir sembole tıkla; grafik o sembolle açılır.",
          "Araç çubuğundaki periyot düğmelerinden (**1m**, **15m**, **1h**, **4h**…) bakacağın zaman dilimini seç.",
          "Önemli bir seviyeyi işaretlemek için **H** tuşuna bas ve grafikte o fiyata tıkla.",
          "Çizgiye sağ tıklayıp **Alarm kur…**'u seç; fiyat o seviyeye gelince sayfaya ve Telegram'a haber gelir.",
          "Bir işleme girdiğinde **J** tuşuyla (ya da sağ üstteki **İşlem** düğmesiyle) günlüğe kaydet; sonuçları **Journal** sekmesinde izle.",
        ],
      },
      { tip: "Kılavuzu her yerden **?** tuşuyla açabilirsin. Kapatmak için üstteki sekmelerden birine tıkla." },
    ],
  },

  {
    id: "ust-cubuk",
    title: "Üst çubuk",
    lead: "Ekranın en üstündeki şerit, her sekmede aynıdır. Site **Pano** ile açılır; soldaki **Terminal** yazısı her yerden oraya döner. Her sayfanın ve sayfanın içindeki yerlerin kendi adresi vardır (/pano, /journal/istatistik, /journal/2026-11-05, /grafik/BTCUSDT/15m, /kilavuz/demo-hesap…): tarayıcının geri ve ileri tuşları bunlar arasında gezer, yenileyince aynı yer açılır, adres paylaşılabilir. Ay, gün ya da periyot değiştirmek ve listede işlem seçmek geçmişe yeni adım yazmaz, yalnız adresi günceller. Üç sekme vardır; her sekmenin içindeki sayfalar yanındaki **▾** menüsündedir (açık sekmeye yeniden tıklamak da menüyü açar). Her sayfaya **⌘K** ile adını yazarak da gidilir.",
    blocks: [
      {
        items: [
          { ui: "Grafik ▾", t: "Grafik sekmesi", d: "**Canlı grafik**: ana çalışma ekranı — izleme listesi, grafik, çizimler, göstergeler, alarmlar ve demo hesap. **ChartGo**: aynı grafik, üstünde makinenin ICT okuması (FVG ve CE, EQH/ITH likiditesi, MSS ve BOS, order block, OTE); senin çizimlerin ayrı tutulur. **Kayıtlı grafikler**: kaydettiğin grafik görünümleri." },
          { ui: "Journal", t: "Journal sekmesi", d: "Biten işlemlerin: takvim ve liste, istatistik, denemeler, backtest. Yeniden basmak ilk sayfasına döner." },
          { ui: "Pano ▾", t: "Pano sekmesi", d: "**Pano**: net değer ve bakiye çizgisi, prop hesabı, demo hesap, sıradaki haber, son alarmlar, izleme listesi ve son haberler tek sayfada. **Haberler**: piyasa haberleri, kurumların duyuruları ve gündemdeki semboller." },
          { ui: "svg:shield", t: "Prop bekçisi", d: "Kullandığın hesabın en yakın zarar tabanına (günlük ya da toplam) kalan tutarı: firma kurallarıyla süren demon, ya da izlediğin gerçek hesap. Yeşil: limitin yarısından fazlası duruyor; sarı: yarıdan az; kırmızı: beşte birden az ya da **İHLAL**. Tıklayınca hesap paneli açılır; ayrıntılar **Prop bekçisi** bölümünde." },
          { ui: "● USD CPI 2 sa 14 dk", t: "Haber geri sayımı", d: "Seçtiğin para birimlerinin bir sonraki önemli haberine kalan süre. Uyarı süresine girince sarıya, haberin öncesi ve sonrasındaki **yasak penceresinde** kırmızıya döner ve işlem açabileceğin ana kadar geri sayar. Tıklayınca haftanın takvimi açılır: grafik ekranında yan panelin Takvim bölmesinde, diğer sayfalarda açılır pencerede; ayrıntılar **Ekonomik takvim** bölümünde." },
          { ui: "● canlı", t: "Bağlantı durumu", d: "**canlı** yazıyorsa fiyatlar akıyor demektir. **bağlanıyor…** ya da **yeniden bağlanıyor…** yazıyorsa bağlantı kuruluyordur; site kendiliğinden yeniden dener, sayfayı yenilemen gerekmez." },
          { ui: "27 Aralık Pazar 15:00:00 UTC+3", t: "Tarih ve saat", d: "Grafiğin saat diliminde bugünün tarihi ve şu anki saat. Grafik sayfasında saat alt çubukta durur; dilimi orada, saate basarak değiştirirsin. Dar pencerede ikisi de çekilir." },
          { ui: "⛶", t: "Tam ekran", d: "Tarayıcının adres çubuğu ve sekmeleri kalkar, site bütün ekranı kaplar. **⌥ Enter** ya da ⌘K ile de açılır; telefonda hesap menüsündedir. Yeniden basmak ya da **Esc** çıkar. iPhone'un tarayıcısı buna izin vermez; orada siteyi ana ekrana ekleyip oradan aç." },
          { ui: "svg:user → Görünüm", t: "Görünüm", d: "16 temayı küçük önizlemeleriyle gösterir: açık, göz rahatlığı ve koyu. İlk açılışta **Grafit** gelir. **Sistemle değiştir** açıkken cihazın koyu görünüme geçince gece temasına, açığa dönünce gündüz temasına geçer. **Mavi · turuncu**, yeşille kırmızıyı ayırmakta zorlanan gözler için yükseliş ve düşüşün renklerini değiştirir. Yükselen mum dolu çizilir; **İçi boş** seçilirse yön renkten bağımsız da okunur. **Hareketi azalt** fiyat parlamalarını ve geçişleri durdurur. **TradingView** teması platformun kendi görünüşüdür: siyah çerçeve, beyaz grafik, siyah kenarlı mumlar. ⌘K'da tema adını yazmak da yeter. Seçimlerin hesabına kaydolur: telefonda, tablette ve bilgisayarda aynı görünüm açılır, o an açık olan öteki cihazın da değişir. Hesap açmadan denerken yalnız o tarayıcıda kalır. **Dil**, sayfaların ve sana gelen bildirimlerin dilini değiştirir; öbür dil hesap menüsünde ve giriş sayfasının köşesinde de durur." },
          { ui: "svg:user → Tutarları gizle", t: "Gizlilik modu", d: "Ekran paylaşırken ya da yanında biri varken: bakiye, dolar olarak K/Z, risk ($), prop hesabının tutarları ve bakiye grafiğinin dolar ekseni bulanıklaşır; yüzde, R ve fiyatlar görünür kalır. **⌥P** ya da ⌘K ile de açılır; açıkken üst çubukta bir göz durur, tıklayınca tutarlar geri gelir. Tercih hatırlanır." },
          { ui: "?", t: "Kılavuz", d: "Hesap menüsünden ya da her yerden **?** tuşuyla açılır." },
          { ui: "svg:user", t: "Hesap menüsü", d: "E-posta adresin, **Profil** (hesap bilgilerin, şifren, açık oturumların), **Kılavuz**, **Görünüm**, **Tutarları gizle**, **Çıkış yap** (yalnız bu cihazdan) ve **Tüm cihazlardan çık**. Yöneticiysen **Kayıt istekleri** ve **Sistem** de buradadır; bekleyen başvuru sayısı yanında yazar." },
        ],
      },
    ],
  },

  {
    id: "izleme-listesi",
    title: "İzleme listesi",
    lead: "Takip ettiğin sembollerin anlık fiyatı ve günlük değişimi. Yan panelin ilk bölmesidir: sağdaki şeritte liste ikonu ya da **W** açar ve kapatır. Bir satıra tıklamak o sembolü grafikte açar; liste açık kalır.",
    blocks: [
      {
        items: [
          { ui: "+", t: "Sembol ekle", d: "Arama kutusunu açar. `btc`, `eur`, `altin`, `nasdaq` gibi yazman yeter; sonuçlardan birini seç ya da **Ekle**'ye bas. Kripto paralar, altın, gümüş ve petrol Binance'ten; US500 ve NAS100 Hyperliquid'den; forex ve öteki endeksler Yahoo'dan gelir." },
          { ui: "Düzenle", t: "Düzenle", d: "Sembolleri sürükleyerek sıralarsın, **−** ile listeden çıkarırsın. Düzenleme sırasında listenin tamamı görünür." },
          { ui: "▾ KRİPTO 4 · ▲+3.12%", t: "Gruplar", d: "Semboller türüne göre gruplanır: **Kripto**, **FX**, **Emtia**, **Endeks**, **Hisse**. Başlıkta grubun sembol sayısı ve ortalama değişimi yazar. Başlığa tıklamak grubu katlar ya da açar; katladığın gruplar hatırlanır. XAUUSD Emtia'dadır." },
          { ui: "Sembol · Son · Değişim", t: "Sütunlar", d: "Sembolün adı, son fiyatı ve günlük yüzde değişimi. Yeşil yükselişi, kırmızı düşüşü gösterir." },
          { ui: "☆", t: "Favori", d: "Yıldızladığın semboller listenin başında **Favoriler** grubunda toplanır; o grup da katlanabilir." },
          { ui: "★ Favoriler", t: "Fiyat şeridi", d: "Her sayfanın en altındaki şerit: favorilerin (hiç favori yoksa bütün izleme listesi) canlı fiyatı ve günlük değişimiyle, değişen fiyat bir an yanıp söner. Bir sembole tıklamak onu grafikte açar; soldaki **★ Favoriler** izleme listesini açar, oklar ve fare tekerleği şeridi kaydırır. Bilgisayarda açık, telefonda kapalı başlar; **Hesap menüsü → Fiyat şeridini gizle / göster** ya da ⌘K'da **Fiyat şeridi** açıp kapatır." },
          { ui: "▸", t: "Ayrıntı", d: "İmleç satırın üstündeyken ve seçili satırda görünür. Satırın altında bir gün aralığı çubuğu açar: fiyatın günün dibinden ne kadar yukarıda olduğunu gösterir. Altında açılış, önceki kapanış, değişim ve varsa alış ve satış fiyatları yer alır." },
          { t: "Soluk satır", d: "Fiyatı bir süredir gelmeyen sembol. Kripto 30 saniye, diğerleri 70 saniye boyunca güncellenmezse canlı sayılmaz." },
          { t: "Alt satır", d: "Listede kaç sembol olduğu; varsa katlı gruplarda kaçının durduğu." },
        ],
      },
      { tip: "**XAUUSD** gerçek zamanlı spot altındır: mumları Binance'in XAUUSDT sürekli kontratından gelir, seviyesi her gün borsaların açık altın endekslerine göre spota çekilir. **PAXG** altına endeksli bir token'dır, **GC·vadeli** ise CME altın vadeli kontratıdır ve 10 dakika gecikmelidir." },
    ],
  },

  {
    id: "arac-cubugu",
    title: "Grafik araç çubuğu",
    lead: "Grafiğin hemen üstündeki şerit. Düğmeler TradingView'deki gibi yalnız ikondur; imleci herhangi bir düğmenin, periyodun ya da grafikteki bir nesnenin (çizim, demo emri) üstünde bir an tutunca küçük bir açıklama çıkar. Seyrek kullanılanlar **…** menüsündedir. Soldan sağa sırayla:",
    blocks: [
      {
        items: [
          { ui: "BTCUSDT", t: "Sembol, fiyat, değişim", d: "Açık grafiğin sembolü, son fiyatı ve günlük değişimi." },
          { ui: "☆", t: "Favorilere ekle", d: "Açık sembolü favori yapar (★); izleme listesinde yoksa önce listeye ekler. Yeniden basmak favoriden çıkarır, listede bırakır." },
          { ui: "▾", t: "Son bakılanlar", d: "Bu cihazda son açtığın sekiz sembol, en yenisi üstte, varsa canlı fiyatı ve günlük değişimiyle. Birine tıklamak grafiği o sembole geçirir; aramadan geri dönmek için. Telefonda sembolün adına dokununca açılan listenin başındadır; açık sembolün yıldızı da orada." },
          { ui: "⚠", t: "Güncelleme uyarısı", d: "Fiyat bir süredir gelmiyorsa “⚠ … önce güncellendi” yazar. Piyasa kapalı olabilir ya da veri kaynağı yavaşlamıştır." },
          { ui: "⚠", t: "Düz bar uyarısı", d: "Ekrandaki barların çoğu gövdesiz ve fitilsiz (açılış = yüksek = düşük = kapanış) geldiyse görünür. Veri sağlayıcı o periyotta gerçek hareketi vermiyor demektir; başka bir periyoda geç." },
          { ui: "1m 15m 1h 4h", t: "Periyot", d: "Çubukta favoriler durur: **1m 5m 15m 1h 4h 1d**; ötekiler (1s, 30m, 1w) yanındaki **▾** menüsündedir ve seçilince çubukta görünür. Her barın kapsadığı süre. Yalnız sembolün desteklediği periyotlar görünür: **1s** (saniyelik) yalnız Binance sembollerinde vardır, Yahoo sembollerinde **4h** saatlik barlardan kurulur. Periyot değişince ekranın ortasında baktığın an korunur; en yeni barlara bakıyorsan yeni periyot da en yenide açılır." },
                    { ui: "svg:candles", t: "Grafik tipi", d: "İkona basınca liste açılır: **Mum**; **İçi boş mum** (yükselen mumun içi boş); **Heikin Ashi** (ortalamalarla kurulan, gürültüsü azaltılmış mumlar); **Bar (OHLC)**; **Çizgi** (kapanışlar); **Alan**; **Taban çizgisi** (bir seviyenin üstü yeşil, altı kırmızı)." },
          { ui: "…", t: "Diğer", d: "Çoklu grafik düzeni (tek, iki, üç ya da dört grafik; ayrıntısı **Çoklu grafik** bölümünde), odak modu (⇧F), grafiği kaydet, bu bardan işlem kaydet (J), grafik ayarları ve komut çubuğu (⌘K)." },
          { ui: "Katmanlar", t: "Katmanlar", d: "Mumların üstüne çizilen her şey tek menüde açılıp kapanır: **Anahtar seviyeler**, **Seans tablosu**, **Seans kutuları**, **Haber bayrakları**, **Göstergeler**, **İşlem okları**. Düğmedeki sayı açık katman sayısıdır. v1.10'dan beri grafik yalnız mumlar ve senin çizimlerinle açılır; istediğini buradan açarsın." },
          { ui: "↑ ↓", t: "İşlem okları (Katmanlar menüsünde)", d: "Journal'daki işlemlerin (demo hesapta kapananlar da dahil) bu sembolde nereden girip çıktığı: alış **yeşil ↑** dolduğu fiyatın altında, satış **kırmızı ↓** üstünde, çıkış ters yönde. Kapanan işlemin girişi ile çıkışı kesikli bir çizgiyle birleşir: kârlıysa yeşil, zararlıysa kırmızı. Bir okun ya da çizginin üstüne gelince işlem yazar: yön, lot, hesap, giriş → çıkış, K/Z, R ve sonuç. Ok, işlemin saatinin düştüğü barın üstünde durur; yüklü barların dışındaki ya da geri oynatmada imlecin ilerisindeki işlem çizilmez. Journal'da bir işlemi kaydetmek ya da silmek okları kendiliğinden günceller. Başlangıçta açıktır." },
          { ui: "⌘K", t: "Komut çubuğu", d: "**⌘K** (Windows'ta Ctrl+K) her yerden açılır. Boş açıldığında en üstte son bakılan semboller durur: **⌘K ↵** bir önceki sembole döner. Yazdığına göre sembolleri ve komutları birlikte bulur: **BTC** grafiği açar, **journal** Journal'ı, **seans** seans kutularını açıp kapatır, **15m** periyodu değiştirir, **demo al** demo bileti açar. ↑↓ ile seç, ↵ ile aç, Esc ile kapat." },
          { ui: "svg:indicators", t: "Göstergeler", d: "Gösterge arama penceresini açar. **⌥H** bütün göstergeleri gizler ve geri getirir. Ayrıntısı **Göstergeler** bölümünde." },
          { ui: "svg:sessions", t: "Seans kutuları (Katmanlar menüsünde)", d: "ICT seanslarını TradingView'deki killzone göstergesi gibi **kutu** olarak çizer: her kutu seansın ilk barından sonuncusuna, en yüksek fiyatından en düşüğüne uzanır. New York saatiyle **Asya** 20:00–00:00 (gri-mavi), **Londra** 02:00–05:00 (kırmızı), **NY AM** 09:30–11:00 (turkuaz), **NY öğle** 12:00–13:00 (sarı), **NY PM** 13:30–16:00 (pembe-mor); renkler ve kutuların yoğunluğu senin TradingView'indeki gibidir. TFO göstergesindeki gibi her seansın tek anahtarı vardır: seans tablosunun ayarlarındaki satırı kapatmak kutusunu da kaldırır; **NY öğle** ikisinde de başlangıçta kapalıdır. Açık seansın kutusu fiyatla birlikte büyür. Kutuların üstünde yazı yoktur; renklerin adı seans tablosunun satırlarındadır. TradingView'deki gibi 30 dakikalık ve daha kısa periyotlarda çizilir, üstünde bir seans birkaç bara sığar; Katmanlar menüsünden açılır." },
          { ui: "svg:bell", t: "Alarm", d: "Kurulu alarmlarının listesi. Üzerindeki sayı bu sembolün etkin alarmlarıdır. **⌥A** imlecin altındaki fiyata alarm kurar. Ayrıntısı **Alarmlar** bölümünde." },
          { ui: "svg:replay", t: "Geri oynatma", d: "Grafiğin sağını gizler, barları tek tek açarsın. Ayrıntısı **Geri oynatma** bölümünde." },
          { ui: "⛶", t: "Odak modu", d: "Grafik bütün ekranı kaplar: üst menü ve alt çubuk çekilir, tarayıcı tam ekrana geçer; araç çubuğu ve çizim rayı kalır. **⇧F** ile de açılır, **Esc** ya da aynı tuşla kapanır. Başka sayfaya geçince kendiliğinden kapanır." },
          { ui: "svg:camera", t: "Grafiğin resmi", d: "Grafiğin resmini çizimleriyle birlikte çıkarır (**⌥S**); üstünde adın, tarih, sembol, periyot ve son barın fiyatları yazar. **İndir** dosya olarak verir, **Kopyala** panoya koyar, telefonda **Paylaş** başka bir uygulamaya gönderir. **Kayıtlı grafiklere ekle** isim, not ve etiketlerle sitede saklar. Dar ekranda **⋯** menüsünde durur." },
          { ui: "svg:pencil", t: "İşlem kaydet", d: "**İşlem** düğmesi, kısayolu **J**. İşlem penceresini son barın (geri oynatmadaysan gösterilen son barın) fiyatı ve zamanıyla doldurup açar." },
        ],
      },
      { h: "Sol rayın altı" },
      {
        items: [
          { ui: "svg:magnet", t: "Mıknatıs", d: "Açıkken çizim noktaları en yakın barın açılış, yüksek, düşük ya da kapanış fiyatına yapışır. Bir seviyeyi fitilin tam ucuna koymak için." },
          { ui: "svg:lock", t: "Çizimleri kilitle", d: "Açıkken çizimler sürüklenemez; bir seviyeyi yanlışlıkla kaydırmanı önler." },
          { ui: "svg:eye", t: "Çizimleri gizle", d: "Çizimleri silmeden ekrandan kaldırır; tekrar basınca geri gelir." },
        ],
      },
      { h: "Alt çubuk" },
      {
        items: [
          { ui: "1G 5G 1A 3A 6A YTD 1Y Tümü", t: "Tarih aralıkları", d: "TradingView'deki gibi bir zaman aralığını ona uyan periyotla açar: **1G** 1 dakikalık, **5G** 5 dakikalık, **1A** 30 dakikalık, **3A** saatlik, **6A** 4 saatlik, **YTD** ve **1Y** günlük, **Tümü** haftalık." },
          { ui: "04:13:51 UTC+3 ▾", t: "Saat ve saat dilimi", d: "Grafiğin saat dilimindeki şu anki saat; basınca dilimler açılır. Dilim, zaman ekseninin ve etiketlerin hangi saate göre yazılacağıdır. Veri değişmez, yalnız gösterim değişir. Seans kutuları her zaman New York saatine göre çizilir." },
          { ui: "%", t: "Yüzde ölçeği", d: "Fiyat ekseni, ekrandaki ilk bara göre yüzde değişimi yazar: grafiği kaydırınca sıfır noktası da kayar. Bir hareketin kaç yüzde olduğunu ölçmeden görmek için. **log** ile birlikte açılmaz; biri açılınca öteki kapanır, seçimin bu cihazda hatırlanır. Çoklu grafik düzeninde ekrandaki bütün grafiklere birlikte uygulanır (log da)." },
          { ui: "log", t: "Logaritmik ölçek", d: "Eşit yüzde değişimleri eşit yükseklikte gösterir. Büyük hareketlerde (kripto, uzun vadeli grafikler) eski barları ezilmekten kurtarır." },
        ],
      },
    ],
  },

  {
    id: "grafik",
    title: "Grafikte gezinmek",
    lead: "Grafik TradingView'deki gibi yönetilir: aynı sürükleme, aynı tekerlek, aynı kısayollar.",
    blocks: [
      {
        items: [
          { ui: "Sürükle", t: "Kaydırmak", d: "Grafiği tutup her yöne çek. Sağa-sola zamanda gezersin; sola, yüklenen en eski barlara yaklaşınca daha eski veri kendiliğinden gelir. Yukarı-aşağı çekmek fiyatı da kaydırır ve **oto**'yu kapatır (TradingView'deki gibi)." },
          { ui: "Tekerlek", t: "Yakınlaştırmak", d: "Fare tekerleği ya da iki parmakla yukarı-aşağı; barları büyütür veya küçültür. Sağ kenar yerinde kalır, en yeni barlar ekranda durur." },
          { ui: "⌘ + tekerlek", t: "İmleçte yakınlaştırmak", d: "Ctrl (Mac'te ⌘) basılıyken tekerlek, ya da trackpad'de iki parmakla sıkıştırma: imlecin altındaki bar yerinde kalarak yakınlaştırır." },
          { ui: "⇧ + tekerlek", t: "Tekerlekle kaydırmak", d: "Shift basılıyken tekerlek zamanda sağa-sola kaydırır. Trackpad'de iki parmakla yana kaydırmak da aynısını yapar." },
          { ui: "oto", t: "Otomatik ölçek", d: "Alt çubukta; açıkken fiyat ekseni görünen barlara göre kendini ayarlar. Grafiği yukarı-aşağı sürükleyince ya da fiyat eksenini çekince kapanır; tıklayınca ya da fiyat eksenine çift tıklayınca geri açılır." },
          { ui: "Basılı tut", t: "Telefonda fiyata bakmak", d: "Parmağını çeyrek saniye basılı tut: imleç belirir ve parmakla gezer, grafik yerinde kalır. Parmağını kaldırınca imleç durur, yeniden sürüklemek onu taşır; boş bir yere dokununca kaybolur." },
          { ui: "svg:replay", t: "En yeni bara git", d: "Geçmişe kaydırınca, ya da son barın sağında grafiğin üçte birinden fazlası boş kalınca, grafiğin sağ altında yuvarlak **»** düğmesi belirir; tıklayınca en yeni bara, normal sağ boşlukla kayar." },
          { ui: "Zaman ekseni", t: "Alttaki tarih şeridi", d: "TradingView'deki gibi yazar: yeni günün yalnız numarası (**28**), yeni ayın adı (**Kas**), yeni yılın kendisi, arada saatler; en önemlisi kalın. Son barın sağındaki boşlukta da gelecek tarihler sürer. İmlecin tarihi **Çar 28 Eki '26  21:00** biçimindedir. Sola-sağa sürüklemek barları sıkıştırır ya da genişletir. **Çift tık**: varsayılan genişliğe ve en yeni barlara döner, fiyat ölçeği yeniden otomatik olur." },
          { ui: "Fiyat ekseni", t: "Sağdaki fiyat şeridi", d: "Fiyatlar TradingView'deki hassasiyetle yazılır: Binance sembolleri borsanın fiyat adımıyla (NEAR 4.637, BTC 81,823.45), forex 5 haneyle (JPY çiftleri 3), endeks ve vadeli 2 haneyle; izleme listesi, alt fiyat şeridi, araç çubuğu ve Pano da aynı haneyi kullanır. Grafiğini henüz açmadığın bir Binance sembolünün hanesi canlı fiyatlarından okunur (XAGUSDT 57.30). Yukarı-aşağı sürüklemek dikey ölçeği değiştirir. Sembol değiştirince ölçek yeniden otomatiğe döner. Dolu kutu son fiyattır, altında bar sayacı durur; çerçeveli kutu açık pozisyonunun girişidir. SL, TP, emir ve çizim fiyatları birbirine yakınsa üst üste binmez, alt alta dizilir." },
          { t: "Bilgi satırı", d: "Sol üstte tek satır: sembol · periyot · kaynak, sonra imlecin üzerindeki barın **A**çılış, **Y**üksek, **D**üşük ve **K**apanış değerleri ile barın değişimi. İmleç grafikte değilse en son barı gösterir. Altında ChartGo'da **ICT** satırı, sonra göstergelerin satırları durur. Dar bir grafikte sembolün adı gizlenir (araç çubuğunda yazar), daha darda yalnız **K** ve değişim kalır; imleci bir barın üstüne getirince dördü de çıkar." },
          { ui: "05:40", t: "Bar sayacı", d: "Fiyat ekseninde, son fiyat etiketinin hemen altında; açık barın kapanmasına kalan süre." },
          { ui: "svg:gear", t: "Grafik ayarları", d: "Fiyat ekseniyle zaman ekseninin birleştiği sağ alt köşedeki dişli, TradingView'deki gibi. **Izgara çizgileri** ve **En yüksek ve en düşük fiyat** (ekranda görünen aralığın en yükseği ve en düşüğü ilgili barın üstüne ve altına yazılır) başlangıçta kapalı, **Bar kapanış sayacı** açıktır; seçim hatırlanır. **Mum renkleri**: yükselen ve düşen mumun rengi, **Temanın renkleri** ile geri döner. **Görünüm**: tema ve saat dilimi; hesap menüsündeki tema düğmesiyle ve alt çubuktaki saat dilimiyle aynı ayardır." },
          { t: "Durum çubuğu", d: "Grafiğin altında tarih aralıkları, imlecin üzerindeki barın tarihi ve hacmi, bu semboldeki çizim sayısı, saat ve ölçek." },
          { ui: "Çizimleri temizle", t: "Hepsini silmek", d: "Bu sembolün **bütün periyotlardaki** çizimlerini onay aldıktan sonra siler. Tek bir **⌘Z** hepsini geri getirir." },
        ],
      },
      { tip: "Yahoo'nun dakikalık geçmişi sınırlıdır: **1m** için son ~7 gün, **5m–30m** için ~59 gün, **1h** ve **4h** için ~2 yıl. Sınıra gelince sola kaydırmak yeni veri getirmez. Binance'te böyle bir sınır yok." },
    ],
  },

  {
    id: "cizim",
    title: "Çizim araçları",
    lead: "Çizimler sembole bağlıdır ve varsayılan olarak bütün periyotlarda görünür: 1h'te çizdiğin bir seviye 15m'de de yerindedir. Sunucuda saklanır; başka bir cihazdan girdiğinde de oradadır.",
    blocks: [
      { h: "Çizmek" },
      {
        steps: [
          "Soldaki raydan bir grup düğmesine bas ve açılan menüden aracı seç. Sık kullanılanların tek harfli kısayolu var: **T** trend, **H** yatay, **V** dikey, **F** Fib düzeltme, **R** dikdörtgen, **M** ölçüm.",
          "Grafikte aracın istediği kadar noktaya tıkla. Kaç tık gerektiği aşağıdaki listede yazar; grafiğin altındaki ipucu da hatırlatır.",
          "**Long** ve **Short pozisyon**'da giriş fiyatına bir kez tıkla: stop ve hedef yerlerinde gelir. Çizgilerini tutup sürükle.",
          "**Yol**, **Çoklu çizgi** ve **Kapalı alan**'da istediğin kadar tıkla, bitirmek için çift tıkla ya da **Enter**'a bas. **Fırça** ve **Fosforlu**'da basılı tutup çiz.",
          "**Metin**, **Balon not** ve **Bayrak**'ta tıkladığın yerde bir yazı kutusu açılır; yaz ve **Enter**'a bas.",
          "Vazgeçmek için **Esc** ya da raydaki imleç düğmesi.",
        ],
      },
      { h: "Düzenlemek" },
      {
        items: [
          { ui: "Tık", t: "Seçmek", d: "Çizime tıkla; uçlarında tutamaçlar, grafiğin üstünde küçük bir çubuk belirir. Telefonda dokun." },
          { t: "Küçük çubuk", d: "Seçili çizimin rengi, kalınlığı, çizgi türü, alarmı, kilidi, ayarları ve silme düğmesi. Soldaki noktalardan tutup istediğin yere taşı, orada kalır. **Esc** çizimi bırakır." },
          { ui: "Sürükle", t: "Taşımak", d: "Seçili çizimi gövdesinden tutup sürükle; şekli bozulmadan taşınır." },
          { ui: "Tutamaç", t: "Uç ve kenar", d: "Tutamaçtan tutarsan yalnız o nokta, bir kutunun kenarından tutarsan yalnız o kenar hareket eder. İmlecin biçimi hangisini tuttuğunu gösterir." },
          { ui: "Çift tık", t: "Yazıyı düzenlemek", d: "Metin, balon not ve bayrakta yazıyı yerinde düzenler." },
          { ui: "Sağ tık", t: "Çizim menüsü", d: "**Alarm kur…** (çizgi ve bölge araçlarında), **Ayarlar…**, **Metni düzenle**, **Kopyala** (⌘C), **Çoğalt** (⌘D), **Öne getir**, **Arkaya gönder**, **Kilitle / Kilidi aç**, **Gizle**, **Sil** (⌫)." },
        ],
      },
      { h: "Çizim ayarı" },
      { p: "Raydaki dişli düğmesi ya da sağ tık → **Ayarlar…** seçili çizimin ayar panelini açar:" },
      {
        items: [
          { t: "Renk", d: "Dokuz renkten biri. İlki **temanın rengidir**: çizim, tema değişince onunla değişir. Diğerleri de temaya göre ayarlanır; aynı yeşil açık temada koyu, koyu temada parlak görünür. FVG, order block ve breaker temanın renginde bırakılırsa rengini yönünden alır: fiyatın altındaki bölge yeşil, üstündeki kırmızı. Her aracın son görünümü hatırlanır; bir sonraki çizim aynı renkle başlar." },
          { t: "Kalınlık", d: "Dört kademe. Yeni çizimler ikinci kademeyle, Fibonacci araçları birinciyle başlar. Grafiği boydan boya geçen çizgiler ve kutu kenarları, mumların önüne geçmesin diye bir kademe ince çizilir." },
          { t: "Çizgi", d: "Düz, kesik ya da noktalı." },
          { t: "Dolgu", d: "Kutu, bölge ve kanalların iç renginin yoğunluğu. Dolgu mumların arkasında durur; mumların rengi değişmez." },
          { t: "Yazı", d: "Yazı içeren araçlarda harf boyutu." },
          { t: "Periyot", d: "Çizimin hangi periyotlarda görüneceği. **Tümü** her periyotta gösterir; tek tek seçersen yalnız seçtiklerinde görünür. Örneğin bir günlük seviyeyi yalnız 4h ve 1h'te görmek için." },
          { t: "Kilitle · Çoğalt · Sil", d: "Panelin altındaki kısayollar." },
        ],
      },
      { h: "Raydaki düğmeler" },
      {
        items: [
          { ui: "svg:cursor", t: "İmleç", d: "Seçili aracı bırakır, normal imlece döner (**Esc**)." },
          { ui: "svg:groups", t: "Araç grupları", d: "Çizgiler, Kanallar, Çatal, Fibonacci, Gann, Şekiller, Pozisyon, Ölçüm, Dalga, ICT / SMC ve Not. Grup düğmesinde o grupta en son kullandığın aracın simgesi görünür." },
          { ui: "svg:gear", t: "Seçili çizimin ayarı", d: "Ayar panelini açar." },
          { ui: "svg:undo", t: "Geri al", d: "**⌘Z**. Çizme, taşıma, silme, renk değiştirme… son 100 adım geri alınabilir." },
          { ui: "svg:redo", t: "İleri al", d: "**⇧⌘Z** ya da **⌘Y**." },
          { ui: "svg:list", t: "Çizim listesi", d: "Bu sembolün bütün çizimleri; gizlenenler, başka periyoda ait olanlar ve ekran dışında kalanlar dahil. Satıra tıklamak çizimi seçer ve ekrana getirir. Satırdaki düğmelerle gizler/gösterir, kilitler ya da silersin." },
          { ui: "svg:trash", t: "Seçiliyi sil", d: "**⌫** ya da **Delete**. Silinen çizim **⌘Z** ile geri gelir." },
        ],
      },
      { h: "Kopyalamak ve yapıştırmak" },
      { p: "Seçili çizimi **⌘C** ile kopyala, başka bir sembole geçip **⌘V** ile yapıştır. Kopyanın fiyatı o grafikte ekranın dışında kalıyorsa çizim, aynı yüzde hareketi koruyarak görünen alana taşınır: BTC'deki %0.6'lık bir salınım ETH'de de %0.6 olur." },
      { h: "Araçların tamamı" },
      { tools: true },
    ],
  },

  {
    id: "seviyeler",
    title: "Anahtar seviyeler ve seans tablosu",
    lead: "Her periyotta grafiğin üstünde duran iki gösterge: günün, haftanın, ayın açılışı ile önceki dönemin yükseği, düşüğü ve ortası, sağ üstte de killzone'ların ve gün/hafta/ayın istatistik tablosu. İkisi de başlangıçta açıktır ve **⌥H** ile öteki göstergelerle birlikte gizlenir.",
    blocks: [
      { h: "Çizgiler" },
      {
        items: [
          { ui: "Daily Open", t: "Daily / Weekly / Monthly Open", d: "Günün, haftanın, ayın ilk barının açılışı. Çizgi dönemin başladığı bardan başlar, son barın sağındaki etikete kadar uzanır." },
          { ui: "Prev Day High", t: "Prev Day / Week High ve Low", d: "Önceki gün ve haftanın yükseği ve düşüğü (PDH, PDL, PWH, PWL). Önceki ayınkiler (PMH, PML) ayarlardan açılır." },
          { ui: "Prev Day Mid", t: "Prev Day / Week Mid", d: "Önceki dönemin tam ortası, kesik çizgiyle. Fiyatın önceki aralığın üst yarısında mı alt yarısında mı olduğunu gösterir." },
          { ui: "Quarterly Open", t: "Çeyrek ve yıl açılışı", d: "Çeyrek açılışı başlangıçta açık, yıl açılışı kapalıdır." },
        ],
      },
      { p: "Renk döneme göredir: **gün** açık mavi, **hafta** sarı (açık temada okunabilsin diye biraz koyu), **ay** yeşil, **çeyrek** kırmızı, **yıl** gri. Aynı fiyata düşen seviyeler tek çizgi ve “Monthly Open / Quarterly Open” gibi tek etiketle yazılır. Birbirine çok yakın etiketler üst üste binmesin diye aralanır; tablonun arkasında kalacak bir etiket tablonun soluna geçer. Haftalık grafikte günlük çizgiler çizilmez." },
      { h: "Gün ne zaman başlar?" },
      { p: "Kriptoda gün **00:00 UTC**'de başlar; bu Binance'in günlük mumudur. Forex, altın (XAUUSD dahil), vadeli ve endekslerde gün **New York 17:00**'de başlar; bu da aracı kurumların ve TradingView'deki OANDA grafiğinin günlük mumudur. Cuma 17:00 ile Pazar 17:00 arası hiçbir güne sayılmaz: Pazartesinin açılışı Pazar akşamının ilk fiyatıdır. Piyasa kapalıyken, tıpkı TradingView'deki gibi Cuma hâlâ “bugün”dür. Forex, metal ve enerjide grafiğin günlük ve haftalık mumları da bu güne göre kurulur: PDH/PDL önceki günlük mumun tepesine ve dibine tam oturur." },
      { h: "Seans tablosu" },
      {
        items: [
          { ui: "LNDN", t: "Satırlar", d: "Killzone'lar **ASIA** (Asya), **LNDN** (Londra), **NYAM**, **NYPM** (**NYL**, NY öğle, ayarlardan açılır; seans satırını kapatmak grafikteki kutusunu da kaldırır) ve **PD**, **PW**, **PM**: gün (mavi), hafta (turkuaz), ay (kırmızı). Süren seansın adının yanında yanıp sönen bir nokta durur." },
          { ui: "Range", t: "Range (aralık)", d: "Killzone satırlarında son seansın yükseği ile düşüğü arasındaki fark. PD, PW ve PM satırlarında bugünün, bu haftanın, bu ayın şu ana kadarki aralığı." },
          { ui: "High", t: "High ve Low", d: "Son 20 örnekte o seviyenin sonradan alınma oranı. Killzone satırında: seans bittikten sonra, aynı seans bir sonraki sefer başlamadan yükseğinin (düşüğünün) aşılma sıklığı. PD satırında: bir günün önceki günün yükseğini (PDH) ya da düşüğünü (PDL) aşma sıklığı; PW ve PM hafta ve ay için aynısıdır." },
          { ui: "75%", t: "Renkli hücre", d: "Bu sefer de oldu: son seansın yükseği ya da düşüğü alındı, bugün PDH ya da PDL aşıldı, ya da aralık ortalamayı geçti. Bir hücrenin üzerine gelince örnek sayısı, ortalama ve medyan aralık ve seviyenin fiyatı yazar." },
        ],
      },
      { tip: "Tablo canlı fiyatla güncellenir; bir seans ya da gün bitince kendiliğinden yeniden okunur. Geri oynatmada çizgiler ve tablo imlecin bulunduğu anı okur, sonrasını görmez; tablo kesik kenarlı görünür. Dar ekranda (telefonda) tablo köşede **İstatistik** düğmesine katlanır: dokununca açılır, köşesindeki **✕** ile yeniden katlanır." },
      { h: "Ayarlar" },
      { p: "Sol üstteki **Anahtar seviyeler** ya da **Seans tablosu** satırının adına veya dişlisine bas. Seviyelerde hangi çizgilerin çizileceğini, etiketin uzun (**Prev Day High**) mı kısa (**PDH**) mı olacağını ve fiyatın yazılıp yazılmayacağını; tabloda satırları, konumu (sağ üst, sağ alt, sol alt) ve örnek sayısını (10–50) seçersin. Kapatmak için satırdaki **✕**'e bas; geri açmak için **Göstergeler** aramasına “seviye” ya da “seans” yaz." },
      { warn: "Bir sembol ilk açıldığında seviyeler birkaç saniye gecikebilir: istatistikler için yaklaşık iki yıllık saatlik veri bir kez indirilir. Oranlar TradingView'dekinden birkaç puan farklı olabilir; orada örnek sayısı grafiğin yüklediği geçmişe göre değişir, burada hep son 20 (ya da seçtiğin sayıda) örnektir. Aralıklar ve seviyeler aynıdır; XAUUSD'de OANDA ile arada genellikle bir doların altında fark kalır." },
    ],
  },

  {
    id: "gostergeler",
    title: "Göstergeler",
    lead: "Göstergeler ya fiyat panelinin üstüne ya da kendi alt panellerine çizilir. Sen eklemedikçe hiçbiri ekranda görünmez.",
    blocks: [
      { h: "Eklemek" },
      {
        steps: [
          "Araç çubuğunda göstergeler düğmesine (yükselen çizgi ikonu) bas.",
          "Ara: “rsi”, “ortalama”, “oynaklık”… Türkçe harfleri yazmasan da bulur (“goreceli” RSI'yı getirir).",
          "Listeden tıkla ya da **Enter**'a bas. **↑↓** ile listede gezinirsin. Pencere açık kalır, art arda birkaç gösterge ekleyebilirsin; **Esc** kapatır.",
        ],
      },
      { p: "Aynı göstergeyi birden çok kez ekleyebilirsin: ikinci EMA 50, üçüncüsü 200 uzunluğunda ve ayrı bir renkte gelir. Listede göstergenin yanında kaç kez eklendiği (**×2**) yazar." },
      { h: "Gösterge satırı" },
      { p: "Her göstergenin sol üstte, fiyat bilgisinin altında bir satırı vardır; alt paneldeki göstergelerin satırı kendi panelinin başında durur. Değerler imlecin üzerindeki bara, imleç grafikte değilse en son bara aittir. Düğmeler ekran sade kalsın diye yalnız satırın üstüne gelince görünür." },
      {
        items: [
          { ui: "EMA 20", t: "Göstergenin adı", d: "Tıklayınca ayarları açılır." },
          { ui: "svg:eye", t: "Gizle / göster", d: "Göstergeyi silmeden kaldırır; satırı soluk kalır, tekrar basınca geri gelir. Alt paneldeki bir gösterge gizlenince paneli de kapanır." },
          { ui: "svg:gear", t: "Ayarlar", d: "Uzunluk, kaynak ve benzeri parametreler ile renkler. Değişiklikler anında uygulanır. **Varsayılan** ilk ayarlara döndürür, **Kaldır** göstergeyi siler." },
          { ui: "svg:close", t: "Kaldır", d: "Göstergeyi siler." },
        ],
      },
      { h: "Hepsini gizlemek" },
      { p: "Fiyatla baş başa kalmak istediğinde **⌥H**'ye bas ya da sembol satırının yanındaki üstü çizili göz simgesine tıkla: hacim dahil bütün göstergeler ekrandan kalkar, köşede “ƒx N gösterge gizli · göster” yazar. Tekrar **⌥H** ya da bu yazıya tıklamak hepsini geri getirir." },
      { h: "Alt paneller" },
      { p: "RSI, MACD, Stoch, CCI, ATR ve ADR fiyat panelinin altında kendi panellerinde açılır. Paneller arasındaki ince çizgiyi sürükleyerek yüksekliklerini değiştirebilirsin. Çizim araçları yalnız fiyat panelinde çalışır." },
      { h: "Hacim" },
      { p: "Hacim çubukları ve 10 ile 30 barlık ortalamaları, açıkken fiyat panelinin alt kısmında durur. Başlangıçta kapalıdır (TradingView'deki gibi); açmak için gösterge aramasında **Hacim**'i seç, kapatmak için satırındaki **✕**'e bas. Forex'te veri kaynağı hacim vermediği için hacim hiç gösterilmez." },
      { h: "Göstergelerin tamamı" },
      { indicators: true },
    ],
  },

  {
    id: "coklu",
    title: "Çoklu grafik",
    lead: "Aynı sembolü birkaç periyotta birlikte görmek için; örneğin 15m'de giriş ararken 1h ve 4h yapısını göz önünde tutmak.",
    blocks: [
      {
        steps: [
          "Araç çubuğundaki düzen düğmesine bas.",
          "Düzeni seç: **Tek grafik**, **2 · yan yana**, **2 · alt alta**, **3 · bir büyük, iki küçük** ya da **4 · 2 × 2**.",
        ],
      },
      { p: "İlk hücre **ana grafiktir**: araç çubuğu, çizim rayı, alarmlar ve diğer bütün araçlar ona etki eder; birden çok grafik varken üst kenarında ince mavi bir çizgi bulunur. Diğerleri **yan grafiklerdir** ve ana grafikten büyük periyotlarda açılır (ana grafik 1h ise 4h, 1d ve 1w)." },
      { h: "Yan grafiğin başlığı" },
      {
        items: [
          { ui: "■", t: "Bağlantı rengi", d: "Aynı renkteki grafikler aynı sembolü gösterir; renk grafiğin üst kenarında da çizgi olarak görünür. **Mavi** ana grafiğin rengidir: mavi yan grafik ana grafiğin sembolünü izler. **Turuncu** ve **mor** kendi gruplarıdır: birinin sembol kutusuna yazıp **Enter**'a basınca aynı renkteki ötekiler de o sembole geçer; ana grafik değişince onlar değişmez. **Bağsız** (boş kare) grafik yalnız kendi sembolünü gösterir. Kareye tıklayıp rengi seç." },
          { ui: "4h ▾", t: "Periyot", d: "Yan grafiğin periyodu." },
          { ui: "ƒx", t: "Göstergeler", d: "Yan grafiğe kendi göstergelerini eklersin; ana grafiğinkilerden bağımsızdır." },
          { ui: "⤢", t: "Ana grafik yap", d: "Bu grafikle ana grafik yer değiştirir (sembol ve periyot). Başlığa çift tıklamak da aynı işi görür. Yan grafikte çizim yapmak ya da alarm kurmak istediğinde bunu kullan." },
        ],
      },
      { p: "Yan grafikler aynı semboldeyse ana grafiğin çizimlerini gösterir ama düzenlemez; düzenleme ana grafikte yapılır." },
      { h: "Eşitleme" },
      {
        items: [
          { t: "İmleç eşitle", d: "Bir grafikte imleci gezdirince diğerlerinde de aynı an işaretlenir; aynı sembolde aynı fiyat da gösterilir. Bilgi satırları o barın değerlerini yazar." },
          { t: "Zaman eşitle", d: "Ana grafiği geçmişe kaydırınca yan grafiklerin sağ kenarı aynı ana gelir. Ana grafik en yeni barlardaysa hepsi en yenide kalır." },
        ],
      },
      { p: "İkisi de düzen menüsünden kapatılabilir. Düzenin, yan grafiklerin periyotları ve sembolleri hatırlanır. Telefon genişliğindeki ekranlarda tek grafiğe geçilir; ekran genişleyince düzen geri gelir." },
    ],
  },

  {
    id: "alarmlar",
    title: "Alarmlar",
    lead: "Alarmlar sunucuda izlenir; sayfa kapalıyken de çalışır. Tetiklenince açık sayfaya bildirim düşer ve kısa bir ses çalar. İzin verdiysen tarayıcı bildirimi de gelir. **Bu cihaza bildirim aç** dediğin cihazlara alarm, sayfa kapalıyken de bildirim olarak gelir. Telegram'ı bağladıysan alarm Telegram'a da gönderilir: her hesap kendi sohbetini **Telegram'ı bağla** ile bağlar; yönetici hesabınınkiler türüne göre sana, gruba ya da ikisine gider.",
    blocks: [
      { h: "Alarm kurmanın dört yolu" },
      {
        items: [
          { ui: "+ Fiyat alarmı", t: "Fiyata alarm", d: "Alarmlar panelinin başında. Formu listenin üstünde açar. Fiyat, grafikte son tıkladığın seviyeyle gelir; tıklamadıysan boş gelir (şu anki fiyatla açılan bir alarm hemen çalardı): fiyatı yaz, tekrarı ve süreyi seç, **Kur**. Telefonda panel grafiğin üstündeki zilden açılır." },
          { ui: "Sağ tık", t: "Çizime alarm", d: "Çizime sağ tıkla → **Alarm kur…**. Yatay çizgi, yatay ışın, likidite, fiyat etiketi, trend, ışın, sonsuz çizgi, bilgi çizgisi, ok, dikdörtgen, FVG, order block ve breaker'da çalışır. Alarm çizime bağlanır: çizimi taşırsan alarm da taşınır, silersen alarm da silinir." },
          { ui: "Sağ tık", t: "Fiyata alarm", d: "Grafikte boş bir yere sağ tıkla (telefonda parmağını yarım saniye basılı tut, oynatmadan kaldır) → **Alarm kur · fiyat**: tıkladığın fiyata alarm." },
          { ui: "⌥A", t: "İmleçteki fiyat", d: "İmlecin altındaki fiyata alarm penceresi açar." },
        ],
      },
      { h: "Grafikte alarm" },
      { p: "Kurulu her alarm grafikte TradingView'deki gibi görünür: seviyesinde sarı kesikli bir çizgi, eksenin yanında zilli bir etiket. Etikette alarmın fiyatı yazar; yalnız bir yönde çalıyorsa önünde ▲ ya da ▼, mum kapanışı bekliyorsa periyodu (ör. **▲ 48,175.70 · 15 dk**), bölge alarmında **giriş** ya da **çıkış**. Fiyat ekseni eksenin kendi fiyatlarına kalır. Çizime kurulan alarmda yalnız etiket vardır; çizgisi çizimin kendisidir. Durdurulan ya da tetiklenip kapanan alarm grafikte görünmez, listede durur." },
      {
        items: [
          { ui: "Sürükle", t: "Taşı", d: "Fiyat alarmının çizgisini ya da etiketini yukarı aşağı sürükle: alarm bıraktığın fiyata taşınır. Çizime kurulan alarm çizimle birlikte taşınır." },
          { ui: "Tıkla", t: "Düzenle", d: "Etikete ya da çizgiye tıklamak alarm penceresini o alarmla açar: fiyatı, koşulu, tetiği, tekrarı, süreyi ve notu değiştir, **Kaydet**. Durdurulmuş bir alarmda düğme **Kaydet ve kur** olur; kaydedince alarm yeniden kurulur. Pencerenin altında **Durdur** ve **Sil** de var." },
          { ui: "✕", t: "Sil", d: "Etiketin sağındaki ✕ alarmı siler; birkaç saniye içinde çıkan **Geri al** ile geri getirilir. Telefonda etikette ✕ yoktur: dokununca açılan formda **Sil** vardır." },
          { ui: "Sağ tık", t: "Alarm menüsü", d: "Alarmın çizgisine ya da etiketine sağ tıkla (telefonda basılı tut): **Alarmı düzenle…**, **Durdur**, **Sil**." },
        ],
      },
      { h: "Alarm penceresi" },
      {
        items: [
          { t: "Fiyat", d: "Alarmın seviyesi; altında şu anki fiyattan uzaklığı yazar (**şu andan ▲ 1.2%**). Çizime kurulan alarmda bunun yerine **Çizim** ya da **Bölge** satırı durur: alarm çizimle gider." },
          { t: "Koşul", d: "**Gelişmiş** altında; açmazsan **Keserse** kalır ve yönü fiyat belirler. **Keserse** (varsayılan): fiyat seviyeyi hangi yönden geçerse geçsin. **Üstüne çıkarsa**: yalnız aşağıdan yukarı geçince; **Altına inerse**: yalnız yukarıdan aşağı geçince. Bir kez çalacak bir alarmda Keserse yeter, çünkü fiyatın şu an hangi tarafta olduğu yönü zaten belirler; yön seçmek **Her seferinde** tekrarlanan alarmda işe yarar (ör. yalnız kırılımlarda haber ver, geri dönüşlerde verme). Eğimli çizgilerde kesişim, çizginin o anki fiyatına göre hesaplanır. Bölgelerde: **Bölgeye girerse** fiyat dışarıdan bölgeye girince, **Bölgeden çıkarsa** içeriden dışarı çıkınca." },
          { t: "Tetik", d: "**Gelişmiş** altında. **Dokununca**: fiyat seviyeye gelince. Sunucu canlı fiyatın yanında kapanan her 1 dakikalık mumun yükseğine ve düşüğüne de bakar; iki fiyat örneği arasında seviyeye değip dönen bir fitil de alarmı çalar, mesajda o mumun saati yazar (en fazla bir dakika kadar geç gelir). **… mum kapanışı** (1 dk'dan günlüğe): o periyodun mumu seviyenin ötesinde kapanınca, bir önceki mum berisinde kapandıysa çalar; dokunmalar sayılmaz. Bölgede mum bölgenin içinde kapanınca (çıkışta dışında kapanınca) çalar." },
          { t: "Tekrar", d: "**Bir kez**: tetiklenince kapanır. **Her seferinde**: her kesişimde yeniden haber verir, en fazla dakikada bir." },
          { t: "Süre", d: "**Süresiz**, **1 gün**, **1 hafta** ya da **1 ay**; süre dolunca alarm kapanır." },
          { t: "Not", d: "Bildirimin ikinci satırında görünecek hatırlatma; örneğin “Londra'da short ara”." },
          { t: "Özet", d: "**Kur**'un üstündeki tek cümle alarmı kurulacağı gibi söyler: **BTCUSDT 48,000.00 üstüne çıkarsa · bir kez · süresiz · Telegram + bu sayfa**. Fiyat, seçimler ve canlı fiyat değiştikçe güncellenir." },
        ],
      },
      { h: "Alarm listesi" },
      { p: "Araç çubuğundaki zil düğmesi ya da sağdaki şeritteki zil ikonu, listeyi yan panelin Alarmlar bölmesinde açar (şeritteki ikon bu sembolün kurulu alarm sayısını gösterir). Bölmenin üç sekmesi var: **Alarmlar**, **Otomatik** (süpürme, seviye ve ICT alarmları) ve **Bildirimler** (bu cihaz, Telegram, deneme); en son açtığın sekme açılır. Telegram bağlı değilse ve hiçbir cihaza bildirim açık değilse alarm yalnız açık bir sayfaya gelir: en üstteki sarı şerit bunu söyler, **İzin ver** bu cihaza bildirim açar (tarayıcı engelliyorsa nereden açılacağını yazar)." },
      {
        items: [
          { ui: "BTCUSDT · Hepsi", t: "Kapsam", d: "Yalnız bu sembolün ya da bütün sembollerin alarmları." },
          { ui: "Aktif · Geçmiş", t: "Gruplar", d: "Kurulu alarmlar üstte; çalıp kapanmış ya da durdurulmuş olanlar altta, **Geçmiş** başlığına basınca açılır." },
          { ui: "aktif · çaldı · durdu", t: "Durum", d: "Noktanın yanında yazıyla: **aktif** (sarı, dolu nokta), **çaldı** ve saati (gri, dolu), **durdu** (halka). Her seferinde çalan bir alarm aktif kalır; son çaldığı saat yanında yazar." },
          { ui: "▲ 2.7%", t: "Fiyata uzaklık", d: "Seviyenin şu anki fiyattan uzaklığı: ▲ fiyat yükselip gelecek, ▼ düşüp gelecek. Canlı fiyatla güncellenir." },
          { t: "Satıra tıkla", d: "Notu olan alarmda notun tamamını açar; ikinci tık kısaltır." },
          { ui: "✎", t: "Düzenle", d: "Fiyat, çizim ve bölge alarmlarında formu o alarmla listenin üstünde açar: değiştir ve **Kaydet**." },
          { ui: "❚❚ / ▶", t: "Durdur / yeniden kur", d: "Alarmı silmeden durdurur ya da yeniden etkinleştirir." },
          { ui: "✕", t: "Sil", d: "Alarmı siler; birkaç saniye içinde **Geri al** ile geri getirilir." },
          { ui: "☐", t: "Süpürme alarmı", d: "**Otomatik** sekmesinde “…PDH/PDL, Asya ve hafta seviyeleri süpürülünce haber ver” kutusu: bu sembolün önceki gün ve hafta yüksek/düşüklerinden ya da son Asya seansının yüksek/düşüğünden biri süpürüldüğünde haber verir." },
          { ui: "PDH · PDL · … · Gece yarısı açılışı", t: "Seviye alarmları", d: "**Otomatik** sekmesinde, tek tıkla bu sembolün bir seviyesine alarm kurar: önceki gün ve hafta yüksek/düşüğü (PDH, PDL, PWH, PWL), Asya ve Londra seansının yüksek/düşüğü, New York gece yarısı açılışı. Önce koşulu seç: **Dokununca** fiyat seviyeye gelince, **Süpürüp dönünce** fiyat seviyenin ötesine geçip 15 dakikalık mumla geri kapanınca çalar (açılış süpürülmez). Alarm seviyeyi izler: gün ya da hafta dönünce yeni seviyeye geçer ve her seviye için en fazla bir kez haber verir; her sabah yeniden kurman gerekmez. Yanan düğmeye yeniden basmak alarmı kaldırır. Her düğmenin altında kısaltmanın ne olduğu ve seviyenin şu anki fiyatı yazar; bölüm başlığındaki **?** kısaltmaları ve koşulları açıklar (Süpürme ve ICT bölümlerinde de var)." },
          { ui: "Telegram · Bana · Grup", t: "Telegram hedefleri", d: "**Bildirimler** sekmesinde, yalnız yöneticide görünür. Fiyat ve çizim alarmları, süpürme alarmları, ICT olayları, BTC likidasyon bölgeleri, haber uyarıları, demo hesap ve giriş/güvenlik bildirimleri için ayrı ayrı: **Bana** özel sohbetine, **Grup** Telegram grubuna gönderir. Değişiklik bir sonraki mesajdan geçerlidir. Grup sunucuda tanımlı değilse Grup sütunu soluktur. Giriş bildirimleri e-posta ve IP içerir; gruba açarsan gruptaki herkes görür." },
          { ui: "Telegram'ı bağla", t: "Kendi Telegram'ın", d: "**Bildirimler** sekmesinde: Telegram'da botu tek kullanımlık bir kodla açar; orada **Başlat**'a basınca bu hesabın alarmları, demo işlemleri ve takvim uyarıları o sohbete gelir. İşlem kapattığın haftanın özeti de pazar 20:00'de gelir: kazanma oranı, net K/Z, en iyi ve en kötü sembol, en çok kaybettiren saat ve geçen hafta; istemezsen kutusunun işaretini kaldır. Bağlantı 10 dakika geçerlidir; yeni sekme açılmazsa çıkan **Telegram'da aç** bağlantısına bas. Bağlıyken sohbetin adı ve **Ayır** görünür; Telegram'da **/stop** yazmak da ayırır." },
          { t: "Telegram bağlı / bağlı değil", d: "Yönetici hesabında: bildirimlerin sunucunun Telegram sohbetine gidip gitmediği." },
          { ui: "Bu cihaza bildirim aç", t: "Cihaz bildirimleri", d: "**Bildirimler** sekmesinde (ya da üstteki şeridin **İzin ver** düğmesiyle): tarayıcıdan bildirim izni ister ve bu cihazı kaydeder: alarmlar, ICT olayları, demo işlemleri ve takvim uyarıları sayfa kapalıyken de bildirim olarak gelir. Açılınca bir deneme bildirimi gönderilir. iPhone'da yalnız Ana Ekrana eklenen uygulamada çalışır (iOS 16.4+): Safari'de **Paylaş → Ana Ekrana Ekle**, sonra uygulamayı oradan açıp düğmeye bas. Açıkken **Kapat** bu cihazı çıkarır; bu tarayıcıda **Çıkış** yapmak, şifre değiştirmek ya da **diğer oturumları kapatmak** da o cihazların bildirimini durdurur. Oturumun yalnız süresi dolarsa bildirim gelmeye devam eder. Bir hesap en fazla 10 cihaz tutar; daha fazlasında en eskisi düşer." },
          { ui: "Deneme bildirimi", t: "Deneme", d: "Bildirim yollarını sınar: sayfaya, Telegram bağlıysa kendi sohbetine ve bildirim açtığın her cihaza deneme mesajı gönderir. Yönetici hesabında hem sana hem gruba gider; hangi türün nereye gittiğinden bağımsızdır." },
        ],
      },
      { h: "Telegram botuna yazmak" },
      { p: "Bot yalnız bildirim göndermez, ona yazdığın kısa komutları da yanıtlar. Eğik çizgi şart değil, büyük/küçük harf ve Türkçe harf fark etmez; sembol ile periyodun sırası da önemli değil (**fc btc 5m** ile **fc 5m btc** aynı). Sembolü panelde yazdığın gibi yaz: **btc**, **ethusdt**, **xauusd** ya da **altın**, **eurusd**, **us500**, **nasdaq**. Periyot: **1m 5m 15m 30m 1h 4h 1d 1w**; **4s** ya da **240** de 4 saat, **d** ya da **1g** de gündür. Komut menüsü Telegram'da yazı kutusunun yanındaki **Menü** düğmesindedir; **/yardim** hepsini listeler." },
      {
        items: [
          { t: "fc btc 5m", d: "**/grafik**: grafiğin resmi, panelin görünümüyle — mumlar, hacim, son fiyat. Periyot yazmazsan 15m." },
          { t: "f eth", d: "**/fiyat**: son fiyat, önceki günün kapanışına göre değişim, günün açılış/yüksek/düşüğü. Periyot da yazarsan (**f eth 4h**) o periyodun son mumu eklenir." },
          { t: "alarmlar · poz · islemler", d: "Hesabının kurulu alarmları, açık demolarının bakiyesi ve pozisyonları (anlık kâr/zararıyla), günlüğündeki son işlemler (R ve kazanma oranıyla). Yalnız **Telegram'ı bağla** ile hesabına bağlı sohbette çalışır ve yalnız o hesabı okur." },
          { t: "durum · stop", d: "Sohbetin hangi hesaba bağlı olduğu; **stop** bağlantıyı kaldırır." },
        ],
      },
      { tip: "Bot herkese açıktır ama sohbet başına hız sınırı vardır: art arda çok mesaj gelince bir kez \"Biraz yavaş\" der, sonra birkaç saniye susar. Grafik iki mesaj sayılır." },
      { h: "Mesajlar" },
      { p: "Her mesaj tek satırdır ve yalnız olanı söyler; yorum, saat ya da seans yazmaz. On binin üstündeki fiyatlar bin cinsinden tek ondalıkla yazılır: **78.3K**. Örnekler: **🔔 BTC 78.3K aşağı kırıldı**, **💧 BTC PDH 81.2K süpürüldü**. Alarma not yazdıysan ikinci satırda durur." },
      { h: "ICT alarmları" },
      { p: "Alarmlar panelinin **Otomatik** sekmesinde **ICT alarmları** bölümünün **Seçim** satırını aç: izleme listendeki sembollerden en fazla onunu, periyodu (**15m**, **1h**, **4h**), olayları (**MSS**, **CISD**, **SMT**, **CRT**) ve istersen yalnız bazı killzone'ları (**Asya**, **Londra**, **NY AM**, **NY öğle**, **NY PM**; olayı kesinleştiren mumun bittiği an) seç; her tıklama hemen kaydedilir. Kapalıyken bölüm seçtiklerini tek satırda gösterir. Olaylar Telegram'ına ve bildirim açtığın cihazlara gelir; ikisi de yoksa gelmez. Bir olay yalnız bir kez, onu kesinleştiren mum kapanınca gelir; yeni seçtiğin bir sembolün ya da sunucu yeniden başladığında eski olaylar haber olarak gönderilmez. Yönetici hesabı seçim yapmadıysa BTC 1h ve 4h'deki bütün olaylar gelir; sana mı gruba mı gideceği Telegram tablosundan seçilir." },
      {
        items: [
          { ui: "⚡ BTC 1h MSS ↑ 80.6K (PDL alındı)", t: "MSS", d: "1 saatlik ve 4 saatlik mumlarda ICT'nin piyasa yapısı kırılımı: önce likidite alınır (parantezde hangisi), sonra kısa vadeli swing displacement'lı kapanışla kırılır. Fiyat kırılan swing'dir." },
          { ui: "⚡ BTC 4h CISD ↓ 80.2K", t: "CISD (shift)", d: "Teslimat yönünün değişmesi: fiyatı son tepeye (dibe) taşıyan mum dizisinin açılışının ötesinde kapanış. MSS'ten önce gelir; fiyat o açılıştır." },
          { ui: "⚡ BTC 1h SMT ↓: BTC yeni tepe 81.2K, ETH yapmadı", t: "SMT", d: "BTC ile ETH'nin ayrışması: biri yeni tepe (dip) yapar, öteki yapmaz. Swing iki yanındaki beşer mumla onaylanınca gelir, yani birkaç mum gecikmelidir." },
          { ui: "⚡ BTC 4h CRT ↓: 81.2K süpürüldü, hedef 78.0K", t: "CRT", d: "Mum aralığı: ikinci mum ilkinin tepesini (dibini) süpürüp içeride kapattı; hedef ilk mumun öbür ucu. 4 saatlik mumlar 1 saatlik barlardan, günlük mumlar 4 saatlik barlardan okunur." },
          { ui: "💥 BTC long likidasyon bölgesine girdi: 78.8K–79.4K", t: "Likidasyon bölgesi", d: "Tahmindir: Binance vadelide son 30 günün her saatinde açılan pozisyon o saatin fiyatına yazılır, 5x–100x kaldıraçlara dağıtılır, fiyatın sonradan içinden geçtikleri düşülür. Kalan yoğunluklar fiyatın altında long, üstünde short likidasyon bölgeleridir; her yanda en büyükleri ve fiyata en yakını izlenir, yarım saatte bir yeniden hesaplanır. Fiyat bölgeye girince ya da içinden geçince yazar; aynı bölge 12 saat sessiz kalır." },
        ],
      },
      { tip: "Ölçüm (son 30 gün): 1 saatlik ve 4 saatlik okumalar birlikte günde ortalama 5–6 olay mesajı eder; 15 dakikalık eklenseydi günde yaklaşık 9 mesaj daha gelirdi." },
      { tip: "Site ilk alarmda tarayıcı bildirimi için izin ister. İzin verirsen sekme arka plandayken de bildirim alırsın." },
    ],
  },

  {
    id: "demo-hesap",
    title: "Demo hesap",
    lead: "Sanal parayla canlı fiyattan işlem: gerçek para ve broker yok. Emirler sunucuda dolar, SL ve TP sunucuda tetiklenir; sayfa kapalıyken de çalışır. İki fiyat arasında kalan bir iğne de kaçmaz: dakika kapanınca mumunun yükseğine ve düşüğüne bakılır. Altın, gümüş, petrol, forex ve endekslerde piyasa hafta sonu kapalıyken hiçbir emir dolmaz, SL ve TP tetiklenmez; pozisyonun değeri kapanış fiyatında kalır, açılışta sürer. Açılış bakiyesi 100.000 $'dır.",
    blocks: [
      { h: "Açmak" },
      {
        items: [
          { ui: "Demo hesap", t: "Alt çubuktaki düğme", d: "Grafiğin altındaki çubukta. Grafiğin sol üstüne **SAT / AL** düğmelerini koyar ve yan panelde hesabı açar; bölmedeki ✕ ya da aynı düğme ikisini birden kapatır. Kapalıyken de açık pozisyonların SL/TP'si çalışır." },
          { t: "Yan paneldeki Demo bölmesi", d: "Sağdaki şeritte kart ikonu. Üstte Bakiye, Net değer, Açık K/Z ve Toplam; altında **Pozisyonlar**, **Emirler** ve **Geçmiş** kart kart. **Komisyon**: firma kurallarıyla başlayan demo o firmanın, serbest demo Prop panelinde seçtiğin firmanın komisyonunu öder; düğmesinden başka firma ya da komisyonsuz seçilir. Tutar emir fişinde önceden yazar ve K/Z'den düşülür. Pozisyon kartında SL ve TP yazılarak değiştirilir, **Kapat** piyasa fiyatından kapatır. Başka bir bölmeye geçmek işlemi kapatmaz: SAT / AL grafikte kalır." },
          { ui: "Swap", t: "Gecelik swap", d: "Pozisyon New York'ta 17:00'yi (bizde 00:00 ya da 01:00) açık geçerse firmanın kestiği, bazen ödediği tutar. Forex ve metalde çarşamba, endeks ve enerjide cuma gecesi üç gecelik sayılır; kriptoda her gece bir. Emir fişinde **geceye kalırsa** diye önceden yazar, pozisyonun ve kapanan işlemin kartında **Swap** olarak durur, zarar limitlerine sayılır. Oranını yayımlamayan firmada FTMO'nun oranları kullanılır ve **yaklaşık** yazar; swap almayan firmada ve firması olmayan demoda kesilmez. Swapsız hesap satan firmada **Komisyon** penceresindeki **Swapsız hesap** anahtarı kapatır. Oran işlem açılırken sabitlenir." },
          { ui: "en çok 4.43", t: "Kaldıraç ve teminat", d: "Açık pozisyon, değerinin kaldıraca bölümü kadar teminat bağlar: FTMO'da 1:3.33 kaldıraçla 75.000 $'lık 1 BTC, 22.522 $ ister. Demo, net değerden açık pozisyonların teminatı düşünce kalandan fazlasını isteyen lotu açmaz; emir fişinde **Lot**'un yanında en çok kaç lot açılabileceği yazar. Kaldıraç firmanın sayfasındakidir; aşamaya ve hesabın boyutuna göre değişebilir, programı seçerken ve **Komisyon** penceresinde yazar. Firması olmayan demonunki kriptoda 1:10, endekste 1:200, diğerlerinde 1:100'dür. Bekleyen emir net değerin tamamına göre alınır, dolarken yeniden bakılır: teminat yetmezse iptal olur ve haber verilir. Zarar teminatı yese de pozisyon kendiliğinden kapanmaz." },
          { ui: "Pozisyonlar", t: "Telefonda demo hesap", d: "Alttaki çubukta. Üstte seçili demonun net değeri ve açık K/Z'si; firma kurallarıyla başladıysa hesabın nerede durduğunu gösteren çubuk. Altında **Açık**, **Emirler** ve **Geçmiş**. Bir pozisyona dokununca ayrıntısı alttan açılır: SL ve TP oraya yazılır, **Başabaşa çek**, **Yarısını kapat** ve **Pozisyonu kapat** oradadır. Demonun adına dokununca öteki demolar, **Yeni demo başlat**, komisyon, denemeler, grafikteki SAT / AL düğmelerini gizlemek ve kapatmadan önce sorulup sorulmaması çıkar. Başka bir demoda da pozisyonun açıksa sayfanın altında yazar; çubuktaki sayı hepsini sayar." },
          { ui: "SAT 75,798.85 · 0.1 · AL 75,798.86", t: "Al / sat", d: "SAT anlık **bid**, AL anlık **ask** fiyatını gösterir; aradaki kutu lot, altındaki küçük sayı spread'dir. Düğmeye basınca emir bileti açılır." },
          { ui: "⚡", t: "Tek tıkla işlem", d: "AL'ın yanındaki şimşek. Açıkken **SAT** ve **AL** bilet açmadan, aradaki kutudaki lot kadar **piyasadan** anında işlem açar; SL ve TP olmadan (sonra pozisyon çizgisini sürükleyerek koyarsın). Çubuk açıkken sarı çerçevelidir ve lot kutusunun altında o lotun dolar değeri yazar (örneğin **≈88.4K $**); teminat yetmiyorsa yerine en çok kaç lot açılabileceği yazar. Başlangıçta kapalıdır; bir cihazda ilk açılışta onay sorar. Yalnız demo hesapta vardır." },
        ],
      },
      { h: "Bir firmanın kurallarıyla" },
      { p: "Demo iki türlüdür. **Serbest demo** kuralsızdır ve kendiliğinden bitmez. **Deneme** ise bir prop firmasının değerlendirmesidir: firmanın limitleri, hedefi ve komisyonuyla başlar, onlara göre **geçer** ya da **kalır**. Birkaç demo yan yana sürebilir (en çok 10); her birinin bakiyesi, pozisyonları ve sonucu ayrıdır." },
      {
        items: [
          { ui: "Yeni demo", t: "Başlatmak", d: "Demo bölmesinin sağ üstünde; üst çubuktaki **Prop** panelinden firma seçince çıkan **Demo başlat** da aynısını yapar. Firmayı, programını, aşamayı ve boyutu seçersin (Prop panelinde izlediğin hesap varsa seçili gelir); kurallar o günkü hâliyle demoya yazılır, firma sonradan değiştirse de süren demo değişmez. Açık demoların sürmeye devam eder." },
          { ui: "Serbest demomdaki 6 işlemi de bu kurallarla say", t: "Eski işlemleri saymak", d: "**Yeni demo** penceresinde, seçtiğin boyut serbest demonun başlangıç bakiyesiyle aynıysa çıkar. İşaretlersen o işlemler sırayla firmanın kurallarına vurulur: hedefi tutturduğu ya da limiti aştığı yerde deneme biter, sonrakiler yeni bir denemeye yazılır, açık pozisyon sonuncusunda sürer. Journal'da da kendi denemelerinin altına geçerler." },
          { ui: "Maven Trading 3-Step 2K · Faz 1 ▾", t: "Demo seçici", d: "Bölmenin üstünde. SAT / AL ve grafikteki çizgiler seçili demonundur; ötekilerin emirleri, SL ve TP'leri de sunucuda çalışır." },
          { ui: "4,850 · 5,000 · 5,450", t: "Limitler ve hedef", d: "Tek çubukta: sol uç demoyu bitiren bakiye, sağ uç hedef, üstündeki çizgi başlangıç. Zarardayken çizginin soluna kırmızı, kârdayken sağına yeşil dolar; sarı işaret bugünkü limittir. Kalan tutarlar üst çubuktaki kalkana dokununca açılan hesap panelinde yazar. Zarar limitleri **net değerle** ölçülür, yani açık pozisyonun zararı da sayılır; hedef ise yalnız **kapanan** işlemlerden. Firma işlem günü, kârlı gün ya da en iyi gün payı istiyorsa çubuğun altında yazar." },
          { ui: "Kaldı", t: "Limit aşılınca", d: "Açık pozisyonlar o fiyattan kapanır, bekleyen emirler iptal edilir ve demo **kilitlenir**: yeni işlem almaz. Sayfa kapalıyken de olur; tek sembolde işlemin varken iki fiyat arasındaki bir iğne de sayılır. **Baştan başla** aynı firma, program ve boyutu ilk aşamadan açar. Günlük limiti yalnız o günü durduran firmalarda demo bitmez; ertesi firma gününde yeniden işlem alır." },
          { ui: "Geçti", t: "Hedef tamamlanınca", d: "Hedef kapanan işlemlerle tutunca, istenen günler dolunca ve açık pozisyon kalmayınca demo geçer ve kilitlenir. **Faz 2 aşamasını başlat** aynı firma ve boyutla sıradaki aşamayı temiz bakiyeyle açar. Son aşamadan sonra düğme **Fonlanmış hesabı aç** olur." },
          { ui: "Fonlanmış hesabı aç", t: "Geçtikten sonra", d: "Fonlanmış hesapta hedef ve süre yoktur, firmanın fonlanmış hesaba koyduğu zarar limitleri ve kurallar geçerlidir; limit aşılınca hesap **kapanır**. Geçtiğin her değerlendirme bir hesap açar. **Yeni demo** penceresinde aşama olarak doğrudan **Fonlanmış** da seçilebilir." },
          { ui: "Ödeme al", t: "Kârını çekmek", d: "Firmanın ödeme için istediği koşullar (bekleme süresi, işlem günü ya da kârlı gün, en az kâr) dolunca çıkar; o zamana kadar yerinde **Sıradaki ödeme** ve neyin beklendiği yazar. Çekeceğin tutarı seçersin: firmanın payı ve gönderim kesintisi düşer, kalanı eline geçer, tutar bakiyeden iner. Bazı firmalarda ödemeden sonra toplam limit yukarı kilitlenir; pencere, zarara ne kadar yer kalacağını önceden yazar. Demo hesaptır: gerçek para ödenmez." },
          { ui: "Bırak", t: "Yarıda kesmek", d: "Süren denemeyi sonuçsuz bitirir; açık pozisyon varken çalışmaz. İşlemleri Journal'da kalır; hiç işlem açılmamışsa deneme silinir." },
          { ui: "1 geçti · 2 kaldı ›", t: "Sonuçları", d: "Bölmenin altında ve Pano'daki **Son işlemler** kutusunda; ilk deneme bitene kadar **Denemeler ›** yazar. Basınca açılan **Journal › Denemeler** bütün denemeleri toplar: firma bazında sonuç, geçenlerle kalanların farkı, neden kaldığın ve gerçekte ne ödeyeceğin. Bir işlemi Journal'dan silmek denemenin sonucunu değiştirmez." },
        ],
      },
      { h: "Emir bileti" },
      {
        items: [
          { t: "Yön", d: "SAT ya da AL; ikisi de canlı fiyatını gösterir." },
          { t: "Tür", d: "**Piyasa**: hemen, alışta ask'tan satışta bid'den dolar. **Limit**: fiyatın geri gelmesini bekler (buy limit fiyatın altında, sell limit üstünde). **Stop**: kırılmayı bekler (buy stop fiyatın üstünde, sell stop altında). Hemen dolacak bir limit ya da stop reddedilir." },
          { t: "Lot, SL, TP", d: "SL ve TP isteğe bağlıdır; verilirse doğru tarafta olmalıdır (long'da SL altta, TP üstte). Bilet SL'de ve TP'de kaç dolar edeceğini, bakiyenin yüzde kaçı olduğunu ve R oranını yazar." },
          { ui: "Risk %", t: "Riskten lot", d: "Stop vurursa bakiyenin yüzde kaçı gitsin: yazınca lotu stop'a göre hesaplar, komisyonu da sayar ve lot adımına aşağı yuvarlar. SL gerekir. Yazdığın yüzde bu cihazda hatırlanır; lotu elle yazınca bırakılır ve kutu o lotun riskini gösterir." },
          { ui: "Enter · Esc", t: "Kısayollar", d: "Enter gönderir, Esc kapatır." },
        ],
      },
      { h: "Grafikte" },
      {
        items: [
          { ui: "Long 0.1 lot  −0.30 $ ›", t: "Telefonda pozisyon satırı", d: "Demo hesap açıkken grafikteki sembolde pozisyonun varsa grafiğin altında tek satırda yönü, lotu ve canlı K/Z'si durur. Dokununca pozisyonun ayrıntısını açar (birden çoksa Pozisyonlar sayfasını); pozisyon kapanınca gider." },
          { ui: "Long 0.1 · −0.30 $ · ½ · ✕", t: "Pozisyon çizgisi", d: "Düz çizgi giriş fiyatıdır; etiket yönü, lotu ve canlı kâr/zararı gösterir. **½** yarısını, ✕ tamamını piyasa fiyatından kapatır, önce sorar. Fiyat girişin lehine geçince **BE** çıkar: stop'u girişe çeker. SL ya da TP yoksa etikette **SL** / **TP** kutuları çıkar: sürükleyip bırakınca o fiyata konur. SL ve TP girişe yakınsa etiketler alt alta dizilir; çizgileri yerinde kalır." },
          { ui: "SL · TP", t: "Stop ve hedef", d: "Kırmızı kesik çizgi SL, yeşil kesik çizgi TP; etiket o fiyatta kapanırsa kaç dolar edeceğini yazar. Çizgiyi sürükleyip bırakmak taşır, ✕ kaldırır. Fiyatın öbür yanına taşınamaz." },
          { ui: "Sat limit 0.1 · ✕", t: "Bekleyen emir", d: "Noktalı çizgi; sürükleyip bırakmak emri yeni fiyata taşır, ✕ iptal eder." },
          { ui: "Etikete dokun", t: "Telefonda etiketler", d: "Telefonda etiketlerin düğmesi yoktur: pozisyon, SL, TP ya da emir etiketine dokununca ayrıntısı alttan açılır, yapabileceklerin orada adıyla yazar. Tablette ve dokunmatik ekranlı bilgisayarda aynı dokunuş etiketin düğmelerini adlarıyla listeler. İkisinde de birini seçmeden hiçbir şey kapanmaz ya da kalkmaz." },
          { ui: "Sağ tık", t: "Fiyata emir", d: "Grafikte boş bir yere sağ tıklayınca (telefonda basılı tutup oynatmadan kaldırınca) alarmın altında o fiyata **Al limit / Sat stop** (fiyatın altında) ya da **Al stop / Sat limit** (üstünde) çıkar; bilet o fiyatla açılır." },
        ],
      },
      { h: "Hesap paneli" },
      {
        items: [
          { t: "Bakiye · Net değer · Açık K/Z · Toplam", d: "Bakiye kapanan işlemlerle değişir, fonlanmış hesapta ödeme alınca da iner; net değer açık pozisyonların canlı değeriyle birlikte; toplam başlangıca göre, alınan ödemeler dahil." },
          { t: "Pozisyonlar", d: "Açık pozisyonlar; SL ve TP kutusuna yazıp Enter'a basmak taşır, **Kapat** piyasa fiyatından kapatır. Kapatmadan önce o anki K/Z'siyle sorar; pencerede **Bir daha sorma** işaretlenirse sormaz, panelin üstündeki **Sormadan kapatıyor** yazısına basınca yine sorar. Sembole tıklamak grafiği o sembole götürür." },
          { ui: "Hepsini kapat", t: "Hepsini birden kapatmak", d: "İki ya da daha çok pozisyon açıkken listenin başında (telefonda sonunda) çıkar. Toplam K/Z'siyle sorar ve hepsini piyasa fiyatından kapatır; piyasası kapalı olan açık kalır." },
          { ui: "BE · ½", t: "Başabaş ve kısmi kapatma", d: "**BE** stop'u başabaş fiyatına çeker: giriş, komisyon varsa onu da çıkaran fiyat. Fiyat orayı lehine geçmeden çalışmaz. **½** pozisyonun yarısını (lot adımına aşağı yuvarlanır) piyasa fiyatından kapatır: o kısmın K/Z'si hemen bakiyeye işlenir ve kartta **Alınan** olarak görünür, kalan açık kalır. Günlükte işlem tek satırdır; son parça kapanınca çıkış lot ağırlıklı ortalama, K/Z hepsinin toplamı olur." },
          { ui: "Takip eden stop · 1R'de başabaş", t: "Kendiliğinden taşınan stop", d: "Karttaki iki düğme, SL varken çıkar. **Takip eden stop**: fiyat lehine gittikçe stop, açtığın andaki uzaklığıyla arkasından gelir, dönüşte yerinde kalır; stop'u elle taşırsan yeni uzaklığıyla devam eder. **1R'de başabaş**: kâr, ilk stop'un riske attığı kadar olunca stop bir kez başabaş fiyatına gelir. İkisi birlikte de çalışır, sayfa kapalıyken de sürer; SL silinince ikisi de kapanır. Telefonda pozisyonun ayrıntısındadır." },
          { t: "Emirler", d: "Bekleyen limit ve stop emirleri; **İptal** siler." },
          { t: "Geçmiş", d: "Kapanan işlemler: nasıl kapandığı (SL, TP, Elle; parça parça kapandıysa **kısmi** ve ortalama çıkış), kâr/zararı, açıkken gördüğü en kötü ve en iyi fiyat ve zamanı." },
          { ui: "Sıfırla", t: "Serbest demoyu baştan başlatmak", d: "Serbest demoyu istediğin bakiyeyle yeniden başlatır; bekleyen emirleri iptal edilir, işlemleri Journal'da kalır. Yenisi kendi adıyla ayrı durur (ör. **Serbest demo #2**); eskisinin K/Z'si ona karışmaz. Açık pozisyon varken çalışmaz. Denemelere dokunmaz." },
        ],
      },
      { h: "Günlük, prop ve Telegram" },
      { p: "Açılan her demo pozisyonu **İşlem günlüğüne** de yazılır ve kapanınca orada da kapanır; böylece R, isabet ve beklenti istatistikleri demo işlemlerini de sayar. Pozisyon açıkken gördüğü en kötü ve en iyi fiyatı (MAE / MFE; long'da bid, short'ta ask) sunucu izler ve kapanışta günlüğe yazar. Günlükte bir demo işleminin fiyatları değiştirilemez, setup ve not yazılabilir. Üst çubuktaki **Prop bekçisi** firma kurallarıyla süren demonu izler; gerçek hesabını izliyorsan demo işlemleri ona sayılmaz. Denemenin işlemleri günlükte kendi adıyla ayrı bir hesaptır. Telegram bağlıysa dolan limit/stop emri, SL, TP ve denemenin sonucu tek satırla gelir (örneğin **🛑 Demo BTC long SL 74.7K · −111.70$**); yönetici hesabında tablodaki **Demo hesap** satırından açılıp kapanır." },
      { tip: "Maliyet, seçilen firmanın komisyonu, gecelik swap'ı ve spread'dir. Binance'te gerçek bid/ask kullanılır, Yahoo'dan gelen piyasalarda (forex, vadeli, hisse) bid ve ask son fiyattır, yani spread sıfırdır. Fiyat bir seviyenin üstünden atlarsa SL o anki fiyattan dolar; gerçek bir stop emri gibi kayma olur." },
      { tip: "Firmanın listesinde olmayan sembolde işlem açılmaz: Breakout'ta forex, FXIFY'ın forex planlarında kripto, FTMO'da USDTRY yoktur. Hangi piyasaların olduğu, firmayı seçerken altında kaynağıyla yazar. Listesini yayımlamayan firmaya sınır konmaz; tek hisseler hiçbir firmada denetlenmez." },
    ],
  },

  {
    id: "pano",
    title: "Pano",
    lead: "Grafiği açmadan önce bakılanlar tek sayfada: şu an ne durumdasın. Biten işlemler Journal'dadır; buradaki her gün ve her işlem oraya açılır. Her bölümün sağ üstündeki bağlantı, konunun asıl yerine götürür. Bir değerin üzerine gelince nasıl hesaplandığı yazar. Sayfa bu cihazda en son gördüğün rakamlarla hemen açılır ve yenileri gelince yerinde güncellenir; çıkış yapınca bu kopya silinir.",
    blocks: [
      {
        items: [
          { t: "Net değer", d: "En son işlem yaptığın hesabın bugünkü değeri; demo hesapta açık pozisyonlar dahildir. Yanında başlangıçtan bu yana kazanç, bugün, açık K/Z ve kâr hedefine kalan (hedef Journal › Ayarlar'da). **Bugün ›** günün işlemlerini Journal'da açar." },
          { t: "Bakiye çizgisi", d: "İşlem günlerinin sonundaki bakiye: hafta, ay, 3 ay ya da tümü. Düz çizgi başlangıç, kesik çizgi hedeftir; hedef çizgiyi ezecek kadar uzaksa çizilmez. Üzerine gelince o günün rakamları yazar, basınca o günün işlemleri Journal'da açılır." },
          { t: "Açık pozisyonlar", d: "Baktığın demoda şu an açık olanlar, canlı kâr/zararıyla. Sembole tıklamak grafiği açar; öteki demoların altında durur." },
          { t: "Prop hesabı", d: "Hesabın tabanla hedef arasında nerede durduğu, açık işlemler dahil canlı: sol uç hesabı bitiren bakiye, sağ uç hedef, çizgi başlangıç. Zarar çizginin soluna kırmızı, kâr sağına yeşil dolar; sarı işaret bugünkü limittir. Demonu mu gerçek hesabını mı gösterdiği ilk satırda yazar; kalan tutarlar **Ayrıntı**dadır. Prop hesabı tanımlı değilse üst çubuktaki **Prop** düğmesinden girilir." },
          { t: "Son çalan alarmlar", d: "Son çalan beş alarm; üstte kaç alarmın kurulu olduğu." },
          { t: "Son işlemler", d: "Son biten dört işlem, hangi hesapta olursa olsun; üstteki rakamların hesabından değilse hesabın adı da yazar. Sembole tıklamak Journal'daki kartını açar; **Journal ›** hepsine götürür. Firma kurallarıyla deneme yaptıysan altında kaçını geçtiğin yazar." },
          { t: "Sıradaki haber", d: "Takip ettiğin para birimlerinin ilk önemli haberi: geri sayımı, saati, beklenti ve önceki değer; altında sonrakiler. Kırmızı nokta yüksek, turuncu orta etkili. **Takvim ›** haftanın takvimini açar." },
          { t: "İzleme listesi", d: "Listedeki ilk on sembolün canlı fiyatı ve günlük değişimi." },
          { t: "Son haberler", d: "Kaynaklarından gelen son başlıklar; **Tüm haberler ›** Haberler sayfasını açar." },
        ],
      },
    ],
  },

  {
    id: "journal",
    title: "Journal",
    lead: "Biten işlemlerinin yeri; trade journal Excel'inin sayfa hâli: işlemler tablo olarak, koyu başlıklı sütunları sen doldurursun, soluk başlıklılar kendiliğinden hesaplanır. Demo hesapta açtığın işlemler fiyatları ve K/Z'siyle kendiliğinden düşer.",
    blocks: [
      { h: "Takvim" },
      {
        items: [
          { ui: "Takvim · Liste", t: "Görünüm", d: "Journal bir ay takvimiyle açılır; **Liste** eski tabloyu (Excel'in Journal sayfası) gösterir. Seçim hatırlanır." },
          { t: "Gün hücresi", d: "O gün kapanan işlemlerin K/Z'si (K/Z girilmemişse R), R'si ve sayısı. Geceye taşınan işlem açıldığı güne değil kapandığı güne yazılır; Pano'daki **Bugün** de böyle sayar. Yeşil kazanç, kırmızı zarar; renk koyuluğu ayın en büyük gününe göre. **!** bir kural bozuldu, **✎** not ya da ders var, **●** açık işlem. Günlük zarar limitini aşan gün, demoda da limitten kaldığın gün kırmızı çerçevelidir; bugün mavi." },
          { t: "Hafta ve ay", d: "Satırın sonundaki **Hafta** o haftanın toplamıdır. Üstteki şeritte ayın K/Z'si, toplam R, kazanma oranı, en iyi ve en kötü gün. ‹ › ile ay değişir, **Bugün** bu aya döner." },
          { ui: "▲ ▼", t: "Yön işareti", d: "Kazanç ▲, zarar ▼ ile de gösterilir; yeşil ile kırmızı ayırt edilemese de yön okunur. Fiyat değişimlerinde (izleme listesi, grafik başlığı, Pano) de aynıdır. Bir değerin (KPI'lar, İstatistik satırları) üzerine gelince formülü yazar." },
          { t: "Günün sayfası", d: "Bir güne tıklayınca açılır ve ekrana sığar: günün K/Z'si, R'si, işlemleri, günlük limitin ne kadarının kullanıldığı ve gün sonu bakiyesi; altında o günün işlemleri kart kart. Kart önce okunur: yalnız doldurulmuş alanlar, ders ve not; **Düzenle** (ya da çift tık) onu forma çevirir, değiştirdiğin her alan kaydedilir ve özet hemen güncellenir; **Bitti** ya da Esc okumaya döner. **+ İşlem** o güne işlem ekler; ‹ › önceki/sonraki gün, **← Takvim** geri döner." },
        ],
      },
      { h: "Liste" },
      {
        items: [
          { ui: "Takvim · Liste", t: "Liste", d: "Açık işlemler en üstte, altında en son kapanandan geriye doğru, okumak için bir tablo: tarih (kapandığı an), (bütün hesaplar seçiliyken) hesap, sembol, yön, setup, seans, **R**, **K/Z** ve kurallara uyup uymadığın. Bir satıra tıklamak o işlemin kartını sağda açar; düzenleme kartta yapılır ve her alan değişince kaydedilir (alanın yanında kısa bir **✓ kaydedildi** belirir). Klavyeyle: **↑ ↓** satır seçer, **Enter** kartın ilk alanına geçer, kartta **Esc** tabloya döner." },
          { ui: "+ İşlem", t: "Yeni işlem", d: "Bugünün tarihi ve saatiyle (Türkiye saati) boş bir kart açar. Sembol, yön ve giriş fiyatı girilince kaydedilir." },
          { ui: "Toplam · Breakout 5K geçti · Challenge", t: "Her hesabın kendi Journal'ı", d: "Takvimin üstündeki sekmeler. Her demo ve işlem yazdığın her hesap ayrı bir Journal'dır; sekmesinde durumu (sürüyor, geçti, kaldı) ve K/Z'si yazar. Bakiye, drawdown, limitler ve istatistikler o hesaba göredir; bir firmanın kurallarıyla açılan demoda o firmanın limitleri kullanılır. **Toplam** hepsini birlikte gösterir: K/Z'ler toplanır, çizgisi sıfırdan başlar. Journal, son işlem yaptığın hesapla açılır; tek hesabın varsa sekmeler çıkmaz." },
          { t: "Kart", d: "İşlemin bütün alanları: tarih, saat, hesap, sembol, seans/KZ, yön, setup, üst zaman yönü, lot, risk ($), giriş, stop, TP, çıkış, gece taşındı, K/Z ($, komisyon dahil), kurallara uydum, duygu, hata/ders, not, ekran görüntüsü. Başlığında sonuç (Kazanç/Zarar/BE), R, plan R:R ve risk % kendiliğinden hesaplanır. **✎** elle girdiğin işlemi grafikteki işlem penceresinde açar (sonucu mumlardan bulmak için), **✕** siler; birkaç saniye boyunca bildirimdeki **Geri al** silmeyi geri alır." },
          { t: "Demo işlemleri", d: "Solunda bir çizgiyle görünür. Fiyat, lot, K/Z ve tarih demo hesaptan gelir ve kilitlidir; seans, setup, üst zaman yönü, duygu, ders ve not senin. **✕** işlemi yalnız Journal'dan siler: demonun bakiyesi değişmez, silinenlerin K/Z'si listenin altında tek satırda durur ve toplamlara girer. Biten bir demonun bütün işlemlerini silersen demo Journal'dan çıkar." },
          { t: "Excel", d: "Excel'in Journal sayfasındaki bütün sütunlar (MAE/MFE, bakiye, seriler…) dışa ve içe aktarmada aynen durur; ekranda tablo yalnız işlemleri ayırt eden sütunları gösterir." },
        ],
      },
      { h: "Denemeler" },
      { p: "Demo hesapta bir prop firmasının kurallarıyla başlattığın her aşama burada bir satırdır. Üstte kaçını geçtiğin, kaçında kaldığın, sürenler ve bu denemeleri gerçekten alsaydın ödeyeceğin liste fiyatı durur. Fonlanmış hesaplar geçen ve kalan sayısına girmez; onların kârından sana düşen **Fonlanmıştan kazancın**'dır." },
      {
        items: [
          { t: "Firma bazında", d: "Hangi firmada kaç aşama geçtiğin ve kaldığın, toplam K/Z ve ücretleri." },
          { t: "Geçenler ve kalanlar", d: "İşlem başına risk, günde işlem, kazanma oranı ve stopsuz işlem payı yan yana. İki taraftan da en az üç biten deneme olunca aradaki belirgin farkı cümleyle söyler; daha azında fark şans olabilir." },
          { t: "Neden kaldın", d: "Hangi limitin dolduğu, limitin yarısını tek başına götüren işlemlerin sayısı ve en ağır zararın sembolü." },
          { t: "Bütün denemeler", d: "Her satırdaki çizgi kârın gidişidir: üst kenar hedef, alt kenar toplam zarar limiti, kesik çizgi başlangıç. **İşlemleri** o denemeyi Journal'da, **Grafikte aç** süren demoyu grafikte açar. **Sil** biten bir denemeyi bütün işlemleriyle siler: Denemeler'den, Journal'dan ve Pano'dan kalkar, hiçbir toplama girmez; geri alınamaz." },
        ],
      },
      { h: "İstatistik" },
      { p: "Sayfa **işlem başına beklenen değerle** açılır: işlemlerinin ortalama R'si, altında gerçek değerin %95 ihtimalle içinde olduğu aralık. Aralık sıfırı içeriyorsa sonuç şans da olabilir; sayfa bunu açıkça yazar ve sonuçlar böyle giderse kaç işlem gerektiğini söyler. En az iki R'li işlemden sonra görünür." },
      { p: "Yanında beş sayı: **Net K/Z** (getiriyle), **Kazanma oranı** (K/Z/BE sayısıyla), **Kâr faktörü**, **Toplam R** (işlem başıyla) ve **Maks. drawdown** (limite kalanla). **R dağılımı** kaç işlemin hangi R'de bittiğini gösterir. Dikkat isteyen durum (günlük limit aşıldı, risk hedefini aşan işlem, challenge bitti) hemen altında işaretlenir, hiç katlanmaz." },
      { p: "Kazanma oranı, kâr faktörü ve beklenti R ile hesaplanır; R için stop ya da **Risk ($)** gerekir. Stop'suz kapattığın bir işlemin R'si ve sonucu yoktur: K/Z'si Net K/Z'ye girer ama oranlara girmez. Kartlar bunu **R'siz** diye sayar (\"R'li 19 / 40 işlem\"). Bakiye sıfırın altına inerse drawdown yazılmaz: başlangıç bakiyesi o işlemlere göre küçüktür, Ayarlar'dan düzelt." },
      { p: "En üstte **Bakiye ve drawdown** grafiği: işlem günlerinin gün sonu bakiyesi (başlangıç ve kâr hedefi çizgileriyle), her günün K/Z'si (günlük zarar limiti çizgisiyle) ve zirveden drawdown (drawdown limiti çizgisiyle), aynı zaman ekseninde. Üzerine gelince o günün tarihi, bakiyesi, K/Z'si, drawdown'ı ve işlem sayısı çıkar. Bir işlem bakiyeye kapandığı gün girer ve yalnız K/Z'si yazılıysa değiştirir; grafik için en az iki böyle gün gerekir." },
      { p: "**Fonlanmış hesap kazancı**, fonlanmış hesabın varsa grafiklerin üstünde durur: kârından firmanın kurallarıyla sana düşen, yani alınan ödemeler ve hesapta bekleyen payın. Yanında sıradaki ödemenin koşulları, altında alınan ödemeler. **Toplam** sekmesinde bütün fonlanmış hesapların kazancı birlikte yazar. Kapanan hesapta bekleyen pay ödenmez, alınan ödemeler sende kalır." },
      { p: "**Ayrıntılar** (tıklayınca açılır, açık kaldığını hatırlar): seçili hesap için performans (kazanma oranı, ortalama kazanç/zarar, beklenti, toplam R, kâr faktörü, seriler, kurallara uyunca ve bozunca kazanma oranı), hesap durumu (bakiye, getiri, kâr hedefine kalan, maks. drawdown, drawdown limitine kalan, en kötü gün, ortalama risk, durum) ve seans, sembol, setup, gün ve yön bazında kırılımlar." },
      { h: "Ayarlar" },
      { p: "Sağ üstteki çark açar. Değişiklikler kendiliğinden kaydedilir: sayı alanı kutudan çıkınca, liste ve maliyet değiştiği anda (✓ Kaydedildi). **Hesap ve kurallar**: başlangıç bakiyesi, işlem başı risk hedefi, günlük zarar ve toplam drawdown limitleri, kâr hedefi. Bunlar her hesaba ayrı ayrı uygulanır; Demo hesap yalnız başlangıç bakiyesinde kendi başlangıcını kullanır; **Gelişmiş** altında breakeven eşiği ve fiyatsız işlem maliyeti. **Seçenek listeleri** (hesap, sembol, seans, setup, duygu, giriş TF, kural sürümü) etiket olarak: yazıp Enter ile eklenir, × ile çıkar. **Sembol maliyetleri** bir tablo: sembol ve değer yazıp **Ekle**; satırdaki değeri değiştirmek kaydeder, × siler. **Hazır setler** bir yöntemin adlarını Setup listesine tek dokunuşla ekler: Genel, Destek-direnç, İndikatör, SMC, ICT, Fibonacci. Birkaçı birden açık olabilir; Genel ve ICT seans adlarını da getirir. Kapatınca yalnız o setin kullanılmayan adları çıkar: kendi yazdıkların ve işlemlerinde geçenler kalır." },
      { h: "Backtest" },
      { p: "Replay (geri oynatma) işlemlerin, Journal'dan ayrı bir defterde. Liste en yenisi üstte: tarih, sembol, setup, seans, **kural sürümü**, **örneklem**, **net R** ve **MFE**; satırda **!** varsa o işlemde bir sorun vardır. Satıra tıklamak kartını açar. Grafikte geri oynatma açıkken **İşlem kaydet** ile kaydettiğin işlem buraya düşer; **+ İşlem** ile elle de eklenir. Fiyat girmeden yalnız **Manuel R** ile de kaydedilebilir." },
      {
        items: [
          { t: "Kart", d: "Tarih, saat, sembol, seans/KZ, yön, setup, üst zaman yönü, giriş TF, **kural sürümü** (v1, v2…), **örneklem** (Geliştirme ya da Kör test), giriş, stop, TP, çıkış, manuel R, **MFE (R)** (stop vurulana kadar, en geç gün sonu, lehine gidilen en uzak nokta), tüm kurallar sağlandı mı, ekran görüntüsü, not." },
          { t: "Hesaplananlar", d: "Plan R:R, **brüt R** (manuel R ya da fiyattan), **maliyet (R)** (Ayarlar'daki sembol maliyeti ÷ stop mesafesi; fiyatsız işlemde ve maliyeti tanımsız sembolde **fiyatsız işlem maliyeti**), **net R**, sonuç, kümülatif net R, drawdown (R), seriler, challenge simülasyonunun deneme no, deneme ve gün K/Z yüzdesi ve **Geçti/Kaldı**." },
          { t: "Kontrol", d: "Satırda bir sorun varsa **!** çıkar, üzerine gelince ne olduğunu yazar: stop ya da TP yanlış tarafta, sonuç eksik, MFE sonuçtan küçük, MFE eksik, sürüm/örneklem eksik, sembol maliyeti yok. Boş değilse satırı düzelt." },
        ],
      },
      { h: "Excel'den al" },
      {
        items: [
          { ui: "Excel ▾ · Excel'e aktar", t: "Dışa aktarma", d: "Journal, Backtest ve Ayarlar'ı Trade_Journal düzeninde bir Excel dosyası olarak indirir (**Trade_Journal_tarih.xlsx**). Tarih ve saat gerçek Excel tarihidir; Sonuç R ve Sonuç değer olarak yazılır. Dosya **Excel'den al** ile geri okunabilir: hiçbir işlem ikinci kez eklenmez." },
          { ui: "Excel ▾ · Excel'den al…", t: "İçe aktarma", d: "Trade_Journal Excel dosyasını (.xlsx, en fazla 10 MB) seçersin; önce ne bulduğunu gösterir: **Journal** ve **Backtest** sayfalarında kaç yeni işlem var, kaçı zaten kayıtlı, hangi satır neden okunamadı. **İçe aktar** deyince yeni işlemlerin hepsi birlikte kaydedilir." },
          { t: "Sütunlar", d: "Başlık adına göre bulunur, sırası önemli değil. Gri (hesaplanan) sütunlar okunmaz, terminal yeniden hesaplar. Tarih ve saat Türkiye saatidir; dosyada çıkış saati olmadığından çıkış giriş saatine yazılır. Şablonun **ÖRNEK SATIR** notlu satırı atlanır." },
          { t: "Tekrar aktarmak", d: "Aynı dosyayı büyüdükçe yeniden seçebilirsin: zaten kayıtlı işlemler (aynı defter, sembol, yön, dakika ve fiyatlar) ikinci kez eklenmez." },
          { t: "Ayarlar", d: "İstersen **Ayarlar sayfasını da al** ile bakiye, kurallar, listeler ve sembol maliyetleri dosyadakilerle değişir; işaretlemezsen ayarlara dokunulmaz." },
        ],
      },
      { h: "Backtest › Analiz" },
      { p: "Backtest'in **Analiz** yüzü. Önce hüküm: son kural sürümünün kenarı **kanıtlandı mı**. Kör test işlemi varsa ona göre, yoksa bütün işlemlere göre (o zaman daha iyimser olduğu yazılır); 30 işleme kadar \"Henüz kanıtlanmadı\" ve ilerleme çubuğu. Altında üç bilgi: **En iyi hedef**, **Challenge** (geçen / biten deneme) ve **Maliyetin payı**. Dört tablo **Ayrıntılar** altında:" },
      {
        items: [
          { t: "1) Güvenilirlik", d: "Tümü, Geliştirme, Kör test, kurallara uyulan ve uyulmayan işlemler ve her kural sürümü için: işlem sayısı, kazanma oranı, ortalama ve toplam net R, kâr faktörü, standart sapma, **t** ve **%95 alt sınır**. **Karar**: 30 işlemden azsa \"Az örnek\"; alt sınır 0'ın üstündeyse \"Anlamlı pozitif kenar\"; ortalama pozitif ama alt sınır değilse \"Pozitif ama şans olabilir\"; değilse \"Kenar yok\". Asıl karar **Kör test** satırına göre verilir." },
          { t: "2) TP simülasyonu", d: "MFE girilen işlemler 1R, 1.5R, 2R, 2.5R, 3R, 4R ve 5R hedeflerle yeniden oynanır: MFE hedefe ulaştıysa +hedef, ulaşmadıysa −1R; maliyet düşülür. En iyi hedef yeşil; gerçekleşen sonuçla farkı yanında." },
          { t: "3) Challenge simülasyonu", d: "Backtest sırasıyla Ayarlar'daki risk ve kurallarla oynanır: kâr hedefine ulaşınca **Geçti**, toplam ya da günlük limite değince **Kaldı**, sonraki işlem yeni deneme başlatır. Deneme sayısı, geçen, kalan, süren, geçme oranı ve deneme başına işlem." },
          { t: "4) Maliyet etkisi", d: "Ortalama brüt R, maliyet ve net R; maliyetin brüt beklentiden yediği pay." },
        ],
      },
      { tip: "Kuralları başlamadan yaz ve sürüm ver; önce Geliştirme dönemi, kurallar donunca hiç bakmadığın aylarda Kör test. Kazananları değil HER setup'ı kaydet; atladığın zararlı işlemler beklentiyi şişirir. Forward teste geçiş: Kör test ≥ 30 işlem ve %95 alt sınır > 0." },
    ],
  },

  {
    id: "geri-oynatma",
    title: "Geri oynatma",
    lead: "Bir setup'ı sonucunu bilmeden yeniden okumak, istersen o anda işlem denemek için: grafiğin sağ tarafı gizlenir, barları tek tek açarsın.",
    blocks: [
      {
        steps: [
          "Grafiği incelemek istediğin yere kaydır.",
          "Araç çubuğunda geri oynatma düğmesine (çift sola ok) bas: ekranın sağ kenarındaki bardan sonrası gizlenir.",
          "**→** ile bir bar ileri, **←** ile bir bar geri git.",
          "Girmek istediğin anda **SAT** ya da **AL**'a bas (Demo hesap açık olmalı): işlem ekrandaki son barın kapanışından açılır. **J** ile (ya da **İşlem**) elle de kaydedebilirsin.",
          "Çıkmak için **Esc**, aynı düğme ya da paneldeki **Bitir**. Açtığın işlemler geri oynatma defterine (Journal › Backtest) yazılsın mı diye sorulur.",
        ],
      },
      { h: "Geçmişte işlem denemek" },
      {
        items: [
          { t: "Hangi fiyattan", d: "Piyasa emri ve **Kapat**, ekrandaki son barın kapanışından işler; alış satış farkı yoktur. Komisyon ve kaldıraç, seçili demonunki kadardır." },
          { t: "SL, TP ve bekleyen emirler", d: "Her yeni barda denenir. İkisine de değen barda SL sayılır; bar seviyenin ötesinde açıldıysa açılış fiyatından kapanır." },
          { t: "Geri gitmek", d: "**←** o bardan sonra yaptıklarını geri alır: açtığın işlem kalkar, kapanan yeniden açılır." },
          { t: "Hangi hesapla", d: "Seçili demonun bakiyesiyle başlar, demonun kendisi değişmez. Sembolü ya da periyodu değiştirmek denemeyi bitirir; sayfayı yenilersen kaydedilmemiş işlemler kaybolur." },
        ],
      },
      { warn: "Geri oynatma sürerken canlı barlar ve geçmiş yükleme durur. Göstergeler yalnız açılmış barlarla hesaplanır, geleceği görmezler." },
    ],
  },

  {
    id: "kayitli",
    title: "Kayıtlı grafikler",
    lead: "Bir analizi, o anki görüntüsü ve çizimleriyle saklamak için.",
    blocks: [
      { h: "Kaydetmek" },
      {
        steps: [
          "Grafikte araç çubuğunun sağındaki kamera düğmesine bas.",
          "Önizlemeye bak; **İsim**, **Not** (ne gördün, tezin neydi) ve **Etiketler** (virgülle: fvg, ob, killzone) yaz.",
          "**Kaydet**'e bas.",
        ],
      },
      { p: "Kayda o an ekranda görünen çizimler ve görünen zaman aralığı yazılır. Gizlediğin ya da başka periyotlara ait çizimler kayda girmez." },
      { h: "Kayıtlı grafikler sayfası" },
      {
        items: [
          { ui: "Ara", t: "Arama", d: "İsimde, notta, etiketlerde ve sembolde arar." },
          { t: "Kart", d: "Resim, isim, sembol, periyot, ne zaman kaydedildiği ve etiketler. Karta tıklamak ayrıntı penceresini açar." },
          { ui: "Aç", t: "Aç", d: "Kaydı canlı grafikte açar." },
          { ui: "Düzenle", t: "Düzenle", d: "İsmi, notu ve etiketleri değiştirir." },
          { ui: "Sil", t: "Sil", d: "Kaydı onay aldıktan sonra siler." },
          { t: "Ayrıntı penceresi", d: "Büyük resim, kaydedilen zaman aralığı ve **o aralıkta çıkmış haberler**. Buradan da **Canlı grafikte aç**, **Kaydet** ve **Sil**." },
        ],
      },
      { h: "Kayıtlı görünüm" },
      { p: "Bir kaydı açınca grafik kaydın sembolü, periyodu ve zaman aralığıyla, **kaydettiğin andaki çizimlerle** açılır; üstte “Kayıtlı görünüm · isim · tarih” bandı belirir. Bu görünüm salt okunurdur: çizimler değiştirilemez, yeni çizim yapılamaz. Ama bir çizimi **⌘C** ile kopyalayıp canlı grafiğe yapıştırabilirsin. Banttaki **Canlı çizimlere dön** ya da başka bir sembole geçmek canlı çizimlerini geri getirir; periyot değiştirmek kayıtlı görünümü kapatmaz." },
    ],
  },

  {
    id: "chartgo",
    title: "ChartGo",
    lead: "ChartGo canlı grafiğin ta kendisidir; farkı çizim alanı ve üstüne çizilen ICT okumasıdır. Düğme yok: tek görünüm. Senin canlı grafikteki çizimlerin ayrı saklanır ve karışmaz.",
    blocks: [
      { h: "Ne çizilir" },
      { p: "Grafiğin kendi periyodunda, TradingView göstergesi gibi ince ve soluk, her nesne ICT'nin kendi tanımıyla (ICT 2022 mentorluğu). Her türden yalnız fiyata en yakın olan çizilir, biri yukarıda biri aşağıda; biten ve uzaktakiler çizilmez. Seviyelerin adları son barın sağında, anahtar seviyelerle aynı sütunda yazar (seans tablosunun altına düşen ad tablonun soluna geçer); mumların üstünde yalnız MSS, BOS ve süpürme adları kalır." },
      {
        items: [
          { ui: "FVG · CE", t: "FVG ve CE", d: "Üç mumluk boşluk, biri yukarıda biri aşağıda; kapanışla delinen **IFVG** kesik çerçeveyle. İçindeki noktalı çizgi **CE**, boşluğun ortası. Kriptoda ölçüldü: CE, kenardan daha sık tepki verir (zayıf destek/direnç)." },
          { ui: "EQH · ITH", t: "Likidite", d: "ICT'nin adını koyduğu likidite: **EQH/EQL** eşit tepeler/dipler (iki kısa vadeli swing 0.1 ATR içinde, arada alınmamış), **ITH/ITL** iki yanında daha alçak (yüksek) kısa vadeli swing olan tepe (dip). Alınmamış olanlardan en yakını, biri yukarıda biri aşağıda. Kriptoda ölçüldü: değince rastgele bir seviyeden **daha sık kırılır**; dönüş beklemek yanıltır." },
          { ui: "×", t: "Süpürme", d: "Bugün alınıp aynı barda geri kapanılan likidite, son ikisi: fitilin ucunda turuncu çarpı. Sonrası tek başına yön söylemez." },
          { ui: "MSS", t: "MSS", d: "Yalnız ICT'nin şartları birlikteyse: önce likidite alınır (üst periyodun swing'i, önceki gün/hafta tepe-dibi, forex'te Asya/Londra aralığı), sonra en geç 12 bar içinde, alıma giden bacağın başladığı kısa vadeli swing **kapanışla** kırılır ve bacakta gövdesi en az 1 ATR mum vardır (displacement). Şartı sağlamayan kırılım MSS diye yazılmaz." },
          { ui: "BOS", t: "BOS", d: "Trend yönünde son yapı kırılımı (ayarlardaki swing gücüyle). Kriptoda ölçüldü: sonrası devamdan çok hafif geri dönüş." },
          { ui: "OB · MT", t: "Order block", d: "Displacement'lı bir kırılımdan önce, bacağın başındaki karşı renkli mum dizisi. ICT'nin işlem yaptığı iki çizgi çizilir: **OB** dizinin ilk açılışı, **MT** (mean threshold) gövdelerin ortası; fiyatın iki yanında birer tane, kapanışla delinene kadar. Kriptoda ölçüldü: MT ve açılış, rastgele bir seviyeden daha sık tutar; bloğun tamamı tutmaz." },
          { ui: "OTE", t: "OTE", d: "1 saat ve üstünde: son displacement'lı bacağın %62–79 geri çekilme bölgesi, bacağın başı aşılana kadar. Kriptoda 1 saatlikte rastgeleden daha sık tutar; altında fark yok, çizilmez." },
        ],
      },
      { h: "ICT satırı" },
      { p: "Sol üstte, bilgi satırının altında, bir gösterge satırı gibi: **ICT ↑ 1w · premium %69** — yön, yönün periyodu ve fiyatın aralıktaki yeri, yönün renginde. Üstüne gelince ipucunda okumanın tamamı: **Neden** (yön periyodunun son kırılımı ve zamanı), **Geçersiz** (yönü çevirecek kapanış), **Kapanış** (okunan mumların kapanışına kalan süre) ve çizilenlerin listesi. Göz ve dişli, imleç satırın üstündeyken görünür." },
      {
        items: [
          { ui: "svg:eye", t: "Gizle / göster", d: "ICT çizimlerini kaldırır; satır kalır, soluklaşır. Yeniden basınca geri gelir; seçim hatırlanır." },
          { ui: "svg:gear", t: "ICT ayarları", d: "BOS swing gücü, günlük swing, en küçük FVG ve hareket mumu eşiği; FVG, BOS ve yönü etkiler. MSS, likidite, order block ve OTE ICT'nin tanımıyla sabittir. **Varsayılan** ilk ayarlara döner." },
        ],
      },
      { tip: "Bunlar sinyal değil, ICT'nin terimleriyle grafiğin okumasıdır. Kör testlerde formasyonlar (süpürme → MSS → FVG gibi) tek başına kenar vermedi; o yüzden işlem önerisi çizilmez." },
    ],
  },

  {
    id: "haberler",
    title: "Haberler",
    lead: "Piyasayı oynatan haberler, kaynaklarına göre süzülebilir.",
    blocks: [
      {
        items: [
          { t: "Kaynaklar", d: "Kaynaklar dört grupta: **Birincil kaynak** (kurumların kendi duyuruları), **Piyasa masası**, **Ajans** ve **Kripto**. Kutularla kaynak seçersin; grup başlığındaki **Tümünü seç / Tümünü kaldır** o grubun hepsini birden değiştirir. Yandaki sayı kaynaktaki haber sayısıdır. Sayı artmıyorsa sebebi yazar: **kapalı** (kaynaktan yeni başlık çekilmiyor) ya da **⚠ erişim yok** (kaynak otomatik okuyuculara izin vermiyor; 6 saatte bir yeniden denenir)." },
          { ui: "↻", t: "Yenile", d: "Kaynakları hemen yeniden tarar." },
          { ui: "Başlıkta ara…", t: "Arama", d: "Başlıklarda arar." },
          { ui: "☐", t: "Yalnız favoriler", d: "Yalnız yıldızladığın haberleri gösterir." },
          { ui: "Hepsi ▾", t: "Sembol", d: "Bir sembolle ilgili haberleri gösterir." },
          { t: "Haftanın takvimi", d: "Geniş ekranda başlıkların yanında: bugünden hafta sonuna orta ve yüksek etkili haberler, beklenti ve önceki değerleriyle, takip ettiğin para birimlerinden. Dar ekranda üst çubuktaki geri sayıma dokun." },
          { t: "Birincil şerit", d: "Her birincil kaynağın en son duyurusu, en üstte ve sabit sırada. Bu kurumlar ayda birkaç duyuru yapar ama piyasayı en çok onlar oynatır; zaman sırasında kaybolmasınlar diye ayrı dururlar." },
          { t: "Gündemdeki semboller", d: "Son 7 günde en az 5 haberde geçen, izleme listende olmayan semboller. **Ekle** sembolü listene ekler." },
          { t: "Haber satırı", d: "Ne kadar önce yayımlandığı (üzerine gelince tam tarih), başlık (tıklayınca kaynağında açılır), özet, kaynak ve haberde geçen semboller. Sembol rozetine tıklamak o sembolün grafiğini açar." },
          { ui: "☆", t: "Favori", d: "Haberi favorilere ekler ya da çıkarır." },
        ],
      },
      { p: "Liste önce en yeni 100 başlıkla gelir, sonuna kaydırdıkça 100'er 100'er devam eder; sayının yanındaki **+** daha eskisi olduğunu söyler. Yüklenirken satırların yerinde gri çubuklar ve sayının yerinde **yükleniyor…** durur. Sayfa açıkken yeni haberler gelince liste kendiliğinden yenilenir; kaydırıp açtığın başlıklar (500'e kadar) yerinde kalır." },
    ],
  },

  {
    id: "takvim",
    title: "Ekonomik takvim ve haber penceresi",
    lead: "Prop firmaların çoğu yüksek etkili (kırmızı) haberin birkaç dakika öncesinde ve sonrasında işlem açmayı yasaklar. Terminal haftanın takvimini indirir, bir sonraki haberi üst çubukta geri sayar, zamanı gelince sayfada ve Telegram'da haber verir ve haberleri grafikte gösterir.",
    blocks: [
      { h: "Geri sayım" },
      {
        items: [
          { ui: "● USD CPI 2 sa 14 dk", t: "Sıradaki haber", d: "Gri nokta: yaklaşan önemli haber yok. Kırmızı nokta: sıradaki haber yüksek etkili; turuncu nokta: orta etkili (yalnız ⚙ ayarlarında **orta ve yüksek** seçiliyse). Aynı dakikadaki birden çok haber tek satırda **+2** gibi sayılır." },
          { ui: "sarı", t: "Uyarı süresi", d: "Haberden **Uyarı** ayarı kadar önce hap sarıya döner; sayfada bir bildirim ve ses, **Telefona** açıksa Telegram'a ya da bildirim açtığın cihazlara bir mesaj gelir." },
          { ui: "⛔ −0:42", t: "Yasak penceresi", d: "Haberden önceki ve sonraki birkaç dakika (varsayılan ±2 dk). Hap kırmızı yanıp söner; önce habere, yayımlandıktan sonra pencerenin bitişine kalan süreyi sayar. Bu sürede yeni işlem açma." },
        ],
      },
      { h: "Takvim penceresi" },
      {
        items: [
          { t: "Günler", d: "Haftanın olayları gün gün, grafiğin saat dilimine göre. Bugün vurgulanır, geçmiş olaylar soluk durur, sıradaki haber vurgulanır ve yanında geri sayım vardır." },
          { t: "Satır", d: "Saat, etki rengi (kırmızı = yüksek, turuncu = orta, sarı = düşük, gri = tatil), para birimi, olayın adı (tıklayınca ForexFactory'de açılır) ve **T** tahmin, **Ö** önceki değer. Saati belli olmayan olaylar **gün boyu** ya da **belirsiz** yazar ve geri sayılmaz." },
          { ui: "Yüksek · Orta ve yüksek · Hepsi", t: "Etki süzgeci", d: "Listede hangi etki düzeyinin görüneceği. Yalnız listeyi değiştirir; geri sayımı ve uyarıları ⚙ ayarları belirler." },
          { ui: "Hepsi · USD · EUR…", t: "Para birimleri", d: "Hangi ülkelerin haberleri senin için önemli. Seçimin listeyi, geri sayımı, uyarıları ve grafikteki çizgileri birlikte belirler. **Hepsi** her para birimini sayar; IMF, G20 gibi tüm piyasaları ilgilendiren olaylar her seçimde görünür. Başlangıçta USD, EUR ve GBP seçilidir." },
        ],
      },
      { h: "Ayarlar (⚙)" },
      {
        items: [
          { ui: "Geri sayım", t: "Etki düzeyi", d: "**yalnız kırmızı** ya da **kırmızı + turuncu**: hangi haberler geri sayılır, uyarılır ve grafikte çizilir." },
          { ui: "Uyarı", t: "Uyarı süresi", d: "Haberden ne kadar önce haber verilsin: kapalı, 5, 10, 15, 30 dakika ya da 1 saat. Başlangıçta 15 dakika." },
          { ui: "Yasak penceresi", t: "Haber penceresi", d: "Haberin iki yanında işlem açılmaması gereken süre. FTMO ve çoğu firma ±2 dakika der; kendi firmanın kuralını seç." },
          { ui: "☐ Telefona", t: "Telefona uyarı", d: "Uyarı Telegram'a ve bildirim açtığın cihazlara da gönderilir. Aynı dakikadaki haberler tek mesajda gelir; mesajda tahmin, önceki değer ve işlem açmaman gereken saat aralığı yazar. Sana mı gruba mı gideceğini Alarmlar penceresindeki Telegram tablosu belirler. Ne Telegram bağlıysa ne de bir cihazda bildirim açıksa (Alarmlar → **Telegram'ı bağla** ya da **Bu cihaza bildirim aç**) kutu soluktur." },
          { ui: "☐ Grafikte işaret", t: "Grafikte haberler", d: "Gün içi grafiklerde (4 saatlik ve altı) her haberin anına, TradingView'deki gibi grafiğin altına ülkenin yuvarlak bayrağı (kırmızı halka yüksek, turuncu orta etki; aynı anda birden çok para birimi varsa bayraklar üst üste) ve yasak penceresine en altta ince bir şerit çizilir; mumların üstünde çizgi kalmaz. Bayrakları göstermeyen sistemlerde (Windows) para biriminin kodu yazar. İmleç bayrağın üstüne gelince haberin saati ve adı alt çubukta yazar. Bayraklar gelecekteki haberler için de, son mumun sağında görünür." },
        ],
      },
      { tip: "Takvim ForexFactory'den saatte bir indirilir. Kaynak haftalık yayımlar: gelecek haftanın takvimi pazar günü gelir, o yüzden cuma akşamı pazartesinin haberleri henüz görünmez." },
    ],
  },

  {
    id: "prop-bekci",
    title: "Prop bekçisi (günlük zarar)",
    lead: "Kullandığın hesabın firmanın günlük ve toplam zarar tabanlarına ne kadar uzak olduğunu anlık gösterir. Seçili demon bir firmanın kurallarıyla sürüyorsa onu izler: demoda ne kaybettiysen kalandan düşer. Firmadaki gerçek hesabını izliyorsan bakiye, platformdan okuyup girdiğin bakiyedir; sonra kapanan işlemler Journal'dan kendiliğinden eklenir, açık işlemler canlı fiyatla değerlenir. İkisi birden varsa en son kurduğun, başlattığın ya da seçtiğin görünür. Panelde bir değerin üzerine gelince formülü, o anki sayılarla yazar (örneğin kalan = net değer − taban).",
    blocks: [
      { h: "Kurmak" },
      {
        steps: [
          "Üst çubukta kalkan simgeli **Prop**'a bas ve **Firma**'nı seç. Firmalar türüne göre ayrılmıştır: forex ve CFD, kripto, vadeli.",
          "**Program** listesi yalnız o firmanınkileri gösterir (il seçince ilçelerin gelmesi gibi); adının yanında kâr hedefi yazar. Sonra **Aşama** ve **Boyut**'u seç: hedef, limitler ve sıfırlama saati kendiliğinden gelir.",
          "Nerede işlem yapacağını seç. **Demo başlat** bu kurallarla, temiz bakiyeyle bir demo açar ve seni grafiğe götürür; aşağısı gerekmez.",
          "**Gerçek hesabımı izle** firmadaki hesabın içindir: **Güncel bakiye** hesabın boyutuyla dolu gelir. Hesabın yeni değilse platformda gördüğünü yaz; takipli limitte **Bu hesapta daha önce işlem yaptım** altından en yüksek bakiyeni de gir. **Takibi başlat**.",
          "Firman listede yoksa listenin sonundaki **Listede yok, kuralları ben gireceğim**'i seç.",
          "İşlemlerini **J** ile, **lot** girerek günlüğe kaydet: açık işlemler canlı fiyatla değerlenir, kapattıkların bakiyeye eklenir.",
        ],
      },
      { h: "Panel" },
      {
        items: [
          { ui: "Demo · Gerçek hesap", t: "Hangi hesap", d: "İkisi birden varsa panelin üstünde çıkar. Seçtiğin hesap hem panelde hem üst çubukta hem Pano'daki **Prop hesabı** kartında gösterilir; başlığın altında hangisi olduğu yazar." },
          { t: "Çubuk", d: "Sol ucu kaldığın, sağ ucu geçtiğin bakiye, üstündeki çizgi başladığın yer. Başlangıçtan bu yana kazandığın yeşil, kaybettiğin kırmızı dolar; sarı çentik bugünün limitidir. Üstünde başlangıçtan beri kazandığın ve net değerin (bakiye + açık işlemlerin canlı kâr/zararı) yazar." },
          { t: "… kaybedersen kalırsın", d: "Yakın olan limite kalan; hangisi olduğu altında yazar. **Günlük limit** gün başındaki bakiyeden, **toplam limit** başlangıçtan ölçülür; takipli toplam limit kâr ettikçe yükselir. Yarısı kalınca sarı, beşte biri kalınca kırmızı olur. Net değer tabanın altına inerse **İHLAL**; firma bu limitte hesabı kapatmayıp yalnız günü durduruyorsa **BUGÜN DUR**." },
          { t: "… kazanırsan geçersin", d: "Hedefe kalan; açık işlemle birlikte oynar. Demoda hedef, açık işlemler kapanınca sayılır; firma en az gün de istiyorsa kaçının dolduğu altında yazar." },
          { t: "Stoplar vurursa", d: "Açık pozisyonların hepsi stop olsa yakın limite ne kalır. Stopsuz pozisyon varsa uyarır: zararı sınırsızdır." },
          { t: "Uzak limit · Prop gününde kapanan · Bakiye", d: "İki limitten uzak olana kalan, firmanın gününde kapanan işlemlerin toplamı ve kapanmış işlemlerle bakiyen. Bir sayının üstüne gelince nasıl hesaplandığı çıkar." },
          { t: "Pozisyonlar", d: "Demoda açık işlemlerin; gerçek hesapta Journal'da açık duran, lotu yazılı işlemler: sembol, yön, lot, giriş ve canlı kâr/zarar." },
          { ui: "Bakiye", t: "Bakiyeyi güncelle", d: "Platformdaki bakiyeyi yeniden yaz. Yeni bakiye, o ana kadar kapanan işlemleri zaten içerir; gün başı bakiyesi aynı gün içinde değişmez." },
          { t: "Hesabı değiştir · Kuralları düzenle", d: "**Bakiye**'nin içinde. Başka bir hesaba geçmek firma seçimine döner; daha önce kurdukların **Kayıtlı profillerin** arasında durur. **Hesabı kaldır** yalnız takibi kapatır." },
          { ui: "Faz 2'ye geçtim", t: "Sonraki aşama", d: "**Bakiye**'nin içinde, hedefe ulaşınca panelde de çıkar. Aynı programın bir sonraki aşamasını aynı boyutla açar, bakiye baştan başlar; son aşamadan sonra **Fonlandım** olur." },
          { t: "Gün dönümü", d: "Firmanın sıfırlama saati gelince gün başı bakiyesi o anki bakiye olur; gün sonu takipli limitte zirve de ona yükselir. Hiçbir şey yapman gerekmez." },
          { ui: "Bu kurallarla demo başlat", t: "Aynı kurallar demoda", d: "Panelin altında. İzlenen hesabın kurallarıyla temiz bir demo açar; demo işlemleri izlenen gerçek hesaba sayılmaz." },
          { t: "Uyarılar", d: "Günlük limitin %50'si, %80'i ve tamamı kullanıldığında sayfada bildirim ve ses. Her eşik günde bir kez. Demon ile gerçek hesabın birlikteyse, o an görünmeyenin uyarısı da gelir." },
        ],
      },
      { warn: "Geri oynatmada kaydedilen işlemler hesaba girmez: kaydı girişinden bir günden daha sonra yapılan işlem geçmişte alınmış sayılır. Lotsuz işlemler paraya çevrilemez ve panelde ayrıca sayılır. Gerçek rakamlar firmanın panelidir; burası onun canlı tahminidir." },
    ],
  },

  {
    id: "gunluk",
    title: "İşlem günlüğü",
    lead: "İşlemlerini R cinsinden kaydedip ölçmek için. **R**, stopa kadar olan risktir: 1R kazanmak, riske ettiğin kadar kazanmak demektir.",
    blocks: [
      { h: "İşlem kaydetmek" },
      { p: "Grafikte **J** ya da **İşlem**. Journal'da bir işlemin **✎** düğmesi aynı pencereyi o işlemle açar (sonucu mumlardan bulmak için). Pencerenin alanları:" },
      {
        items: [
          { ui: "SEMBOL", t: "Sembol", d: "Yaz ve listeden seç. Yanında sözleşme bilgileri görünür: sözleşme büyüklüğü, pip, lot aralığı, para birimi ve kaldıraç." },
          { ui: "tf", t: "Periyot", d: "İşlemi hangi periyotta aldığın." },
          { ui: "SAT · AL", t: "Yön", d: "Short ya da long. Pencere canlı grafikten açıldıysa düğmelerin altında satış ve alış fiyatları yazar; long'da giriş alış fiyatından gelir." },
          { t: "Giriş · Stop (SL) · Hedef (TP)", d: "Fiyat seviyeleri. Stop ve hedef isteğe bağlıdır ama stop girilmezse işlem R ile puanlanamaz. Stop yanlış taraftaysa pencere uyarır." },
          { t: "Giriş zamanı", d: "Saniyesine kadar." },
          { t: "Pozisyon büyüklüğü", d: "Açılır bölüm. **Riskten lot hesapla** seçiliyken hesap bakiyesi, risk yüzdesi ve stoptan lotu hesaplar; **Lotu ben gireyim** seçiliyken lotu sen yazarsın, lot kutusundaki **−** ve **+** lot adımı kadar değiştirir. Stop ve hedefi fiyat yerine pip mesafesiyle de girebilirsin. Altta stop mesafesi, pip değeri, risk tutarı, kâr ve R:R, nominal değer ve teminat görünür. Hesap para birimine çevirmek için gereken kur alınamazsa uyarır. Prop hesabı kuruluysa bakiye alanı canlı net değerle dolar (sen yazmadıysan)." },
          { ui: "Limitten %38", t: "Limitten", d: "Gerçek prop hesabını izliyorsan: bu stop vurursa, firmanın bugün (ya da toplamda) hâlâ izin verdiği zararın yüzde kaçını harcar. **AŞAR** yazıyorsa bu stop tek başına hesabı kapatır." },
          { t: "Setup", d: "Örneğin FVG, Order block, BOS. Daha önce yazdıkların öneri olarak gelir; günlükteki dağılım tablosu bu alana göre gruplar." },
          { t: "Not", d: "Neden girdiğin, ne öğrendiğin." },
          { ui: "▶ İşlemi ileri sar", t: "İleri sar", d: "Girişten sonraki mumları tarar: stop mu hedef mi önce geldi, çıkış fiyatı ve zamanı neydi, işlem sırasında gördüğün en kötü fiyat (MAE) neydi, hepsini bulur. Sembol, giriş zamanı, giriş fiyatı ve stop gerekir." },
          { t: "Sonucu elle gir", d: "Açılır bölüm: sonuç (**Açık**, **Hedefte kapandı**, **Stop oldu**, **Elle kapatıldı**), çıkış fiyatı ve zamanı, en kötü fiyat (MAE)." },
        ],
      },
    ],
  },

  {
    id: "prop",
    title: "Prop firma profilleri",
    lead: "Prop hesabının kuralları. Üst çubuktaki **Prop** panelinden yönetilir: hesabı kurarken firma seçilir, **+ Yeni profil** ve **Düzenle** oradadır.",
    blocks: [
      {
        items: [
          { ui: "+ Yeni profil", t: "Profil eklemek", d: "Profil penceresini açar. **Düzenle** seçili profili açar; pencerede **Sil** de vardır." },
          { t: "Firma ve program", d: "Önce firmayı, sonra o firmanın programını seç; adı ve bütün kuralları dolar, kurallar altta tek satır olarak özetlenir, alanlar **Kuralları düzenle** altında katlı durur. Firma seçmezsen kurallar sana kalır." },
          { t: "Aşama ve boyut", d: "Değerlendirmenin hangi fazında olduğunu ve hesabın büyüklüğünü seç: hedef, asgari gün ve başlangıç bakiyesi ona göre değişir; bazı firmalarda limitler de boyuta göre sıkılaşır. Boyutun altındaki tutar firmanın **liste ücretidir**, indirimler hariç." },
          { t: "Kaynak satırı", d: "Ücretin tek sefer mi aylık mı olduğunu, kuralların hangi sayfadan ve ne zaman okunduğunu yazar; firmanın yazmadığı bir şey varsayıldıysa onu da söyler. Firmaların sayfaları her gün yeniden okunur: sayılar hâlâ aynıysa son kontrol günü eklenir, firma sayfasını değiştirdiyse sayıların eskimiş olabileceği yazılır. Firmalar kurallarını değiştirebilir; geçerli olan her zaman firmanın kendi panelidir." },
          { t: "Kâr hedefi (%)", d: "Geçmen gereken kâr. 0 = hedef yok (fonlanmış hesap)." },
          { t: "Günlük zarar limiti (%)", d: "Bir günde kaybedebileceğin en fazla tutar. **Sıfırlama saati** ve **saat dilimi** günün ne zaman başladığını belirler. **O günün açılış bakiyesinin yüzdesi** seçiliyse tutar her gün yeniden hesaplanır, değilse başlangıç bakiyesinden gelir. **Hesap kapanmaz, yalnız o gün işlem durur** seçiliyse limite değmek ihlal sayılmaz." },
          { t: "Toplam zarar limiti (%)", d: "Hesabın toplamda düşebileceği en alt sınır." },
          { t: "Düşüş türü", d: "**Statik**: başlangıç bakiyesinden ölçülür. **Gün sonu takipli**: en yüksek gün sonu bakiyesini izler. **Bakiye takipli**: en yüksek kapanan bakiyeyi, işlem kapanır kapanmaz izler. **Anlık takipli**: açık kâr dahil en yüksek net değeri anında izler. **Takip başlangıç bakiyesinde dursun** seçiliyse takip eden limit başlangıç bakiyesine ulaşınca orada sabitlenir." },
          { t: "Asgari işlem günü", d: "Pozisyon açman gereken en az gün sayısı." },
          { t: "Asgari kârlı gün ve eşik", d: "En az kaç günün, başlangıç bakiyesinin en az yüzde kaçı kadar kârla kapanması gerektiği." },
          { t: "Tutarlılık", d: "En iyi günün toplam kâr içindeki payının üst sınırı. İhlal sayılmaz, ödemeyi bekletir." },
          { t: "Değerlendirme raporu", d: "Backtest'te ya da günlükte profil seçince çıkar: **Kurallar sağlandı** ya da **Hesap kuralları ihlal etti**; son bakiye, zirve net değer, işlem günü, kârlı gün sayısı ve hangi kuralın ne zaman çiğnendiği." },
        ],
      },
    ],
  },

  {
    id: "hesap",
    title: "Profil ve hesap",
    lead: "Hesabınla ilgili her şey **Profil** sekmesinde ve sağ üstteki hesap menüsündedir.",
    blocks: [
      {
        items: [
          { t: "İlk adımlar", d: "Yeni hesabın ilk iki haftasında Pano'nun başında duran liste; grafikte yalnız sıradaki adım görünür, başlığına basınca hepsi açılır: prop firmanı seç (yoksa **Prop hesabım yok**), kendi sembolünü aç, bir alarm kur, Telegram'ı bağla. Adıma basınca yapılacağı yer açılır. Hepsi bitince ya da **×** ile kapanır." },
          { t: "Profil", d: "E-posta (giriş ve şifre sıfırlama adresin; buradan değiştirilemez), **Kullanıcı adı** (3–20 karakter: küçük harf, rakam, _ ve .), **Ad**, **Soyad**. **Kaydet** ile kaydedilir." },
          { t: "Şifre değiştir", d: "Mevcut şifren ve iki kez yeni şifren. En az 12 karakter olmalı; kelimelerden kurulmuş bir cümle de olur. Şifre değişince diğer cihazlardaki oturumlar kapanır." },
          { t: "Oturumlar", d: "Hesabının açık olduğu cihazlar. **Diğer cihazlardan çık** bu cihaz dışındaki bütün oturumları kapatır." },
          { t: "Hesabı sil", d: "Profil'in en altında; şifreni yazıp onaylarsın. Hesabın ve içindeki her şey hemen silinir, **geri alınamaz**. Yedeklerdeki kopyalar yaklaşık 30 gün içinde silinir. Saklamak istersen önce Journal'ını Excel olarak indir. Tek yönetici hesabı silinemez." },
          { t: "Giriş", d: "E-posta ya da kullanıcı adınla ve şifrenle. Art arda çok sayıda hatalı deneme o hesap için girişi bir süre durdurur." },
          { t: "Şifremi unuttum", d: "E-posta adresine bir şifre sıfırlama bağlantısı gelir." },
          { t: "Hesap açmadan dene", d: "Giriş sayfasındaki bu düğme (ya da **/demo** adresi) sana özel, boş ve geçici bir hesap açar: firmanı seçer, demonu başlatır, işlem ve alarm açar, çizim yapar, Journal tutarsın. Yalnız izleme listesindeki semboller açılır; Telegram, bildirim, kayıtlı grafik ve backtest hesap ister. Bir gün sonra, ya da üç saat açmazsan, veya **Çık ve denemeyi sil** deyince her şey silinir." },
          { t: "Dolu hâlini gör", d: "Aynı düğmenin altında. Örnek işlemlerle dolu bir hesabı gezdirir; işlemler gerçek mumlardan bir kuralla üretilir ve her gün yenilenir. Hiçbir şey değiştirilemez." },
          { t: "Kayıt ol", d: "Başvuru yöneticinin onayına gider. Onaylanınca e-postana 7 gün geçerli bir etkinleştirme bağlantısı gelir." },
          { t: "Kayıt istekleri", d: "Yalnız yöneticiler görür (hesap menüsünde). Bekleyen başvuruları **Onayla** ya da **Reddet**." },
          { t: "Kullanıcılar", d: "Yalnız yöneticiler görür (hesap menüsünde). Her hesabın son gelişi, ikinci haftasında dönüp dönmediği, son 28 günü, alarm ve işlem sayısı. Yalnız gelinen gün saklanır (180 gün). Örnek hesabın kaç kez açıldığı da yazar." },
          { t: "Sistem", d: "Yalnız yöneticiler görür (hesap menüsünde). Sunucunun her parçası tek satırda: yedekler, disk, veri akışları, takvim, Telegram, e-posta, tarayıcı bildirimi, her haber kaynağı, kayıt istekleri, alarmlar. Yeşil iyi, turuncu uyarı, kırmızı hata, boş halka kapalı (bu sunucuda kurulu değil). Altında son başarı ve son hata zamanı yazar; **Yenile** yeniden okur." },
          { t: "Telegram bildirimleri", d: "Her hesap Alarmlar penceresinden kendi Telegram sohbetini bağlayabilir; alarmları, demo işlemleri ve takvim uyarıları oraya gelir. Yönetici hesabının alarmları ve hesaba yapılan yeni girişler sunucunun Telegram sohbetine bildirilir. Hangisinin özel sohbete, hangisinin gruba gideceği Alarmlar penceresinden seçilir; giriş bildirimleri varsayılan olarak yalnız sana gider." },
        ],
      },
    ],
  },

  {
    id: "kisayollar",
    title: "Klavye kısayolları",
    lead: "Kısayollar canlı grafikte çalışır; bir yazı kutusundayken devre dışıdır. **⌘** Windows'ta **Ctrl**, **⌥** Windows'ta **Alt** tuşudur.",
    blocks: [
      {
        keys: [
          { k: "?", d: "Kılavuzu aç" },
          { k: "W", d: "İzleme listesini aç / kapat" },
          { k: "A–Z 0–9", d: "Sembol ara: başka bir kısayolu olmayan harf ya da rakam aramayı o harfle açar (sembol adına tıklamak da açar)" },
          { k: "Esc", d: "Aracı bırak, menüyü ya da paneli kapat, geri oynatmadan çık" },
          { k: "T", d: "Trend çizgisi" },
          { k: "H", d: "Yatay çizgi" },
          { k: "V", d: "Dikey çizgi" },
          { k: "F", d: "Fib düzeltme" },
          { k: "⇧ F", d: "Odak modu: grafik bütün ekranı kaplar (Esc ile çıkılır)" },
          { k: "⌥ Enter", d: "Tam ekran, her sayfada" },
          { k: "R", d: "Dikdörtgen" },
          { k: "M", d: "Ölçüm" },
          { k: "⌘ Z", d: "Geri al" },
          { k: "⇧ ⌘ Z", d: "İleri al (⌘Y de olur)" },
          { k: "⌘ C", d: "Seçili çizimi kopyala" },
          { k: "⌘ V", d: "Kopyalanan çizimi yapıştır" },
          { k: "⌘ D", d: "Seçili çizimi çoğalt" },
          { k: "⌫", d: "Seçili çizimi sil (Delete da olur)" },
          { k: "⌥ A", d: "İmlecin altındaki fiyata alarm" },
          { k: "⌥ H", d: "Bütün göstergeleri gizle / göster" },
          { k: "⌥ S", d: "Grafiğin resmi: indir, kopyala, kaydet" },
          { k: "J", d: "İşlem kaydet" },
          { k: "→ ←", d: "Grafiği bir bar sağa / sola kaydır (geri oynatmada bir bar ileri / geri)" },
          { k: "⌘ → ←", d: "Grafiği daha uzağa kaydır (ekranın beşte biri)" },
          { k: "⌘ ↑ ↓", d: "Yakınlaştır / uzaklaştır" },
          { k: "⌥ R", d: "Grafiği sıfırla: otomatik ölçek, varsayılan bar genişliği, en yeni barlar" },
        ],
      },
    ],
  },

  {
    id: "veri",
    title: "Veri kaynakları ve sınırlar",
    lead: "Fiyatların nereden geldiğini ve nerede sınırlandığını bilmek, grafiği doğru okumanın parçasıdır.",
    blocks: [
      {
        items: [
          { t: "Binance (kripto)", d: "Gerçek zamanlı. Saniyelik (**1s**) periyot da vardır. Geçmişte sınır yok." },
          { t: "Binance vadeli (altın, gümüş, petrol)", d: "Gerçek zamanlı. **XAUUSD**, XAGUSD, USOIL, UKOIL, NATGAS, COPPER ve XPTUSD Binance'in sürekli vadeli kontratlarından (XAUUSDT gibi) gelir; fiyatları spotu yakından izler. **Altının** seviyesi ayrıca her gün, piyasa açılmadan, borsaların açık altın endekslerine göre spota çekilir ve gün boyu o oranda kalır: mumların şekli değişmez, aracı kurumundaki fiyatla arada genellikle bir doların altında fark olur. Bu kontratlar hafta sonu da işlem görür, ama grafikte hafta sonu barı gösterilmez; o fiyatla alarm çalmaz, demo emri dolmaz, SL ve TP tetiklenmez. Noel'de (25 Aralık) ve yılbaşında (1 Ocak) da piyasa kapalıdır; o günler hafta sonu gibidir." },
          { t: "Hyperliquid (US500, NAS100)", d: "Fiyatlar 15 saniyede bir yenilenir, gecikme yoktur. **US500** ve **NAS100** Hyperliquid'in S&P 500 ve Nasdaq 100 sürekli kontratlarıdır: nakit endeksin seviyesinde, aracı kurumdaki gibi borsa kapalıyken de işlem görür. Nadiren tek barlık sahte bir iğne görülebilir. Geçmişte saatlik ve altı periyotlarda son 5000 bar vardır (**1m** için ~3,5 gün), sonrası sitede birikir. Borsanın kendi nakit endeksleri **SPX** ve **NDX** adıyla Yahoo'dan aranabilir." },
          { t: "Yahoo (forex, vadeli, endeks)", d: "Fiyatlar 15 saniyede bir yenilenir. Borsa vadelileri (GC·vadeli altın, SI·vadeli gümüş, CL·vadeli petrol) borsa lisansı nedeniyle 10 dakika gecikmelidir. PAXG ise Binance'te altına endeksli bir token'dır; spot altından biraz farklı fiyatlanır." },
          { t: "Mumların günü", d: "Forex, metal, enerji ve US500/NAS100'de 4 saatlik, günlük ve haftalık mumlar saatlik barlardan aracı kurumun gününe göre kurulur: gün New York 17:00'de başlar, 4 saatlikler 17:00, 21:00, 01:00… New York saatinde açılır, Cuma 17:00 ile Pazar 17:00 arası bar yoktur. Kripto Binance'in UTC gününde, Yahoo'nun endeksleri borsanın gününde kalır; Yahoo endekslerinde 4 saatlikler UTC 00, 04, 08… saatlerine göre kurulur." },
          { t: "Geçmiş sınırları", d: "Yahoo'da **1m** için son ~7 gün, **5m–30m** için ~59 gün, **1h** ve **4h** için ~2 yıl. Günlük ve haftalıkta sınır yok; forex'te ~2 yıldan eski günlük mumlar Yahoo'nun kendi gününe göredir, haftalıklar ise onlardan aracı kurumun haftasına göre kurulur." },
          { t: "Forex dakikaları", d: "Yahoo forex'i işlemden değil örnekten verir: **EURUSD, GBPUSD, AUDUSD ve NZDUSD**'de dakikada tek fiyat. Kendi haliyle her bar bir önceki barın kapanışından kopuk açılır ve grafik boşluklu görünür; 1m'de mumlar düz çizgilere döner. Piyasa arada da işlediği için site her barı **önceki barın kapanışından açar**: 1m mumun gövdesi o dakikadaki hareketi gösterir ama fitili yoktur. 15m ve üstünde fitiller dakika fiyatlarından gelir. Hafta sonu boşluğu gerçektir ve kalır. USDJPY, USDCAD, USDCHF ve çaprazlar 1m'de de fitillidir." },
          { t: "Hacim", d: "Forex'te hacim verisi yoktur; hacim çubukları ve VWAP boş kalır." },
          { t: "Ekonomik takvim (ForexFactory)", d: "Haftalık takvim saatte bir indirilir. Etki dereceleri prop firmaların \"kırmızı haber\" dediği ForexFactory derecelendirmesidir. Gerçekleşen değerler kaynakta yoktur; olayın adına tıklayıp ForexFactory'de bakabilirsin." },
          { t: "Saatler", d: "Barlar UTC'de saklanır. Saat dilimi seçimi yalnız gösterimi değiştirir; seans kutuları New York saatine göre çizilir." },
        ],
      },
    ],
  },

  {
    id: "ict",
    title: "ICT kavramları",
    lead: "ICT ve Smart Money ile çalışanlar için kavramlar ve hangi araçla işaretlendikleri:",
    blocks: [
      {
        items: [
          { t: "Killzone", d: "Kurumsal işlemlerin yoğunlaştığı seans pencereleri (New York saatiyle): **Asya** 20:00–00:00, **Londra** 02:00–05:00, **NY AM** 09:30–11:00, **NY öğle** 12:00–13:00, **NY PM** 13:30–16:00. Grafikte kutu olarak çizilir; günlükteki **Seans** etiketi de bunlardır." },
          { t: "FVG (adil değer boşluğu)", d: "Üç mumluk bir dizide birinci mumun fitiliyle üçüncü mumun fitili arasında kalan, fiyatın hızla geçip boş bıraktığı alan. Fiyat çoğu zaman bu boşluğa geri döner. **FVG** aracıyla kutula: bölge sağa doğru uzar, orta noktası (CE) noktalı çizgidir. Fiyat sonradan içine girince bölge o mumda biter ve solar." },
          { t: "Order block (OB)", d: "Güçlü bir hareketten önceki son karşı yönlü mum. Fiyat geri geldiğinde tepki beklenen bölge. **Order block** aracı bölgeyi sağa uzatır; fiyat içine girince o mumda biter ve solar." },
          { t: "Breaker block", d: "Kırılıp görevi tersine dönmüş order block: eski destek dirence, eski direnç desteğe dönüşür. **Breaker block** aracı kesik kenarla çizer." },
          { t: "Likidite (BSL / SSL)", d: "Tepelerin üstünde (buy-side, BSL) ve diplerin altında (sell-side, SSL) biriken stop emirleri. Fiyat çoğu zaman önce bu likiditeyi alır. **Likidite** aracı tek tıkla seviyeyi işaretler." },
          { t: "Eşit tepe / dip", d: "Aynı seviyede oluşmuş iki tepe ya da dip; üstünde ya da altında yoğun likidite vardır. **Eşit tepe/dip** aracı." },
          { t: "BOS ve CHoCH", d: "**BOS** (yapı kırılımı): trend yönünde son tepenin ya da dibin aşılması. **CHoCH** (karakter değişimi): trendin tersine ilk kırılım. **Yapı kırılımı** aracı kırılan seviyeden kırılma noktasına bir çizgi çeker ve **BOS** yazar: yukarı kırılım yeşil, aşağı kırılım kırmızı. CHoCH için yanına **Metin** ekleyebilirsin." },
          { t: "OTE (optimal giriş)", d: "Bir hareketin %62 ile %79 arasındaki düzeltme bölgesi. **Fib düzeltme** aracı 0.705 ve 0.79 seviyelerini de çizer ve 0,618–0,79 arasını, yani OTE bölgesini boyar." },
          { t: "Süpürme (sweep)", d: "Fiyatın bir seviyeyi kısa süreliğine aşıp geri dönmesi; oradaki stoplar alınmıştır. PDH/PDL, önceki hafta ve Asya seviyelerinden biri süpürülünce alarm alabilirsin." },
          { t: "PDH / PDL / PDC", d: "Önceki günün yükseği, düşüğü ve kapanışı. Grafikteki **Anahtar seviyeler** PDH ve PDL'yi her periyotta çizer; Asya H/L de ayarlardan açılır." },
          { t: "PWH / PWL", d: "Önceki haftanın yükseği ve düşüğü." },
          { t: "Asya H / L", d: "Asya seansının yükseği ve düşüğü. Londra seansında çoğu zaman bunlardan biri süpürülür." },
          { t: "Gün açılışı", d: "Günün açılış fiyatı (**Daily Open**); fiyatın günün pahalı mı ucuz mu bölgesinde olduğunu okumak için referans." },
        ],
      },
    ],
  },

  {
    id: "sozluk",
    title: "Sözlük",
    lead: "Sitede ve bu kılavuzda geçen terimler, alfabe sırasıyla.",
    blocks: [
      {
        glossary: true,
        items: [
          { t: "ADR", d: "Ortalama günlük aralık: son günlerin yüksek–düşük farklarının ortalaması." },
          { t: "Alınma oranı", d: "Seans tablosunda bir seviyenin (seans yükseği, PDH…) sonradan aşıldığı örneklerin yüzdesi." },
          { t: "Alış / satış (bid / ask)", d: "Piyasanın senden alacağı (bid) ve sana satacağı (ask) fiyat. Arasındaki fark spread'dir." },
          { t: "ATR", d: "Ortalama gerçek aralık: bir barın boşluklar dahil ortalama hareket genişliği. Stop mesafesi ayarlamak için kullanılır." },
          { t: "Backtest", d: "Bir stratejiyi geçmiş veride çalıştırarak sınamak." },
          { t: "Beklenti", d: "İşlem başına ortalama kazanç; bu sitede R cinsinden." },
          { t: "BOS", d: "Yapı kırılımı: trend yönünde son tepenin ya da dibin aşılması." },
          { t: "bps", d: "Baz puan, on binde bir: 10 bps = 0.1%." },
          { t: "Breaker block", d: "Kırılıp görevi tersine dönen order block." },
          { t: "BSL / SSL", d: "Buy-side / sell-side likidite: tepelerin üstündeki ve diplerin altındaki stop emirleri." },
          { t: "CAGR", d: "Bileşik yıllık büyüme oranı." },
          { t: "CHoCH", d: "Karakter değişimi: trendin tersine ilk yapı kırılımı." },
          { t: "Daily / Weekly / Monthly Open", d: "Günün, haftanın, ayın açılış fiyatı; grafikteki anahtar seviyeler." },
          { t: "Düşüş (drawdown)", d: "Bakiyenin zirvesinden ne kadar aşağıda olduğu." },
          { t: "CISD", d: "Teslimat değişimi: fiyatı son uca taşıyan aynı yönlü mum dizisinin ilk açılışının ötesinde kapanış; MSS'ten önce gelen dönüş uyarısı." },
          { t: "CRT", d: "Mum aralığı teorisi: üst periyotta bir mumun ucunu süpürüp aralığa geri dönen ikinci mum; hedef aralığın öbür ucu." },
          { t: "Dealing range / EQ", d: "Fiyatın içinde işlem gördüğü aralık: son swing dibinden son swing tepesine. Ortası (EQ, denge) premium'u discount'tan ayırır." },
          { t: "SMT", d: "İlişkili iki sembol arasındaki uyumsuzluk: biri yeni tepe/dip yaparken öteki yapamaz." },
          { t: "EQH / EQL", d: "Eşit tepeler / eşit dipler: birbirine çok yakın tepe ya da diplerin oluşturduğu tek likidite havuzu." },
          { t: "ITH / ITL", d: "Ara vadeli tepe / dip: iki yanında daha alçak (yüksek) kısa vadeli tepe (dip) olan kısa vadeli tepe (dip). Kısa vadeli tepe üç mumluk swing'dir." },
          { t: "CE", d: "Consequent encroachment: FVG'nin (ya da fitilin) %50 noktası; ICT'nin boşluğu okuduğu çizgi." },
          { t: "FVG", d: "Adil değer boşluğu: üç mumluk dizide fiyatın boş geçtiği alan." },
          { t: "Hareket mumu (displacement)", d: "Gövdesi ortalama aralığı (ATR) aşan, kararlı tek yönlü mum; güçlü kırılımın işareti." },
          { t: "IFVG", d: "Ters FVG: kapanışla geçilip destekken dirence (ya da tersi) dönen boşluk." },
          { t: "IPDA 20/40/60", d: "Son 20, 40 ve 60 işlem gününün tepe ve dipleri; ICT'nin fiyatın çekildiği likiditeyi aradığı geriye bakış pencereleri." },
          { t: "Gün başı bakiyesi", d: "Prop firmasının sıfırlama saatindeki bakiye; günlük zarar limiti bundan ölçülür." },
          { t: "Haber penceresi", d: "Yüksek etkili bir haberin öncesi ve sonrasında prop firmanın işlem açmayı yasakladığı süre; çoğu firmada ±2 dakika." },
          { t: "Heikin Ashi", d: "Önceki mumla ortalanarak kurulan, trendi daha düzgün gösteren mum türü." },
          { t: "Hedef (TP)", d: "Kâr al seviyesi." },
          { t: "Kâr faktörü", d: "Toplam kâr bölü toplam zarar." },
          { t: "Killzone", d: "Kurumsal işlemlerin yoğunlaştığı seans penceresi." },
          { t: "Likidite", d: "Belli seviyelerde biriken emirler; fiyatın yönelmeye eğilimli olduğu yerler." },
          { t: "Lot", d: "Pozisyon büyüklüğü birimi. Forex'te 1 lot genellikle 100.000 birim baz para birimidir." },
          { t: "MAE", d: "İşlem açıkken görülen en kötü fiyat; stopun ne kadar zorlandığını gösterir." },
          { t: "MSS", d: "Piyasa yapısı değişimi (ICT): likidite alındıktan sonra, alıma giden bacağın başladığı kısa vadeli swing'in displacement'lı kapanışla kırılması. Raid şartı olmayan ters kırılım SMC'deki CHoCH'a yakındır ama MSS değildir." },
          { t: "NY 00:00 açılışı", d: "New York gece yarısındaki fiyat: ICT'nin günün premium/discount çapası. Yükseliş gününde dip çoğu zaman bunun altında yapılır." },
          { t: "Order block", d: "Güçlü (displacement'lı) hareketten önceki karşı yönlü mum dizisi. ICT'nin iki çizgisi: dizinin ilk açılışı ve gövdelerin ortası (mean threshold, MT)." },
          { t: "OTE", d: "Optimal giriş: bir hareketin %62–%79 düzeltme bölgesi." },
          { t: "PDH / PDL / PDC", d: "Önceki günün yükseği, düşüğü ve kapanışı." },
          { t: "PDM / PWM", d: "Önceki günün ve haftanın orta noktası: yükseği ile düşüğünün ortalaması." },
          { t: "Periyot", d: "Bir barın kapsadığı süre: 1m, 15m, 1h, 4h…" },
          { t: "Pip", d: "Fiyatın standart en küçük adımı. Çoğu forex çiftinde 0.0001; JPY çiftlerinde 0.01." },
          { t: "Premium / discount", d: "Dealing range'in EQ üstü (pahalı, satış aranır) ve altı (ucuz, alış aranır) yarısı." },
          { t: "Prop firma", d: "Kurallarına uyarak sınavı geçen yatırımcıya kendi sermayesiyle hesap veren şirket." },
          { t: "PWH / PWL", d: "Önceki haftanın yükseği ve düşüğü." },
          { t: "R", d: "Risk birimi: girişle stop arasındaki mesafe. +2R, riske edilenin iki katı kazanç demektir." },
          { t: "R:R", d: "Ödül/risk oranı: hedef mesafesinin stop mesafesine oranı." },
          { t: "Sharpe", d: "Getirinin oynaklığa oranı; riske göre düzeltilmiş getiri." },
          { t: "Spread", d: "Alış ile satış fiyatı arasındaki fark; işlem maliyetinin bir parçası." },
          { t: "Stop (SL)", d: "Zararı kes seviyesi." },
          { t: "Süpürme (sweep)", d: "Fiyatın bir seviyeyi kısa süre aşıp geri dönmesi; oradaki stopların alınması." },
          { t: "Takipli düşüş", d: "Zarar limitinin sabit değil, ulaşılan en yüksek bakiyeye göre yukarı kayması." },
          { t: "VWAP", d: "Hacim ağırlıklı ortalama fiyat; günün ortalama işlem fiyatı." },
        ],
      },
    ],
  },
];

// TOOL_NOTES explains every drawing tool in the rail. The coverage test fails
// when a tool is added to tools.js without a line here.
export const TOOL_NOTES = {
  trend: "İki noktayı birleştiren düz çizgi. Tepeleri ya da dipleri birleştirip eğilimi göstermek için.",
  ray: "İlk noktadan başlar, ikincisinden geçerek sağa doğru uzar. Geleceğe uzanan eğilim çizgisi için.",
  extended: "İki noktadan geçen ve iki yöne de sonsuza uzanan çizgi.",
  horizontal: "Tek tıkla bir fiyata yatay çizgi; fiyatı eksende yazar. Destek ve direnç için en çok kullanılan araç; alarm kurulabilir.",
  horizontalRay: "Tıkladığın noktadan sağa uzanan yatay çizgi; seviyenin nerede oluştuğunu da gösterir.",
  vertical: "Bir ana dikey çizgi: haber anı, seans başlangıcı gibi zamanları işaretler.",
  crossLine: "Yatay ve dikey çizgi bir arada: bir barın hem fiyatını hem zamanını işaretler.",
  arrow: "Yön göstermek için ok.",
  route: "Art arda oklar: her tıklama yeni bir ok ekler. Fiyatın önce nereye, oradan nereye gitmesini beklediğini gösterir. Çift tıklayınca ya da **Enter** ile biter.",
  infoLine: "İki nokta arasındaki fiyat farkını, yüzdesini, süreyi ve eğimi ucundaki küçük kartta gösteren çizgi.",
  parallelChannel: "İlk iki tık ana çizgiyi, üçüncü tık paralel kenarı belirler. Eğimli kanallar için.",
  flatChannel: "Yatay sınırlı kanal: bir yatay seyrin (konsolidasyon) aralığını işaretler.",
  disjointChannel: "Kenarları birbirine paralel olmayan, dört noktalı kanal; daralan ya da genişleyen yapılar için.",
  regression: "Seçtiğin aralığa doğrusal regresyon çizgisini ve ±2 standart sapmalık bandı oturtur.",
  pitchfork: "Üç pivotla bir orta eksen ve iki kenar çizer; fiyatın orta eksene dönme eğilimini izlemek için.",
  schiff: "Ekseni ilk iki noktanın ortasından başlayan çatal; daha yatay piyasalar için.",
  modifiedSchiff: "Başlangıç noktası yarı yola kaydırılmış Schiff çatalı.",
  insidePitchfork: "Başlangıcı yalnız dikeyde ortalanan çatal.",
  fibRetracement: "Hareketin başına ve sonuna tıkla; 23.6%, 38.2%, 50%, 61.8%, 70.5%, 79% ve 100% seviyeleri çizilir. Boyalı bant, 0,618–0,79 arası, ICT'nin OTE bölgesidir.",
  fibExtension: "Hareketin başı, sonu ve düzeltmenin bittiği yer; hedef seviyelerini (127.2%, 161.8%, 261.8%…) yansıtır.",
  fibProjection: "Bir hareketin uzunluğunu üçüncü noktadan itibaren 61.8% ile 261.8% arası oranlarla yansıtır.",
  fibFan: "Başlangıç noktasından Fibonacci oranlarında açılan yelpaze çizgileri.",
  fibArc: "Merkezden Fibonacci oranlarında çizilen yaylar.",
  fibTimezone: "Fibonacci sayılarına (1, 2, 3, 5, 8…) denk gelen gelecekteki zamanlara dikey çizgiler; olası dönüş zamanları için.",
  fibChannel: "Fibonacci oranlarıyla bölünmüş paralel kanal.",
  fibSpeedResistance: "Fiyat ve zamanın Fibonacci oranlarından çizilen hız/direnç yelpazesi.",
  fibCircle: "Merkezden Fibonacci oranlarında tam çemberler.",
  gannBox: "Fiyatı ve zamanı sekizde birlik oranlarla bölen kutu.",
  gannFan: "Gann açılarıyla (1×1, 1×2…) açılan yelpaze.",
  gannSquare: "Fiyat ile zamanın dengesini kare bir ızgarayla gösterir.",
  rectangle: "İki köşeye tıklayarak kutu: bir bölge, aralık ya da birikim alanı. Alarm kurulabilir (fiyat kutuya girince).",
  ellipse: "Bir formasyonu ya da alanı çevrelemek için elips.",
  triangle: "Üç noktalı üçgen formasyon.",
  polyline: "İstediğin kadar noktadan geçen çizgi; çift tıklayınca biter. Zikzak ya da elle çizilen formasyonlar için.",
  path: "Çoklu çizginin kapalı hâli; bir alanı işaretler. Çift tıklayınca biter.",
  curve: "Üç noktalı eğri: başlangıç, bükülme ve bitiş.",
  longPosition: "Giriş fiyatına bir kez tıkla: stop altta, hedef üstte, 2R uzakta gelir. Çizgileri her yerinden tutup sürükle; tıkladığın yerden basılı tutup çekersen stop da o an seçilir. Risk (kırmızı) ve kazanç (yeşil) alanlarını, her birinin girişe uzaklığını ve kazancın riske oranını (**2.50R** gibi) gösterir. Seçiliyken üstteki çubukta çıkan **Emir ver**, giriş, SL ve TP'yi demo biletine taşır: giriş şu anki fiyattaysa piyasa, değilse limit ya da stop emri olur.",
  shortPosition: "Short için aynı araç: stop üstte, hedef altta gelir.",
  measure: "İki nokta arasındaki fiyat farkını, yüzdesini ve bar sayısını ölçer.",
  priceRange: "Yalnız fiyat farkını ve yüzdesini ölçer.",
  dateRange: "Yalnız iki an arasındaki bar sayısını ve süreyi ölçer.",
  dataRange: "Fiyat farkını ve bar sayısını birlikte ölçer.",
  elliottImpulse: "Altı tıkla 0'dan 5'e itki dalgalarını numaralar.",
  elliottCorrection: "Dört tıkla 0-A-B-C düzeltmesini etiketler.",
  elliottTriangle: "Altı tıkla A-B-C-D-E üçgen düzeltmesini etiketler.",
  cycleLines: "İki nokta arasındaki süreyi ileriye doğru eşit aralıklarla tekrarlayan dikey çizgiler.",
  timeCycles: "Eşit aralıklı yaylarla zaman döngülerini gösterir.",
  fvg: "Adil değer boşluğu. Üç mumluk dizide birinci mumun fitili ile üçüncü mumun fitili arasını kutula. Bölge sağa uzar; fiyat sonradan içine girince o mumda biter ve solar. Alarm kurulabilir.",
  orderBlock: "Güçlü hareketten önceki son karşı yönlü mumun bölgesi. Bölge sağa uzar; fiyat geri dönüp değince o mumda biter ve solar. Alarm kurulabilir.",
  breaker: "Kırılıp görevi tersine dönmüş order block; kesik kenarla çizilir. Alarm kurulabilir.",
  liquidity: "Tek tıkla likidite seviyesi (tepelerin üstü BSL, diplerin altı SSL). Sağa uzanır ve fiyatı yazar. Alarm kurulabilir.",
  equalLevels: "İki eşit tepeyi ya da dibi işaretle; aralarından sağa **EQ** çizgisi uzanır. Eşit seviyeler birer likidite havuzudur.",
  marketStructure: "Kırılan seviyeden kırılma noktasına çizgi çeker ve **BOS** yazar; yukarı kırılım yeşil, aşağı kırılım kırmızıdır.",
  text: "Grafiğe yazı ekler; tıkladığın yerde bir yazı kutusu açılır. Çift tıklayınca yeniden düzenlenir.",
  callout: "Bir noktaya bağlı not: ilk tık gösterdiği nokta, ikinci tık notun yeri.",
  priceLabel: "Bir noktaya fiyatıyla birlikte küçük etiket. Alarm kurulabilir.",
  flag: "Bayrak işareti; istersen yanına kısa bir etiket yazarsın.",
  brush: "Basılı tutup serbestçe çiz.",
  highlighter: "Yarı saydam, kalın fırça; mumların arkasını boyar. Bir alanı vurgulamak için.",
};

// INDICATOR_NOTES says what each indicator is for and how to read it. The
// coverage test fails when one is added to indmath.js without a line here.
export const INDICATOR_NOTES = {
  ema: "Son fiyatlara daha çok ağırlık veren hareketli ortalama. Fiyat üstündeyse eğilim yukarı, altındaysa aşağı okunur. 20, 50 ve 200 en yaygın uzunluklardır.",
  sma: "Son N kapanışın düz ortalaması. EMA'dan daha yavaş tepki verir; büyük resimdeki eğilimi gösterir.",
  wma: "Yakın fiyatlara doğrusal ağırlık veren ortalama; EMA ile SMA arasında bir tepki hızındadır.",
  vwap: "Kurumların referans aldığı “adil fiyat”: fiyat VWAP'ın üstündeyse pahalı, altındaysa ucuz bölgededir. Gün başını (UTC, New York gece yarısı ya da 17:00 New York) seçebilirsin. Hacmi olmayan sembollerde (forex) çizilmez.",
  bb: "Ortalamanın iki yanında standart sapma bantları. Bantların daralması sıkışmayı, genişlemesi hareketi gösterir; banda değmek tek başına sinyal değildir.",
  kc: "EMA'nın iki yanında ATR'ye dayalı bantlar. Bollinger'dan daha düzgündür; kanalın dışında kapanış güçlü harekete işaret eder.",
  dc: "Son N barın en yükseği ve en düşüğü. Aralığın sınırlarını ve kırılımları açıkça gösterir.",
  rsi: "0 ile 100 arasında salınır. 70 üstü aşırı alım, 30 altı aşırı satım bölgesidir. Fiyatla RSI'nın ters yönde gitmesi (uyumsuzluk) zayıflayan hareketin işaretidir.",
  macd: "Hızlı ve yavaş EMA arasındaki fark (MACD çizgisi), onun ortalaması (sinyal) ve ikisinin farkı (histogram). Histogramın sıfırın üstüne çıkması momentumun yukarı döndüğünü gösterir.",
  stoch: "Kapanışın son N barın aralığındaki yeri, 0–100 arası. 80 üstü aşırı alım, 20 altı aşırı satım; %K ile %D'nin kesişmesi dönüş sinyali olarak okunur.",
  cci: "Fiyatın ortalamasından ne kadar saptığı. +100 üstü güçlü yukarı, −100 altı güçlü aşağı hareket.",
  atr: "Bir barın, boşluklar dahil ortalama hareket genişliği. Stop mesafesini oynaklığa göre ayarlamak için kullanılır; örneğin stopu 1.5 ATR uzağa koymak.",
  adr: "İki çizgi: son N günün ortalama yüksek–düşük farkı (ADR) ve bugünün şu ana kadarki aralığı. Bugünkü çizgi ADR'ye yaklaştıysa günün beklenen hareketi büyük ölçüde gerçekleşmiştir; hedefini buna göre koy. Gün başı varsayılan olarak forex'in 17:00 New York dönüşüdür.",
};
