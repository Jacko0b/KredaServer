// Hamulec na zgadywanie haseł: im więcej nieudanych prób, tym dłużej czeka następna. Liczy osobno dla nicku i dla adresu.

package konta

import (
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

type hamulec struct {
	blokada sync.Mutex
	nicki   map[string]proby
	adresy  map[netip.Prefix]proby
}

func nowyHamulec() *hamulec {
	return &hamulec{nicki: map[string]proby{}, adresy: map[netip.Prefix]proby{}}
}

// zacznij mówi, ile ma poczekać ta próba. Od razu liczy ją jako nieudaną, żeby wysłanie wielu naraz nic nie dawało.
func (h *hamulec) zacznij(nick string, adres netip.Prefix) (time.Duration, error) {
	h.blokada.Lock()
	defer h.blokada.Unlock()
	teraz := time.Now()
	usunDawne(h.nicki, teraz)
	usunDawne(h.adresy, teraz)

	poczatek := pozniejsza(teraz, pozniejsza(h.nicki[nick].nastepna, h.adresy[adres].nastepna))
	czekanie := poczatek.Sub(teraz)
	if czekanie > najdluzszeCzekanie {
		return 0, ZaDuzoProb{Za: czekanie - najdluzszeCzekanie}
	}
	h.nicki[nick] = h.nicki[nick].zKolejna(teraz, 0)
	h.adresy[adres] = h.adresy[adres].zKolejna(teraz, darmoweProbyAdresu)
	return czekanie, nil
}

// udalaSie cofa skutek udanej próby. Adres pamięta wcześniejsze, bo mogły dotyczyć innych kont.
func (h *hamulec) udalaSie(nick string, adres netip.Prefix) {
	h.blokada.Lock()
	defer h.blokada.Unlock()
	delete(h.nicki, nick)
	if p, jest := h.adresy[adres]; jest {
		p.nieudane--
		h.adresy[adres] = p
	}
}

func (p proby) zKolejna(teraz time.Time, darmowe int) proby {
	p.nieudane++
	p.nastepna = pozniejsza(teraz, p.nastepna).Add(odstep(p.nieudane - darmowe))
	return p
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

func usunDawne[K comparable](wpisy map[K]proby, teraz time.Time) {
	for klucz, p := range wpisy {
		if teraz.Sub(p.nastepna) > pamiecProb {
			delete(wpisy, klucz)
		}
	}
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
