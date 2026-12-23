package store

import (
	"testing"

	"trader/internal/prop"
)

// Every rule a profile carries comes back as it was saved, on insert and on
// update: a column left out of either would quietly loosen an account's limits.
func TestPropProfileRoundTrip(t *testing.T) {
	st := isoStore(t)
	for _, preset := range prop.Presets() {
		want := preset.At(len(preset.Phases)-1, preset.Sizes[0].InitialBalance)
		got, err := st.SaveProp("a@example.com", want)
		if err != nil {
			t.Fatalf("%s: %v", want.Name, err)
		}
		want.ID = got.ID
		if got, err = st.PropProfile("a@example.com", want.ID); err != nil || got != want {
			t.Fatalf("eklenen profil farklı döndü (%v):\n%+v\n%+v", err, want, got)
		}
		want.ResetMinute, want.DailyOfDayStart, want.DailyPauses = 45, !want.DailyOfDayStart, !want.DailyPauses
		if _, err := st.SaveProp("a@example.com", want); err != nil {
			t.Fatal(err)
		}
		if got, err = st.PropProfile("a@example.com", want.ID); err != nil || got != want {
			t.Fatalf("güncellenen profil farklı döndü (%v):\n%+v\n%+v", err, want, got)
		}
	}
}
