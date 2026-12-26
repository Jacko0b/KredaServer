// Testy limitu wiadomości od jednej osoby.

package pokoj

import (
	"testing"
	"time"
)

func TestStoWiadomosciWDowolnejSekundzie(t *testing.T) {
	var limit tempo
	start := time.Now()
	for i := range maksNaSekunde {
		if !limit.wolno(start.Add(time.Duration(i) * 9 * time.Millisecond)) {
			t.Fatalf("wiadomość %d odrzucona", i+1)
		}
	}
	if limit.wolno(start.Add(999 * time.Millisecond)) {
		t.Error("101. wiadomość w tej samej sekundzie przyjęta")
	}
	if !limit.wolno(start.Add(time.Second)) || limit.wolno(start.Add(time.Second)) {
		t.Error("po sekundzie od pierwszej wiadomości ma się zwolnić dokładnie jedno miejsce")
	}
}
