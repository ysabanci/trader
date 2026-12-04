package main

import "testing"

func TestSizeWarning(t *testing.T) {
	lim := sizeLimits{dbBytes: 500 << 20, diskPct: 80}
	for _, c := range []struct {
		db   int64
		disk float64
		want string
	}{
		{85 << 20, 31, ""},
		{512 << 20, 31, "⚠️ Sunucu: veritabanı 512 MB (sınır 500 MB) · hiçbir şey silinmedi"},
		{85 << 20, 81.4, "⚠️ Sunucu: disk %81 dolu (sınır %80) · hiçbir şey silinmedi"},
		{600 << 20, 90, "⚠️ Sunucu: veritabanı 600 MB (sınır 500 MB), disk %90 dolu (sınır %80) · hiçbir şey silinmedi"},
	} {
		if got := sizeWarning(c.db, c.disk, lim); got != c.want {
			t.Errorf("%d MB, %%%.1f: %q, beklenen %q", c.db>>20, c.disk, got, c.want)
		}
	}
	if got := sizeWarning(9<<30, 99, sizeLimits{}); got != "" {
		t.Errorf("sınırlar kapalıyken uyardı: %q", got)
	}
	if pct, err := diskUsedPct(t.TempDir()); err != nil || pct <= 0 || pct >= 100 {
		t.Errorf("disk doluluğu %v %v", pct, err)
	}
}
