// Co pokój wysyła której karcie: obecność, nazwę tablicy, zapisane zmiany i ruch na żywo. Kawałki są w porcje.go.
// Wszystko tutaj wykonuje gorutyna pokoju.

package pokoj

import (
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

func (p *pokoj) dodaj(k *karta) {
	p.ostatniNr++
	k.nr = p.ostatniNr
	k.kolor = p.kolorDla(k.osoba)
	p.karty = append(p.karty, k)
	p.oglosOsoby()
	p.wyslijNazwe(k)
}

// kolorDla daje osobie kolor jej pozostałych kart, a przy pierwszej najmniejszy numer, którego nie ma nikt obecny.
func (p *pokoj) kolorDla(o *osoba) int {
	zajete := map[int]bool{}
	for _, k := range p.karty {
		if k.osoba.konto == o.konto {
			return k.kolor
		}
		zajete[k.kolor] = true
	}
	kolor := 0
	for zajete[kolor] {
		kolor++
	}
	return kolor
}

func (p *pokoj) usun(k *karta) {
	p.karty = slices.DeleteFunc(p.karty, func(inna *karta) bool { return inna == k })
	p.oglosOsoby()
}

func (p *pokoj) oglosOsoby() {
	teraz := time.Now()
	obecne := make([]protokol.ObecnaKarta, len(p.karty))
	for i, k := range p.karty {
		obecne[i] = protokol.ObecnaKarta{
			Karta: k.nr, Konto: k.osoba.konto, Nick: k.osoba.nick, Kolor: k.kolor, Widok: k.widokPo(teraz),
		}
	}
	for _, k := range p.karty {
		k.wyslij(protokol.KodujOsoby(k.nr, obecne))
	}
}

// wyslijNazwe czyta nazwę z bazy i ustawia ją w kolejkach kart. Robi to gorutyna pokoju, więc przy dwóch zmianach naraz
// ostatnia wysłana nazwa jest zawsze tą z bazy. Odczyt jednego wiersza nie wstrzymuje ruchu na żywo.
func (p *pokoj) wyslijNazwe(karty ...*karta) {
	// Bez kontekstu jednej karty: jej rozłączenie nie może zabrać nazwy pozostałym.
	nazwa, err := p.magazyn.NazwaTablicy(p.zapisy, p.tablica)
	if err != nil {
		for _, k := range karty {
			k.zawiedz("odczyt nazwy tablicy", err)
		}
		return
	}
	dane, err := protokol.KodujNazwe(nazwa)
	for _, k := range karty {
		k.wyslij(dane, err)
	}
}

// oglosZapis potwierdza listę autorowi, a innym kartom przekazuje te zmiany, które dotyczą oglądanych kawałków. Strzałki,
// które serwer dopasował sam, dostaje też autor.
func (p *pokoj) oglosZapis(autor *karta, lista protokol.ListaZmian, zapis magazyn.Zapis) {
	dopasowane := dopasowaneStrzalki(zapis)
	if widoczne, _ := autor.widoczneZmiany(dopasowane, zapis.Dopasowane); len(widoczne) > 0 {
		// Przed potwierdzeniem, żeby strzałka nie mignęła w dawnym miejscu. Wersja jest poprzednia, bo o reszcie listy mówi
		// dopiero potwierdzenie, a połączenie może się zerwać między nimi.
		autor.wyslij(protokol.KodujZmiane(zapis.Wersja-1, widoczne))
	}
	autor.wyslij(protokol.KodujPotwierdzenie(lista.ID, zapis.Wersja, kolejnoscElementow(lista, zapis)))

	zmiany := append(zapisaneZmiany(lista, zapis), dopasowane...)
	skutki := slices.Concat(zapis.Skutki, zapis.Dopasowane)
	grupy := map[string][]*karta{} // karty, które widzą te same zmiany, dostają jedną wspólną treść
	for _, k := range p.karty {
		widoczne, numery := k.widoczneZmiany(zmiany, skutki)
		if k == autor || len(widoczne) == 0 {
			continue
		}
		if zapis.BezWygladu {
			// Zmiana nie zmieściłaby się w kolejce karty. Po powrocie karta dostanie ją w porcjach kawałków.
			k.przerwij(errNieOdbiera)
			continue
		}
		grupy[numery] = append(grupy[numery], k)
	}
	// Treść grupy trafia do kolejek, zanim powstanie następna, więc poczekalnia ogranicza pamięć na wszystkie naraz.
	for _, karty := range grupy {
		widoczne, _ := karty[0].widoczneZmiany(zmiany, skutki)
		dane, err := protokol.KodujZmiane(zapis.Wersja, widoczne)
		for _, k := range karty {
			k.wyslij(dane, err)
		}
	}
}

// kolejnoscElementow podaje miejsce elementów, które po zapisie są na tablicy. Lista wysłana ponownie
// nie ma skutków i dostaje nil.
func kolejnoscElementow(lista protokol.ListaZmian, zapis magazyn.Zapis) map[uuid.UUID]int64 {
	if zapis.Skutki == nil {
		return nil
	}
	kolejnosc := map[uuid.UUID]int64{}
	for i, skutek := range zapis.Skutki {
		if skutek.Kolejnosc != 0 {
			kolejnosc[lista.Zmiany[i].Element.ID] = skutek.Kolejnosc
		}
	}
	return kolejnosc
}

// zapisaneZmiany składa zmiany dla innych kart, po jednej na każdy skutek zapisu. Zmiana położenia albo kolejności staje się
// zmianą całego elementu, bo karta, która patrzy tylko na nowe miejsce, jeszcze go nie zna.
func zapisaneZmiany(lista protokol.ListaZmian, zapis magazyn.Zapis) []protokol.WyslanaZmiana {
	zmiany := make([]protokol.WyslanaZmiana, len(zapis.Skutki))
	for i, skutek := range zapis.Skutki {
		zmiana := lista.Zmiany[i]
		if zmiana.Operacja == protokol.Usun {
			zmiany[i] = protokol.WyslanaZmiana{Operacja: protokol.Usun, ID: zmiana.Element.ID}
			continue
		}
		element := protokol.WyslanyElement{Rodzaj: zmiana.Element.Rodzaj, Wyglad: zmiana.Element.Wyglad}
		if skutek.ZBazy != nil {
			element = elementDoWyslania(*skutek.ZBazy)
		}
		element.ID, element.Kolejnosc, element.Wersja = zmiana.Element.ID, skutek.Kolejnosc, zapis.Wersja
		operacja := zmiana.Operacja
		if operacja != protokol.Dodaj {
			operacja = protokol.Zmien
		}
		zmiany[i] = protokol.WyslanaZmiana{Operacja: operacja, Element: &element}
	}
	return zmiany
}

func dopasowaneStrzalki(zapis magazyn.Zapis) []protokol.WyslanaZmiana {
	zmiany := make([]protokol.WyslanaZmiana, len(zapis.Dopasowane))
	for i, skutek := range zapis.Dopasowane {
		element := elementDoWyslania(*skutek.ZBazy)
		zmiany[i] = protokol.WyslanaZmiana{Operacja: protokol.Zmien, Element: &element}
	}
	return zmiany
}

func elementDoWyslania(e magazyn.Element) protokol.WyslanyElement {
	przypiecia := make(protokol.Przypiecia, len(e.Przypiecia))
	for koniec, p := range e.Przypiecia {
		przypiecia[string(koniec)] = protokol.Przypiecie{Element: p.Cel, X: p.X, Y: p.Y}
	}
	return protokol.WyslanyElement{
		ID: e.ID, Rodzaj: e.Rodzaj, Kolejnosc: e.Kolejnosc, Wersja: e.Wersja, Wyglad: e.Wyglad, Przypiecia: przypiecia,
	}
}

// widoczneZmiany wybiera zmiany z oglądanych kawałków. Numery wybranych są takie same u kart, które widzą to samo.
func (k *karta) widoczneZmiany(zmiany []protokol.WyslanaZmiana, skutki []magazyn.Skutek) (widoczne []protokol.WyslanaZmiana, numery string) {
	var wybrane []byte
	for i, skutek := range skutki {
		if k.widzi(skutek.Kawalki) {
			widoczne = append(widoczne, zmiany[i])
			wybrane = fmt.Append(wybrane, i, ",")
		}
	}
	return widoczne, string(wybrane)
}

func (p *pokoj) przekazPunkty(autor *karta, w protokol.Punkty) {
	kawalki := magazyn.Obrys(w.Obrys).Kawalki()
	dane, err := protokol.KodujPunkty(autor.nr, w)
	p.przekazNaZywo(autor, dane, err, func(k *karta) bool { return k.widzi(kawalki) })
}

func (p *pokoj) przekazLaser(autor *karta, w protokol.Laser) {
	kawalki := magazyn.Obrys(w.Obrys).Kawalki()
	dane, err := protokol.KodujLaser(autor.nr, w)
	p.przekazNaZywo(autor, dane, err, func(k *karta) bool { return k.widzi(kawalki) })
}

// przekazPorzucenie mówi o tym wszystkim, bo pokój nie pamięta, przez które kawałki szła kreska.
func (p *pokoj) przekazPorzucenie(autor *karta, w protokol.Porzuc) {
	dane, err := protokol.KodujPorzuc(autor.nr, w)
	p.przekazNaZywo(autor, dane, err, func(*karta) bool { return true })
}

// przekazKursor zawiadamia też tych, u których kursor był przedtem, bo inaczej zostałby u nich na zawsze.
func (p *pokoj) przekazKursor(autor *karta, w protokol.Kursor) {
	nowe := magazyn.Obrys{X0: w.X, Y0: w.Y, X1: w.X, Y1: w.Y}.Kawalki()
	kawalki := slices.Concat(autor.kawalkiPodKursor, nowe)
	autor.kawalkiPodKursor = nowe
	dane, err := protokol.KodujKursor(autor.nr, w)
	p.przekazNaZywo(autor, dane, err, func(k *karta) bool { return k.widzi(kawalki) })
}

// przekazWidok mówi o widoku wszystkim, bo do czyjegoś widoku można przejść z każdego miejsca tablicy.
func (p *pokoj) przekazWidok(autor *karta, w protokol.Widok) {
	autor.widok = &w
	autor.widokOdebrano = time.Now()
	dane, err := protokol.KodujWidok(autor.nr, w)
	p.przekazNaZywo(autor, dane, err, func(*karta) bool { return true })
}

func (p *pokoj) przekazNaZywo(autor *karta, dane []byte, err error, dlaKogo func(*karta) bool) {
	if err != nil {
		autor.zawiedz("kodowanie ruchu na żywo", err)
		return
	}
	for _, k := range p.karty {
		if k != autor && dlaKogo(k) {
			k.kolejka.dodajNaZywo(dane)
		}
	}
}

func (k *karta) widzi(kawalki []string) bool {
	return slices.ContainsFunc(kawalki, func(nazwa string) bool { return k.oglada[nazwa] })
}
