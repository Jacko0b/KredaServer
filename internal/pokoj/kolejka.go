// Kolejka wiadomości do jednej karty. Ile wolno w niej trzymać, pilnuje poczekalnia.

package pokoj

import (
	"context"
	"time"
)

type wiadomosc struct {
	dane   []byte
	porcja bool // kawałka
}

type kolejka struct {
	poczekalnia *poczekalnia
	osoba       *osoba
	przerwij    context.CancelCauseFunc // rozłącza kartę
	sygnal      chan struct{}           // coś przybyło

	// Pola niżej chroni blokada poczekalni.
	wiadomosci []wiadomosc // pierwsza zostaje tu do końca wysyłania, bo do tego czasu zajmuje pamięć
	czeka      int         // bajtów
	odKiedy    time.Time   // czeka pierwsza wiadomość. Nie zmienia się w trakcie jej wysyłania, choćby karta odbierała
}

// dodaj ustawia wiadomość, której nie wolno pominąć. Gdy brakuje na nią miejsca, poczekalnia rozłącza kartę.
func (q *kolejka) dodaj(w wiadomosc) {
	q.poczekalnia.blokada.Lock()
	defer q.poczekalnia.blokada.Unlock()
	q.wstaw(w)
}

// dodajNaZywo pomija wiadomość, gdy karta nie nadąża z odbieraniem.
func (q *kolejka) dodajNaZywo(dane []byte) {
	q.poczekalnia.blokada.Lock()
	defer q.poczekalnia.blokada.Unlock()
	if q.czeka <= maksNaZywo {
		q.wstaw(wiadomosc{dane: dane})
	}
}

func (q *kolejka) wstaw(w wiadomosc) {
	if !q.poczekalnia.kolejki[q] {
		return // karta jest już rozłączona
	}
	if len(q.wiadomosci) == 0 {
		q.odKiedy = time.Now()
	}
	q.wiadomosci = append(q.wiadomosci, w)
	q.policz(len(w.dane))
	select {
	case q.sygnal <- struct{}{}:
	default:
	}
	q.poczekalnia.pilnujLimitow(q)
}

// odpadaPrzed mówi, którą z dwóch kart rozłączyć najpierw, gdy brakuje miejsca. O remisie osób decyduje czas.
func (q *kolejka) odpadaPrzed(inna *kolejka) bool {
	if q.osoba.czeka != inna.osoba.czeka {
		return q.osoba.czeka > inna.osoba.czeka
	}
	return q.odKiedy.Before(inna.odKiedy)
}

// policz zmienia liczbę czekających bajtów jednocześnie w kolejce, u osoby i na całym serwerze.
func (q *kolejka) policz(bajty int) {
	q.czeka += bajty
	q.osoba.czeka += bajty
	q.poczekalnia.czeka += bajty
}

// pierwsza czeka na wiadomość do wysłania, a po końcu ctx zwraca false. Po wysłaniu trzeba wywołać wyslana.
func (q *kolejka) pierwsza(ctx context.Context) (wiadomosc, bool) {
	for ctx.Err() == nil {
		if w, jest := q.podejrzyj(); jest {
			return w, true
		}
		select {
		case <-q.sygnal:
		case <-ctx.Done():
		}
	}
	return wiadomosc{}, false
}

func (q *kolejka) podejrzyj() (wiadomosc, bool) {
	q.poczekalnia.blokada.Lock()
	defer q.poczekalnia.blokada.Unlock()
	if len(q.wiadomosci) == 0 {
		return wiadomosc{}, false
	}
	return q.wiadomosci[0], true
}

// wyslana zdejmuje pierwszą wiadomość.
func (q *kolejka) wyslana() {
	q.poczekalnia.blokada.Lock()
	defer q.poczekalnia.blokada.Unlock()
	if len(q.wiadomosci) == 0 {
		return // w trakcie wysyłania poczekalnia rozłączyła kartę
	}
	q.policz(-len(q.wiadomosci[0].dane))
	q.wiadomosci[0] = wiadomosc{} // żeby wysłana treść nie została w pamięci
	q.wiadomosci = q.wiadomosci[1:]
	q.odKiedy = time.Now()
}

// zamknij zwalnia miejsce i sprawia, że następne wiadomości przepadają.
func (q *kolejka) zamknij() {
	q.poczekalnia.blokada.Lock()
	defer q.poczekalnia.blokada.Unlock()
	q.poczekalnia.usun(q)
}
