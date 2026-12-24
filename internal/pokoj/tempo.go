// Limit wiadomości od jednej osoby.

package pokoj

import (
	"sync"
	"time"
)

const (
	maksNaSekunde = 100
	oknoTempa     = time.Second
)

// tempo pamięta chwile ostatnich wiadomości w tablicy używanej w kółko.
type tempo struct {
	blokada  sync.Mutex
	chwile   [maksNaSekunde]time.Time
	nastepna int // miejsce najstarszej chwili
}

// wolno mówi, czy kolejna wiadomość mieści się w limicie, i wtedy ją liczy.
func (t *tempo) wolno(teraz time.Time) bool {
	t.blokada.Lock()
	defer t.blokada.Unlock()
	if teraz.Sub(t.chwile[t.nastepna]) < oknoTempa {
		return false
	}
	t.chwile[t.nastepna] = teraz
	t.nastepna = (t.nastepna + 1) % maksNaSekunde
	return true
}
