// Poczekalnia liczy wszystko, co czeka na odebranie przez karty. Dzięki niej nieodbierający nie zapełnią pamięci serwera,
// choćby było ich wielu i każdy miał wiele kart.

package pokoj

import (
	"context"
	"sync"
)

// Ile bajtów może czekać na odebranie. Wiadomość wspólna dla kilku kart liczy się przy każdej z nich.
const (
	maksNaZywo  = 64 << 10 // gdy u karty czeka więcej, ruch na żywo przepada
	maksKarty   = 1 << 20
	maksOsoby   = 3 << 20 // mieszczą się maksPorcjiOsoby i duża zmiana wysłana na maksKart kart
	maksSerwera = 8 << 20 // mieści się maksPorcji, a cały serwer nie przekracza 60 MB
)

type poczekalnia struct {
	blokada sync.Mutex // chroni pola niżej, pola kolejek i osoba.czeka
	kolejki map[*kolejka]bool
	czeka   int
}

func nowaPoczekalnia() *poczekalnia {
	return &poczekalnia{kolejki: map[*kolejka]bool{}}
}

// nowaKolejka trzeba na koniec zamknąć.
func (p *poczekalnia) nowaKolejka(o *osoba, przerwij context.CancelCauseFunc) *kolejka {
	q := &kolejka{poczekalnia: p, osoba: o, przerwij: przerwij, sygnal: make(chan struct{}, 1)}
	p.blokada.Lock()
	defer p.blokada.Unlock()
	p.kolejki[q] = true
	return q
}

// pilnujLimitow rozłącza karty, dopóki po dodaniu wiadomości do q coś przekracza limit. Gdy brakuje miejsca na całym
// serwerze, traci ten, kto zajmuje go najwięcej, a nie ten, do kogo akurat idzie wiadomość.
func (p *poczekalnia) pilnujLimitow(q *kolejka) {
	if q.czeka > maksKarty {
		p.rozlacz(q)
	}
	for q.osoba.czeka > maksOsoby {
		p.rozlacz(p.najdluzejCzeka(q.osoba))
	}
	for p.czeka > maksSerwera {
		p.rozlacz(p.najdluzejCzeka(p.zajmujeNajwiecej()))
	}
}

func (p *poczekalnia) zajmujeNajwiecej() *osoba {
	var wynik *osoba
	for q := range p.kolejki {
		if wynik == nil || q.osoba.czeka > wynik.czeka {
			wynik = q.osoba
		}
	}
	return wynik
}

// najdluzejCzeka zwraca tę kolejkę osoby, z której najdawniej coś wyszło. Karta, która odbiera, ma tu świeżą chwilę.
func (p *poczekalnia) najdluzejCzeka(o *osoba) *kolejka {
	var wynik *kolejka
	for q := range p.kolejki {
		if q.osoba == o && q.czeka > 0 && (wynik == nil || q.odKiedy.Before(wynik.odKiedy)) {
			wynik = q
		}
	}
	return wynik
}

func (p *poczekalnia) rozlacz(q *kolejka) {
	p.usun(q)
	q.przerwij(errNieOdbiera)
}

func (p *poczekalnia) usun(q *kolejka) {
	delete(p.kolejki, q)
	q.policz(-q.czeka)
	q.wiadomosci = nil
}
