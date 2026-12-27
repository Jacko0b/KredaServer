// Wysyłanie kawałków porcjami. Karta ma w kolejce najwyżej jedną, a następną pokój czyta dopiero po jej odebraniu.

package pokoj

import (
	"context"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

const (
	maksPorcji      = 8 // tyle serwer naraz czyta z bazy i koduje
	maksPorcjiOsoby = 2 // tyle naraz czeka na odebranie przez karty jednej osoby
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

// zajmijWolne nie czeka: zwraca false, gdy wszystkie miejsca są zajęte.
func (m miejsca) zajmijWolne() bool {
	select {
	case m <- struct{}{}:
		return true
	default:
		return false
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

// wyslijPorcje zajmuje miejsce osoby do końca wysyłania, także po rozłączeniu, bo do tego czasu porcja jest w pamięci.
func (k *karta) wyslijPorcje() {
	if k.osoba.porcje.zajmij(k.ctx) != nil {
		return
	}
	defer k.osoba.porcje.zwolnij()
	ustawiona := make(chan bool)
	k.pokoj.zlec(func() { ustawiona <- k.pokoj.ustawPorcje(k) })
	if !<-ustawiona {
		return
	}
	select {
	case <-k.porcjaWyslana:
	case <-k.koniecWysylania:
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

// ustawPorcje czyta następną porcję i mówi, czy ustawiła ją w kolejce karty. Zapisane zmiany ogłasza ta sama gorutyna,
// więc odczyt nigdy nie jest starszy niż to, co karta już dostała.
//
// Wspólne miejsce zajmuje dopiero tutaj, tylko na pracę serwera. Karta, która zajęłaby je wcześniej, trzymałaby je,
// stojąc w kolejce do pokoju, a wtedy jedna zajęta tablica wstrzymywałaby pozostałe.
func (p *pokoj) ustawPorcje(k *karta) bool {
	if len(k.prosby) == 0 { // ostatnia prośba karty mogła być pusta
		return false
	}
	if p.porcje.zajmij(k.ctx) != nil {
		return false
	}
	defer p.porcje.zwolnij()
	pierwsza := &k.prosby[0]
	odczyt, err := p.magazyn.CzytajKawalek(k.ctx, p.tablica, pierwsza.kawalek, pierwsza.postep)
	if err != nil {
		k.zawiedz("odczyt kawałka", err)
		return false
	}
	dane, err := protokol.KodujKawalek(doWyslania(pierwsza.kawalek, odczyt))
	if err != nil {
		k.zawiedz("kodowanie kawałka", err)
		return false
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
	return true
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
