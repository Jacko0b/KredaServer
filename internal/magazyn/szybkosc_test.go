//go:build !race

// Test szybkości odczytu. Wykrywacz wyścigów spowalnia Go kilka razy, a limit dotyczy zwykłego programu, dlatego
// z -race tego pliku nie ma. Bramka (szybka.sh w KredaE2E) uruchamia ten test po nazwie w osobnym kroku.
package magazyn_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

func TestWidocznyFragmentDuzejTablicy(t *testing.T) {
	b := nowaTablica(t)
	los := kostka(2)
	// 20 punktów z naciskiem, jak krótka kreska pisma.
	wyglad := json.RawMessage(`{"x":0,"y":0,"przesuniecia":[` + strings.Repeat("[35,-20,500],", 19) +
		`[35,-20,500]],"kolor":"#f76c00","grubosc":40,"krycie":100}`)
	var zmiany []magazyn.Zmiana
	for i := range 50_000 {
		x, y := los(40*bok), los(40*bok)
		e := element(x, y, x+700, y+400)
		e.Wyglad = wyglad
		zmiany = append(zmiany, dodanie(e))
		if len(zmiany) == 500 || i == 49_999 {
			b.zapisz(zmiany...)
			zmiany = nil
		}
	}

	var czasy []time.Duration
	var rozmiar, ile int
	// Pięć odczytów trwa ułamek sekundy, więc krótkie zajęcie procesora przez inny program przesuwałoby całą medianę.
	for range 51 {
		var odczyty []magazyn.Odczyt
		start := time.Now()
		// Ekran 1920×1080 przy 50% to najwyżej 5×4 kawałki.
		for x := range int64(5) {
			for y := range int64(4) {
				odczyty = append(odczyty, b.czytaj(10+x, 10+y, 0))
			}
		}
		czasy = append(czasy, time.Since(start))
		dane, err := json.Marshal(odczyty)
		if err != nil {
			t.Fatal(err)
		}
		rozmiar, ile = len(dane), 0
		for _, o := range odczyty {
			ile += len(o.Elementy)
		}
	}
	slices.Sort(czasy)
	mediana := czasy[len(czasy)/2]
	t.Logf("%d elementów, %d B, mediana %v", ile, rozmiar, mediana)
	if ile < 300 {
		t.Errorf("w widocznym fragmencie tylko %d elementów, a powinno być kilkaset", ile)
	}
	if mediana > 50*time.Millisecond {
		t.Errorf("odczyt widocznego fragmentu trwał %v, a może najwyżej 50 ms", mediana)
	}
	if rozmiar > 500_000 {
		t.Errorf("widoczny fragment ma %d B, a może najwyżej 500 KB", rozmiar)
	}
}
