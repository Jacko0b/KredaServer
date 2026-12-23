// Testy hamulca na zgadywanie haseł. Zegar jest sztuczny, więc czekanie nic nie trwa. Hamulec jest bez losowej soli,
// żeby nicki i adresy trafiały za każdym razem na te same liczniki.

package konta

import (
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"testing"
	"testing/synctest"
	"time"
)

var (
	dom  = siecAdresu(netip.MustParseAddr("192.0.2.1"))
	obcy = siecAdresu(netip.MustParseAddr("198.51.100.7"))
)

func proba(t *testing.T, h *hamulec, nick string, adres netip.Prefix, chce time.Duration) {
	t.Helper()
	if czas, err := h.zacznij(nick, adres); err != nil || czas != chce {
		t.Errorf("%s: czekanie %s (%v), a miało być %s", nick, czas, err, chce)
	}
}

func TestKolejneProbyNickuCzekajaDluzejPodKazdymAdresem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hamulec{}
		adresy := []netip.Prefix{dom, obcy}
		for i, chce := range []time.Duration{0, 250, 500, 1000, 2000, 4000, 8000, 10_000, 10_000} {
			proba(t, h, "ola", adresy[i%2], chce*time.Millisecond)
			time.Sleep(chce * time.Millisecond)
		}
		proba(t, h, "kuba", siecAdresu(netip.MustParseAddr("203.0.113.1")), 0)

		time.Sleep(pamiecProb + time.Minute)
		proba(t, h, "ola", dom, 0)
	})
}

func TestUdanaProbaZerujeNick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hamulec{}
		proba(t, h, "ola", dom, 0)
		proba(t, h, "ola", dom, 250*time.Millisecond)
		h.udalaSie("ola", dom)
		proba(t, h, "ola", dom, 0)
	})
}

func TestAdresZwalniaPoWieluNickach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hamulec{}
		for i := range darmoweProbyAdresu + 1 {
			proba(t, h, fmt.Sprint("nick", i), dom, 0)
		}
		proba(t, h, "nastepny", dom, pierwszyOdstep)
		proba(t, h, "nastepny-stad", obcy, 0)
	})
}

func TestProbyNarazDostajaOdmowe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hamulec{}
		przyjete := 0
		for range 1000 {
			_, err := h.zacznij("ola", dom)
			if err == nil {
				przyjete++
			} else if zaDuzo, ok := errors.AsType[ZaDuzoProb](err); !ok || zaDuzo.Za <= 0 {
				t.Fatalf("odmowa bez czasu: %v", err)
			}
		}
		if przyjete > 10 {
			t.Errorf("przyjęte %d prób naraz", przyjete)
		}
	})
}

func TestZalewProbNieZajmujePamieciINieZapominaNicku(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hamulec{}
		for _, chce := range []time.Duration{0, 250, 750, 1750, 3750} {
			proba(t, h, "ola", dom, chce*time.Millisecond)
		}
		const czekanieOli = 7750 * time.Millisecond

		przed := zajetaPamiec()
		for i := range 4 * liczbaLicznikow {
			adres := netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)})
			_, _ = h.zacznij(fmt.Sprint("nick", i), siecAdresu(adres)) // odmowa też jest dobra
		}
		if po := zajetaPamiec(); po > przed+1<<20 {
			t.Errorf("po zalewie zajęte jest %d bajtów, a wcześniej było %d", po, przed)
		}

		if czas, err := h.zacznij("ola", obcy); err == nil && czas < czekanieOli {
			t.Errorf("po zalewie ola czeka %s, a miała co najmniej %s", czas, czekanieOli)
		}
	})
}

func zajetaPamiec() uint64 {
	runtime.GC()
	var stan runtime.MemStats
	runtime.ReadMemStats(&stan)
	return stan.HeapAlloc
}

func TestSiecAdresu(t *testing.T) {
	for adres, chce := range map[string]string{
		"192.0.2.1":        "192.0.2.1/32",
		"::ffff:192.0.2.1": "192.0.2.1/32",
		"2001:db8::1:2":    "2001:db8::/64",
		"fe80::1%eth0":     "fe80::/64",
	} {
		if jest := siecAdresu(netip.MustParseAddr(adres)).String(); jest != chce {
			t.Errorf("%s: %s, a miało być %s", adres, jest, chce)
		}
	}
	siecAdresu(netip.Addr{}) // pusty adres nie może zatrzymać programu
}
