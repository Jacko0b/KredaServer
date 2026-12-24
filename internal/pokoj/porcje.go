// Wysyłanie kawałków porcjami. Karta ma w kolejce najwyżej jedną, a następną pokój czyta dopiero po jej odebraniu.

package pokoj

import (
	"context"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

// Ile porcji może naraz czekać na odebranie. Osobny limit osoby sprawia, że jej nieodbierające karty wstrzymują tylko
// ją samą.
const (
	maksPorcji      = 8
	maksPorcjiOsoby = 2
)

// miejsca to kanał o pojemności równej liczbie miejsc.
type miejsca chan struct{}

// zajmij czeka na wolne miejsce, dopóki rozmowa trwa.
func (m miejsca) zajmij(ctx context.Context) error {
	select {
	case m <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m miejsca) zwolnij() {
	<-m
}

// prosba to kawałek, którego karta nie zna jeszcze w całości.
type prosba struct {
	kawalek magazyn.Kawalek
	postep  magazyn.Postep
}

// wczytuj wysyła karcie porcje, dopóki trwa rozmowa. Czeka tu, a nie w gorutynie pokoju, żeby nie wstrzymywać innych.
func (k *karta) wczytuj() {
	for {
		select {
		case <-k.doWczytania:
			k.wyslijPorcje()
		case <-k.ctx.Done():
			return
		}
	}
}

// wyslijPorcje zajmuje miejsca od przeczytania porcji z bazy do jej wysłania.
func (k *karta) wyslijPorcje() {
	if k.osoba.porcje.zajmij(k.ctx) != nil {
		return
	}
	defer k.osoba.porcje.zwolnij()
	if k.pokoj.porcje.zajmij(k.ctx) != nil {
		return
	}
	defer k.pokoj.porcje.zwolnij()
	k.pokoj.zlec(func() { k.pokoj.ustawPorcje(k) })
	select {
	case <-k.porcjaWyslana:
	case <-k.ctx.Done():
	}
}

// porcjaGotowa pozwala karcie poprosić o następną porcję. Po końcu rozmowy nikt już na to nie czeka, a wołający, w tym
// gorutyna pokoju, nie może przez to stanąć.
func (k *karta) porcjaGotowa() {
	select {
	case k.porcjaWyslana <- struct{}{}:
	case <-k.ctx.Done():
	}
}

// pokazuj najpierw zapisuje kartę na zmiany wszystkich kawałków, a dopiero potem zaczyna je czytać. Nowa prośba
// zastępuje poprzednią, więc kawałków, na które karta już nie patrzy, nikt nie wczytuje.
func (p *pokoj) pokazuj(k *karta, w protokol.Kawalki) {
	// Kto nie patrzy na żaden kawałek, nie dostaje też zmian elementów, które należą do wszystkich.
	k.oglada = map[string]bool{magazyn.WszystkieKawalki: len(w.Kawalki) > 0}
	k.prosby = nil
	for _, prosi := range w.Kawalki {
		kawalek := magazyn.Kawalek{X: prosi.X, Y: prosi.Y}
		k.oglada[kawalek.String()] = true
		k.prosby = append(k.prosby, prosba{kawalek: kawalek, postep: magazyn.Postep{Od: prosi.Wersja}})
	}
	k.poprosOPorcje()
}

func (k *karta) poprosOPorcje() {
	select {
	case k.doWczytania <- struct{}{}:
	default: // prośba już czeka
	}
}

// ustawPorcje czyta następną porcję i ustawia ją w kolejce karty. Zapisane zmiany ogłasza ta sama gorutyna, więc odczyt
// nigdy nie jest starszy niż to, co karta już dostała.
func (p *pokoj) ustawPorcje(k *karta) {
	if len(k.prosby) == 0 { // ostatnia prośba karty mogła być pusta
		k.porcjaGotowa()
		return
	}
	pierwsza := &k.prosby[0]
	odczyt, err := p.magazyn.CzytajKawalek(k.ctx, p.tablica, pierwsza.kawalek, pierwsza.postep)
	if err != nil {
		k.zawiedz("odczyt kawałka", err)
		return
	}
	dane, err := protokol.KodujKawalek(doWyslania(pierwsza.kawalek, odczyt))
	if err != nil {
		k.zawiedz("kodowanie kawałka", err)
		return
	}
	k.kolejka.dodaj(wiadomosc{dane: dane, porcja: true})

	if odczyt.Dalej {
		pierwsza.postep = odczyt.Postep
	} else {
		k.prosby = k.prosby[1:]
	}
	if len(k.prosby) > 0 {
		k.poprosOPorcje()
	}
}

func doWyslania(k magazyn.Kawalek, odczyt magazyn.Odczyt) protokol.WyslanyKawalek {
	wyslany := protokol.WyslanyKawalek{
		X: k.X, Y: k.Y, Wersja: odczyt.Wersja, OdNowa: odczyt.OdNowa, Dalej: odczyt.Dalej, Usuniete: odczyt.Usuniete,
		Elementy: make([]protokol.WyslanyElement, len(odczyt.Elementy)),
	}
	for i, e := range odczyt.Elementy {
		wyslany.Elementy[i] = protokol.WyslanyElement{
			ID: e.ID, Rodzaj: e.Rodzaj, Kolejnosc: e.Kolejnosc, Wersja: e.Wersja, Wyglad: e.Wyglad,
		}
	}
	return wyslany
}
