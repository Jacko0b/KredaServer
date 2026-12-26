// Testy nazwy tablicy w pokoju: karta dostaje ją przy wejściu i po każdej zmianie.

package pokoj

import (
	"testing"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

func TestKartyDostajaNazwePrzyWejsciuIPoZmianie(t *testing.T) {
	p, przepustka := nowePokoje(t)
	p.OglosNazwe(przepustka) // bez otwartych kart nie ma kogo zawiadomić
	karty := []przegladarka{polacz(t, p, przepustka), polacz(t, p, przepustka)}
	for _, k := range karty {
		if nazwa := k.odbierz("nazwa").Nazwa; nazwa != "Tablica bez nazwy" {
			t.Errorf("przy wejściu: %q", nazwa)
		}
	}

	_, err := konta.Nowe(p.magazyn).ZmienNazwe(t.Context(), przepustka, "Plan lekcji")
	sprawdz(t, err)
	p.OglosNazwe(przepustka)

	for _, k := range karty {
		if nazwa := k.odbierz("nazwa").Nazwa; nazwa != "Plan lekcji" {
			t.Errorf("po zmianie: %q", nazwa)
		}
	}
}
