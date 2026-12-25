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
	maksSerwera = 8 << 20 // cały serwer nie przekracza przy tym 60 MB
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

// pilnujLimitow rozłącza karty, dopóki po dodaniu wiadomości do q coś przekracza limit. Gdy brakuje miejsca osobie albo
// całemu serwerowi, odpada karta, która najdłużej nie odbiera, a nie ta, do której akurat idzie wiadomość.
func (p *poczekalnia) pilnujLimitow(q *kolejka) {
	if q.czeka > maksKarty {
		p.rozlacz(q)
	}
	for q.osoba.czeka > maksOsoby {
		p.rozlacz(p.najdluzejCzeka(func(inna *kolejka) bool { return inna.osoba == q.osoba }))
	}
	for p.czeka > maksSerwera {
		p.rozlacz(p.najdluzejCzeka(func(*kolejka) bool { return true }))
	}
}

// najdluzejCzeka zwraca tę z pasujących kolejek, z której najdawniej coś wyszło. Karta, która odbiera, ma tu świeżą chwilę.
func (p *poczekalnia) najdluzejCzeka(pasuje func(*kolejka) bool) *kolejka {
	var wynik *kolejka
	for q := range p.kolejki {
		if q.czeka > 0 && pasuje(q) && (wynik == nil || q.odKiedy.Before(wynik.odKiedy)) {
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
