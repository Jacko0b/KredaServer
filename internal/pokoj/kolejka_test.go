// Testy limitów jednej karty: co przepada, co rozłącza i ile wiadomości wolno wysłać.

package pokoj

import (
	"context"
	"testing"
	"time"
)

func TestNajpierwPrzepadaRuchNaZywo(t *testing.T) {
	q := nowaKolejka()
	q.dodajNaZywo([]byte("mieści się"))
	porcja := wiadomosc{dane: make([]byte, maksNaZywo), porcja: true}
	if !q.dodaj(porcja) {
		t.Fatal("porcja kawałka została odrzucona")
	}
	q.dodajNaZywo([]byte("przepada"))
	if ile := len(q.wiadomosci); ile != 2 {
		t.Fatalf("w kolejce jest %d wiadomości, a miał być jeden ruch i porcja kawałka", ile)
	}
	if !q.dodaj(wiadomosc{dane: make([]byte, maksKolejki-q.bajty)}) {
		t.Error("zmiana, która mieści się co do bajtu, została odrzucona")
	}
	if q.dodaj(wiadomosc{dane: []byte("x")}) {
		t.Error("zmiana ponad limit została przyjęta")
	}

	for _, chce := range []bool{false, true} {
		if w, jest := q.nastepna(t.Context()); !jest || w.porcja != chce {
			t.Fatalf("zdjęta wiadomość: jest=%t porcja=%t, a miało być porcja=%t", jest, w.porcja, chce)
		}
	}
	if !q.dodaj(wiadomosc{dane: []byte("x")}) {
		t.Error("po wysłaniu części kolejka nadal nie przyjmuje zmian")
	}
}

func TestKolejkaKonczySieZKontekstem(t *testing.T) {
	q := nowaKolejka()
	q.dodaj(wiadomosc{dane: []byte("x")})
	ctx, przerwij := context.WithCancel(t.Context())
	przerwij()
	if _, jest := q.nastepna(ctx); jest {
		t.Error("po końcu rozmowy kolejka oddała wiadomość")
	}
}

func TestStoWiadomosciWDowolnejSekundzie(t *testing.T) {
	var limit tempo
	start := time.Now()
	for i := range maksNaSekunde {
		if !limit.wolno(start.Add(time.Duration(i) * 9 * time.Millisecond)) {
			t.Fatalf("wiadomość %d odrzucona", i+1)
		}
	}
	if limit.wolno(start.Add(999 * time.Millisecond)) {
		t.Error("101. wiadomość w tej samej sekundzie przyjęta")
	}
	if !limit.wolno(start.Add(time.Second)) || limit.wolno(start.Add(time.Second)) {
		t.Error("po sekundzie od pierwszej wiadomości ma się zwolnić dokładnie jedno miejsce")
	}
}
