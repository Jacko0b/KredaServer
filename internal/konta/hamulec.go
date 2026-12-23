// Hamulec na zgadywanie haseł: im więcej nieudanych prób, tym dłużej czeka następna. Liczy osobno dla nicku i dla adresu,
// w stałej liczbie liczników, więc liczba prób nie zmienia zajętej pamięci.

package konta

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/netip"
	"sync"
	"time"
)

const (
	pierwszyOdstep     = 250 * time.Millisecond // każdy następny jest dwa razy dłuższy
	najdluzszyOdstep   = 10 * time.Second
	najdluzszeCzekanie = 30 * time.Second // dłużej nie trzymamy żądania, tylko odmawiamy
	pamiecProb         = 15 * time.Minute // po takiej ciszy liczymy od nowa
	darmoweProbyAdresu = 10               // spod jednego adresu może łączyć się wiele osób, np. przez proxy
	dlugoscSieciIPv6   = 64               // tyle dostaje zwykle jeden odbiorca
	dlugoscSieciIPv4   = 32
	liczbaLicznikow    = 1 << 16 // tyle różnych numerów daje numerLicznika
)

// ZaDuzoProb znaczy, że kolejka prób jest pełna i trzeba spróbować ponownie po podanym czasie.
type ZaDuzoProb struct {
	Za time.Duration
}

func (z ZaDuzoProb) Error() string {
	return fmt.Sprintf("za dużo prób logowania, kolejna za %s", z.Za)
}

type proby struct {
	nieudane int
	nastepna time.Time // najwcześniejszy początek kolejnej próby
}

// hamulec wybiera licznik skrótem. Nicki, które trafią na ten sam, czekają razem, więc zalew prób nie skraca czekania.
type hamulec struct {
	sol     [sha256.Size]byte // losowa, żeby nikt nie umiał dobrać nicku do cudzego licznika
	blokada sync.Mutex
	nicki   [liczbaLicznikow]proby
	adresy  [liczbaLicznikow]proby
}

func nowyHamulec() *hamulec {
	h := &hamulec{}
	_, _ = rand.Read(h.sol[:]) // nigdy nie zwraca błędu
	return h
}

// zacznij mówi, ile ma poczekać ta próba. Od razu liczy ją jako nieudaną, żeby wysłanie wielu naraz nic nie dawało.
func (h *hamulec) zacznij(nick string, adres netip.Prefix) (time.Duration, error) {
	h.blokada.Lock()
	defer h.blokada.Unlock()
	teraz := time.Now()
	probyNicku, probyAdresu := h.liczniki(nick, adres)

	poczatek := pozniejsza(teraz, pozniejsza(probyNicku.nastepna, probyAdresu.nastepna))
	czekanie := poczatek.Sub(teraz)
	if czekanie > najdluzszeCzekanie {
		return 0, ZaDuzoProb{Za: czekanie - najdluzszeCzekanie}
	}
	probyNicku.dolicz(teraz, 0)
	probyAdresu.dolicz(teraz, darmoweProbyAdresu)
	return czekanie, nil
}

// udalaSie cofa skutek udanej próby. Adres pamięta wcześniejsze, bo mogły dotyczyć innych kont.
func (h *hamulec) udalaSie(nick string, adres netip.Prefix) {
	h.blokada.Lock()
	defer h.blokada.Unlock()
	probyNicku, probyAdresu := h.liczniki(nick, adres)
	*probyNicku = proby{}
	probyAdresu.nieudane--
}

func (h *hamulec) liczniki(nick string, adres netip.Prefix) (probyNicku, probyAdresu *proby) {
	return &h.nicki[h.numerLicznika(nick)], &h.adresy[h.numerLicznika(adres.String())]
}

func (h *hamulec) numerLicznika(klucz string) uint16 {
	skrot := sha256.Sum256(append(h.sol[:], klucz...))
	return binary.BigEndian.Uint16(skrot[:])
}

func (p *proby) dolicz(teraz time.Time, darmowe int) {
	if teraz.Sub(p.nastepna) > pamiecProb {
		p.nieudane = 0
	}
	p.nieudane++
	p.nastepna = pozniejsza(teraz, p.nastepna).Add(odstep(p.nieudane - darmowe))
}

func odstep(nieudane int) time.Duration {
	if nieudane <= 0 {
		return 0
	}
	czas := pierwszyOdstep
	for i := 1; i < nieudane && czas < najdluzszyOdstep; i++ {
		czas *= 2
	}
	return min(czas, najdluzszyOdstep)
}

func pozniejsza(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// siecAdresu łączy adresy, które może mieć naraz jedna osoba.
func siecAdresu(adres netip.Addr) netip.Prefix {
	dlugosc := dlugoscSieciIPv6
	if adres = adres.Unmap(); adres.Is4() {
		dlugosc = dlugoscSieciIPv4
	}
	siec, _ := adres.WithZone("").Prefix(dlugosc) // błąd tylko dla pustego adresu, a wszystkie puste liczą się razem
	return siec
}
