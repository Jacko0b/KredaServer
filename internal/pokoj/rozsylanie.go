// Co pokój wysyła której karcie: obecność, zapisane zmiany i ruch na żywo. Kawałki są w porcje.go.
// Wszystko tutaj wykonuje gorutyna pokoju.

package pokoj

import (
	"fmt"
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
			Wyglad: zmiana.Element.Wyglad,
		}}
	}
	autor.wyslij(protokol.KodujPotwierdzenie(lista.ID, zapis.Wersja, kolejnosc))
	zakodowane := map[string][]byte{} // karty, które widzą te same zmiany, dostają jedną wspólną treść
	for _, k := range p.karty {
		if k == autor {
			continue
		}
		var widoczne []protokol.WyslanaZmiana
		var numery []byte
		for i, skutek := range zapis.Skutki {
			if k.widzi(skutek.Kawalki) {
				widoczne = append(widoczne, zmiany[i])
				numery = fmt.Append(numery, i, ",")
			}
		}
		if len(widoczne) == 0 {
			continue
		}
		dane, jest := zakodowane[string(numery)]
		if !jest {
			var err error
			if dane, err = protokol.KodujZmiane(zapis.Wersja, widoczne); err != nil {
				k.zawiedz("kodowanie zmiany", err)
				continue
			}
			zakodowane[string(numery)] = dane
		}
		k.kolejka.dodaj(wiadomosc{dane: dane})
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
