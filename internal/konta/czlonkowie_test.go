// Testy praw właściciela i wiadomości o usunięciu członka.

package konta

import (
	"errors"
	"testing"
	"uuid"
)

func osobaTestowa(t *testing.T, k *Konta, nick string) Osoba {
	t.Helper()
	if err := k.magazyn.DodajKonto(t.Context(), nick, nick, []byte("skrót")); err != nil {
		t.Fatal(err)
	}
	konto, err := k.magazyn.ZnajdzKonto(t.Context(), nick)
	if err != nil {
		t.Fatal(err)
	}
	klucz, err := k.nowaSesja(t.Context(), konto)
	if err != nil {
		t.Fatal(err)
	}
	osoba, err := k.Rozpoznaj(t.Context(), klucz)
	if err != nil {
		t.Fatal(err)
	}
	return osoba
}

func przepustka(t *testing.T, k *Konta, osoba Osoba, tablica uuid.UUID) Przepustka {
	t.Helper()
	p, err := k.WydajPrzepustke(t.Context(), osoba, tablica)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// tablicaZCzlonkiem zwraca przepustki właściciela i osoby, która weszła z zaproszenia.
func tablicaZCzlonkiem(t *testing.T, k *Konta) (wlasciciel, czlonek Przepustka) {
	t.Helper()
	ola, kuba := osobaTestowa(t, k, "ola"), osobaTestowa(t, k, "kuba")
	tablica, err := k.UtworzTablice(t.Context(), ola)
	if err != nil {
		t.Fatal(err)
	}
	wlasciciel = przepustka(t, k, ola, tablica)
	_, klucz, err := k.Zapros(t.Context(), wlasciciel, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Dolacz(t.Context(), kuba, klucz); err != nil {
		t.Fatal(err)
	}
	return wlasciciel, przepustka(t, k, kuba, tablica)
}

func TestTylkoWlascicielZarzadzaTablica(t *testing.T) {
	k := noweKonta(t)
	_, czlonek := tablicaZCzlonkiem(t, k)
	for p, chce := range map[*Przepustka]error{{}: ErrPustaPrzepustka, &czlonek: ErrTylkoWlasciciel} {
		_, _, zapros := k.Zapros(t.Context(), *p, 1)
		_, zaproszenia := k.Zaproszenia(t.Context(), *p)
		_, czlonkowie := k.Czlonkowie(t.Context(), *p)
		for nazwa, err := range map[string]error{
			"zapros":      zapros,
			"zaproszenia": zaproszenia,
			"cofnij":      k.CofnijZaproszenie(t.Context(), *p, 1),
			"czlonkowie":  czlonkowie,
			"usun":        k.UsunCzlonka(t.Context(), *p, czlonek.osoba.id),
		} {
			if !errors.Is(err, chce) {
				t.Errorf("%s: błąd %v, a miał być %v", nazwa, err, chce)
			}
		}
	}
}

func TestUsuniecieKonczyKontekstTylkoTejOsoby(t *testing.T) {
	k := noweKonta(t)
	wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
	ctxWlasciciela, wyszedl, err := k.DopokiMaPrawo(t.Context(), wlasciciel)
	if err != nil {
		t.Fatal(err)
	}
	defer wyszedl()
	ctxCzlonka, wyszedlCzlonek, err := k.DopokiMaPrawo(t.Context(), czlonek)
	if err != nil {
		t.Fatal(err)
	}
	defer wyszedlCzlonek()

	if err := k.UsunCzlonka(t.Context(), wlasciciel, wlasciciel.osoba.id); !errors.Is(err, ErrWlascicielZostaje) {
		t.Errorf("usunięcie właściciela: %v", err)
	}
	if ctxCzlonka.Err() != nil {
		t.Error("kontekst członka skończył się przed usunięciem")
	}
	if err := k.UsunCzlonka(t.Context(), wlasciciel, czlonek.osoba.id); err != nil {
		t.Fatal(err)
	}
	if ctxCzlonka.Err() == nil || ctxWlasciciela.Err() != nil {
		t.Errorf("po usunięciu członka: członek %v, właściciel %v", ctxCzlonka.Err(), ctxWlasciciela.Err())
	}
	if _, _, err := k.DopokiMaPrawo(t.Context(), czlonek); !errors.Is(err, ErrBrakTablicy) {
		t.Errorf("przepustka sprzed usunięcia: %v", err)
	}
	if _, _, err := k.DopokiMaPrawo(t.Context(), Przepustka{}); !errors.Is(err, ErrPustaPrzepustka) {
		t.Errorf("pusta przepustka: %v", err)
	}
}
