//go:build !race

// Test czasu zamykania. Wykrywacz wyścigów spowalnia Go kilka razy, a limit dotyczy zwykłego programu, dlatego
// z -race tego pliku nie ma. Bramka (szybka.sh w KredaE2E) uruchamia ten test po nazwie w osobnym kroku.
package magazyn

import (
	"sync"
	"testing"
	"time"
	"uuid"
)

// Architektura daje serwerowi 5 sekund na dopisanie tego, co czeka, a na tablicy jest do 10 osób.
func TestNajdrozszeListyZapisujaSieWCzasieZamykania(t *testing.T) {
	for nazwa, stareSlady := range map[string]int{"bez zaległości": 0, "z zaległością": 100_000} {
		t.Run(nazwa, func(t *testing.T) { sprawdzCzasZamykania(t, stareSlady) })
	}
}

func sprawdzCzasZamykania(t *testing.T, stareSlady int) {
	const osoby = 10
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	var przesuniecia []Lista
	for range osoby {
		dodanie := dodanieDuzych(id, maksWpisow/maksKawalkow/2)
		zapiszListy(t, m, dodanie)
		przesuniecie := Lista{ID: uuid.NewV4(), Tablica: id}
		for _, z := range dodanie.Zmiany {
			przesuniecie.Zmiany = append(przesuniecie.Zmiany, Zmiana{Operacja: Zmien, Element: duzyElement(z.Element.ID, 8)})
		}
		przesuniecia = append(przesuniecia, przesuniecie)
	}

	// Zaległość dochodzi po przygotowaniach, żeby nie skasowały jej wcześniejsze zapisy.
	dodajStareSlady(t, m, id, stareSlady)

	start := time.Now()
	var grupa sync.WaitGroup
	for _, l := range przesuniecia {
		grupa.Go(func() {
			if _, err := m.Zapisz(t.Context(), l); err != nil {
				t.Error(err)
			}
		})
	}
	grupa.Wait()
	if err := m.Zamknij(); err != nil {
		t.Fatal(err)
	}
	czas := time.Since(start)
	t.Logf("%d najdroższych list i zamknięcie: %v", osoby, czas)
	if czas > 5*time.Second {
		t.Errorf("trwało %v, a może najwyżej 5 s", czas)
	}
}
