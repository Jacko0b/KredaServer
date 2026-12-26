// Testy nazwy tablicy w pokoju: karta dostaje ją przy wejściu i po każdej zmianie.

package pokoj

import "testing"

func TestKartyDostajaNazwePrzyWejsciuIPoZmianie(t *testing.T) {
	p, przepustka := nowePokoje(t)
	p.OglosNazwe(przepustka) // bez otwartych kart nie ma kogo zawiadomić
	karty := []przegladarka{polacz(t, p, przepustka), polacz(t, p, przepustka)}
	for _, k := range karty {
		if nazwa := k.odbierz("nazwa").Nazwa; nazwa != "Tablica bez nazwy" {
			t.Errorf("przy wejściu: %q", nazwa)
		}
	}

	sprawdz(t, p.magazyn.ZmienNazwe(t.Context(), przepustka.Tablica(), "Plan lekcji"))
	p.OglosNazwe(przepustka)

	for _, k := range karty {
		if nazwa := k.odbierz("nazwa").Nazwa; nazwa != "Plan lekcji" {
			t.Errorf("po zmianie: %q", nazwa)
		}
	}
}
