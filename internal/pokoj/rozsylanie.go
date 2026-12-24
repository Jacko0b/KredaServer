// Co pokój wysyła której karcie: obecność, kawałki, zapisane zmiany i ruch na żywo. Wszystko tutaj wykonuje gorutyna pokoju.

package pokoj

import (
	"slices"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

func (p *pokoj) dodaj(k *karta) {
	p.ostatniNr++
	k.nr = p.ostatniNr
	p.karty = append(p.karty, k)
	p.oglosOsoby()
}

func (p *pokoj) usun(k *karta) {
	p.karty = slices.DeleteFunc(p.karty, func(inna *karta) bool { return inna == k })
	p.oglosOsoby()
}

func (p *pokoj) oglosOsoby() {
	obecne := make([]protokol.ObecnaKarta, len(p.karty))
	for i, k := range p.karty {
		obecne[i] = protokol.ObecnaKarta{Karta: k.nr, Nick: k.osoba.nick, Widok: k.widok}
	}
	for _, k := range p.karty {
		k.wyslij(protokol.KodujOsoby(k.nr, obecne))
	}
}

// pokazuj najpierw zapisuje kartę na zmiany wszystkich kawałków, a dopiero potem zaczyna je czytać. Nowa prośba
// zastępuje poprzednią, więc kawałków, na które karta już nie patrzy, nikt nie wczytuje.
func (p *pokoj) pokazuj(k *karta, w protokol.Kawalki) {
	k.oglada = map[string]bool{}
	for _, kawalek := range w.Kawalki {
		k.oglada[magazyn.Kawalek{X: kawalek.X, Y: kawalek.Y}.String()] = true
		k.oglada[magazyn.WszystkieKawalki] = true
	}
	k.prosby = w.Kawalki
	p.wyslijNastepnyKawalek(k)
}

func (p *pokoj) wyslanoKawalek(k *karta) {
	k.kawalekWKolejce = false
	p.wyslijNastepnyKawalek(k)
}

// wyslijNastepnyKawalek czyta kawałki po jednym, w tempie, w jakim karta je odbiera. Między nimi pokój zajmuje się
// innymi. Zapisane zmiany ogłasza ta sama gorutyna, więc odczyt nigdy nie jest starszy niż to, co karta już dostała.
func (p *pokoj) wyslijNastepnyKawalek(k *karta) {
	if k.kawalekWKolejce || len(k.prosby) == 0 {
		return
	}
	prosba := k.prosby[0]
	k.prosby = k.prosby[1:]
	odczyt, err := p.magazyn.CzytajKawalek(k.ctx, p.tablica, magazyn.Kawalek{X: prosba.X, Y: prosba.Y}, prosba.Wersja)
	if err != nil {
		k.zawiedz("odczyt kawałka", err)
		return
	}
	kawalek := protokol.WyslanyKawalek{
		X: prosba.X, Y: prosba.Y, Wersja: odczyt.Wersja, OdNowa: odczyt.OdNowa, Usuniete: odczyt.Usuniete,
		Elementy: make([]protokol.WyslanyElement, len(odczyt.Elementy)),
	}
	for i, e := range odczyt.Elementy {
		kawalek.Elementy[i] = protokol.WyslanyElement{
			ID: e.ID, Rodzaj: e.Rodzaj, Kolejnosc: e.Kolejnosc, Wersja: e.Wersja, Wyglad: []byte(e.Wyglad),
		}
	}
	dane, err := protokol.KodujKawalek(kawalek)
	if err != nil {
		k.zawiedz("kodowanie kawałka", err)
		return
	}
	k.kawalekWKolejce = true
	k.kolejka.dodajKawalek(dane)
}

// oglosZapis potwierdza listę autorowi, a innym kartom przekazuje te zmiany, które dotyczą oglądanych kawałków.
func (p *pokoj) oglosZapis(autor *karta, lista protokol.ListaZmian, zapis magazyn.Zapis) {
	zmiany := make([]protokol.WyslanaZmiana, len(zapis.Skutki)) // przy powtórzonej liście nie ma skutków ani zmian
	kolejnosc := map[uuid.UUID]int64{}
	for i, skutek := range zapis.Skutki {
		zmiana := lista.Zmiany[i]
		if zmiana.Operacja == protokol.Usun {
			zmiany[i] = protokol.WyslanaZmiana{Operacja: protokol.Usun, ID: zmiana.Element.ID}
			continue
		}
		kolejnosc[zmiana.Element.ID] = skutek.Kolejnosc
		zmiany[i] = protokol.WyslanaZmiana{Operacja: zmiana.Operacja, Element: &protokol.WyslanyElement{
			ID: zmiana.Element.ID, Rodzaj: zmiana.Element.Rodzaj, Kolejnosc: skutek.Kolejnosc, Wersja: zapis.Wersja,
			Wyglad: []byte(zmiana.Element.Wyglad),
		}}
	}
	autor.wyslij(protokol.KodujPotwierdzenie(lista.ID, zapis.Wersja, kolejnosc))
	for _, k := range p.karty {
		if k == autor {
			continue
		}
		var widoczne []protokol.WyslanaZmiana
		for i, skutek := range zapis.Skutki {
			if k.widzi(skutek.Kawalki) {
				widoczne = append(widoczne, zmiany[i])
			}
		}
		if len(widoczne) > 0 {
			k.wyslij(protokol.KodujZmiane(zapis.Wersja, widoczne))
		}
	}
}

func (p *pokoj) przekazPunkty(autor *karta, w protokol.Punkty) {
	kawalki := magazyn.Obrys(w.Obrys).Kawalki()
	dane, err := protokol.KodujPunkty(autor.nr, w)
	p.przekazNaZywo(autor, dane, err, func(k *karta) bool { return k.widzi(kawalki) })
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
