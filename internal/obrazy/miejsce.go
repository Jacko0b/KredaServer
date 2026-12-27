// Limity wysyłania: ile obrazów naraz może wysyłać jedna osoba i ile miejsca zajmą razem wszystkie pliki.

package obrazy

import (
	"context"
	"sync"
)

// maksNaraz ogranicza jedną osobę. Bez tego jej wysyłania, które stoją w połowie, zajęłyby całe wolne miejsce.
const maksNaraz = 4

// miejsce pamięta tylko to, czego nie ma jeszcze w bazie: trwające wysyłania.
type miejsce struct {
	limit int64 // bajtów na wszystkie pliki

	blokada  sync.Mutex // chroni pola niżej
	bajty    int64      // zapowiedziane przez wszystkie trwające wysyłania
	wysylane map[int64]int
}

// zajmijMiejsce rezerwuje bajty na jedno wysyłanie, aż do miejsce.zwolnij.
func (o *Obrazy) zajmijMiejsce(ctx context.Context, konto, bajty int64) error {
	zapowiedziane, err := o.miejsce.zapowiedz(konto, bajty)
	if err != nil {
		return err
	}
	// Dopiero po zapowiedzi: obraz, który w tej chwili trafia do bazy, policzy się dwa razy, ale nigdy zero.
	zapisane, err := o.magazyn.MiejscePlikow(ctx)
	if err == nil && zapisane+zapowiedziane > o.miejsce.limit {
		err = ErrBrakMiejsca
	}
	if err != nil {
		o.miejsce.zwolnij(konto, bajty)
	}
	return err
}

// zapowiedz zwraca, ile bajtów mają razem wszystkie trwające wysyłania.
func (m *miejsce) zapowiedz(konto, bajty int64) (int64, error) {
	m.blokada.Lock()
	defer m.blokada.Unlock()
	if m.wysylane[konto] >= maksNaraz {
		return 0, ErrZaDuzoNaraz
	}
	m.wysylane[konto]++
	m.bajty += bajty
	return m.bajty, nil
}

func (m *miejsce) zwolnij(konto, bajty int64) {
	m.blokada.Lock()
	defer m.blokada.Unlock()
	m.bajty -= bajty
	m.wysylane[konto]--
	if m.wysylane[konto] == 0 {
		delete(m.wysylane, konto)
	}
}
