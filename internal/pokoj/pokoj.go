// Pokój: jedna otwarta tablica. Jej stan rusza tylko jedna gorutyna, która po kolei wykonuje zlecenia kart.

package pokoj

import (
	"context"
	"errors"
	"sync"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

// maksZWygladem ogranicza, ile list, których elementy trzeba odczytać z bazy, serwer naraz zapisuje i rozsyła. Każda może
// mieć w pamięci kilka MB, a bez tego limitu jedna transakcja zebrałaby je ze wszystkich tablic.
const maksZWygladem = 2

type pokoj struct {
	magazyn  *magazyn.Magazyn
	tablica  uuid.UUID
	zlecenia chan func()
	zapisy   context.Context // skończony, gdy na zapis nie ma już czasu

	// Wspólne dla wszystkich pokoi.
	porcje      miejsca
	zWygladem   miejsca
	poczekalnia *poczekalnia

	// zapis obejmuje zapisanie listy i przekazanie jej innym. Dzięki temu karty dostają zmiany w kolejności wersji,
	// a czekanie na bazę nie wstrzymuje ruchu na żywo.
	zapis sync.Mutex

	// Pola niżej rusza tylko gorutyna pokoju.
	karty     []*karta
	ostatniNr int64
}

func nowyPokoj(wspolne *Pokoje, tablica uuid.UUID) *pokoj {
	p := &pokoj{
		magazyn:     wspolne.magazyn,
		tablica:     tablica,
		zlecenia:    make(chan func()),
		zapisy:      wspolne.zapisy,
		porcje:      wspolne.porcje,
		zWygladem:   wspolne.zWygladem,
		poczekalnia: wspolne.poczekalnia,
	}
	go func() {
		for zlecenie := range p.zlecenia {
			zlecenie()
		}
	}()
	return p
}

// zlec przekazuje pracę gorutynie pokoju. Wraca, gdy ją przyjęła, więc następne zlecenie wykona się później.
func (p *pokoj) zlec(zlecenie func()) {
	p.zlecenia <- zlecenie
}

// zamknij wolno wywołać dopiero, gdy żadna karta nie korzysta z pokoju.
func (p *pokoj) zamknij() {
	close(p.zlecenia)
}

// zapisz czeka na zapis listy, a potem potwierdza ją autorowi i przekazuje oglądającym. Lista odebrana przed
// rozłączeniem autora zapisuje się i dociera do innych mimo rozłączenia, chyba że serwer kończy pracę i brakuje czasu.
func (p *pokoj) zapisz(autor *karta, lista protokol.ListaZmian) {
	p.zapis.Lock()
	defer p.zapis.Unlock()
	if lista.CzytaWyglad() {
		// Dopiero po p.zapis, żeby listy czekające na jedną tablicę nie zajmowały miejsc pozostałym.
		if err := p.zWygladem.zajmij(p.zapisy); err != nil {
			autor.zawiedz("czekanie na miejsce dla listy z wyglądem z bazy", err)
			return
		}
		defer p.zWygladem.zwolnij()
	}
	zapis, err := p.magazyn.Zapisz(p.zapisy, doZapisu(p.tablica, autor.osoba.konto, lista))
	switch {
	case err == nil:
		ogloszony := make(chan struct{})
		p.zlec(func() {
			defer close(ogloszony)
			p.oglosZapis(autor, lista, zapis)
		})
		<-ogloszony // do tego czasu elementy odczytane z bazy są w pamięci
	case errors.Is(err, magazyn.ErrBrakElementu), errors.Is(err, magazyn.ErrElementIstnieje),
		errors.Is(err, magazyn.ErrPozaTablica), errors.Is(err, magazyn.ErrZaDuzaLista), errors.Is(err, magazyn.ErrBrakObrazu),
		errors.Is(err, magazyn.ErrZlyCel):
		autor.odrzuc(lista.ID, err)
	default:
		autor.zawiedz("zapis listy zmian", err)
	}
}

func doZapisu(tablica uuid.UUID, autor int64, lista protokol.ListaZmian) magazyn.Lista {
	l := magazyn.Lista{ID: lista.ID, Tablica: tablica, Autor: autor}
	for _, z := range lista.Zmiany {
		l.Zmiany = append(l.Zmiany, magazyn.Zmiana{
			Operacja: magazyn.Operacja(z.Operacja),
			Miejsce:  magazyn.Punkt(z.Miejsce),
			Lista:    z.Lista,
			Element: magazyn.Element{
				ID:     z.Element.ID,
				Rodzaj: z.Element.Rodzaj,
				Obrys:  magazyn.Obrys(z.Element.Obrys),
				Wyglad: z.Element.Wyglad,
				Obraz:  z.Element.Obraz,

				Przypiecia: przypieciaDoZapisu(z.Element.Przypiecia),
			},
		})
	}
	return l
}

func przypieciaDoZapisu(przypiecia protokol.Przypiecia) map[magazyn.KoniecStrzalki]magazyn.Przypiecie {
	doZapisu := make(map[magazyn.KoniecStrzalki]magazyn.Przypiecie, len(przypiecia))
	for koniec, p := range przypiecia {
		doZapisu[magazyn.KoniecStrzalki(koniec)] = magazyn.Przypiecie{Cel: p.Element, X: p.X, Y: p.Y}
	}
	return doZapisu
}
