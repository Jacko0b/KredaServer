// Kolejka wiadomości do jednej karty. Ma stały limit, więc kto nie odbiera, nie zajmuje pamięci serwera.

package pokoj

import (
	"context"
	"sync"
)

const (
	maksKolejki = 1 << 20  // bajtów
	maksNaZywo  = 64 << 10 // gdy czeka więcej bajtów, ruch na żywo przepada
)

type wiadomosc struct {
	dane   []byte
	porcja bool // kawałka
}

type kolejka struct {
	sygnal chan struct{} // coś przybyło

	blokada    sync.Mutex // chroni pola niżej
	wiadomosci []wiadomosc
	bajty      int
}

func nowaKolejka() *kolejka {
	return &kolejka{sygnal: make(chan struct{}, 1)}
}

// dodaj zwraca false, gdy wiadomość się nie mieści. Nie wolno jej wtedy pominąć, trzeba rozłączyć kartę.
func (q *kolejka) dodaj(w wiadomosc) bool {
	return q.wstaw(w, maksKolejki-len(w.dane))
}

// dodajNaZywo pomija wiadomość, gdy karta nie nadąża z odbieraniem.
func (q *kolejka) dodajNaZywo(dane []byte) {
	q.wstaw(wiadomosc{dane: dane}, maksNaZywo)
}

// wstaw dodaje wiadomość tylko wtedy, gdy czeka najwyżej tyle bajtów.
func (q *kolejka) wstaw(w wiadomosc, najwyzejCzeka int) bool {
	q.blokada.Lock()
	defer q.blokada.Unlock()
	if q.bajty > najwyzejCzeka {
		return false
	}
	q.wiadomosci = append(q.wiadomosci, w)
	q.bajty += len(w.dane)
	select {
	case q.sygnal <- struct{}{}:
	default:
	}
	return true
}

// nastepna czeka na wiadomość do wysłania, a po końcu ctx zwraca false.
func (q *kolejka) nastepna(ctx context.Context) (wiadomosc, bool) {
	for ctx.Err() == nil {
		if w, jest := q.zdejmij(); jest {
			return w, true
		}
		select {
		case <-q.sygnal:
		case <-ctx.Done():
		}
	}
	return wiadomosc{}, false
}

func (q *kolejka) zdejmij() (wiadomosc, bool) {
	q.blokada.Lock()
	defer q.blokada.Unlock()
	if len(q.wiadomosci) == 0 {
		return wiadomosc{}, false
	}
	w := q.wiadomosci[0]
	q.wiadomosci[0] = wiadomosc{} // żeby wysłana treść nie została w pamięci
	q.wiadomosci = q.wiadomosci[1:]
	q.bajty -= len(w.dane)
	return w, true
}
