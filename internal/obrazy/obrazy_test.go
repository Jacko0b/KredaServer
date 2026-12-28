// Testy przyjmowania obrazów na prawdziwym folderze i bazie: limity, przerwane wysyłanie i to, co zostaje na dysku.

package obrazy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

type stanowisko struct {
	*Obrazy
	t      *testing.T
	folder string
	ola    konta.Przepustka
}

func noweStanowisko(t *testing.T) stanowisko {
	t.Helper()
	dane := filepath.Join(t.TempDir(), "dane")
	m, err := magazyn.Otworz(t.Context(), dane)
	sprawdz(t, err)
	t.Cleanup(func() { sprawdz(t, m.Zamknij()) })
	folder := filepath.Join(dane, "obrazy")
	o, err := Nowe(m, folder)
	sprawdz(t, err)
	return stanowisko{Obrazy: o, t: t, folder: folder, ola: nowaOsoba(t, m, "ola")}
}

// nowaOsoba zakłada konto z własną tablicą i zwraca przepustkę na nią.
func nowaOsoba(t *testing.T, m *magazyn.Magazyn, nick string) konta.Przepustka {
	t.Helper()
	k := konta.Nowe(m)
	const haslo = "Zielona-tablica-7319"
	skrot, err := bcrypt.GenerateFromPassword([]byte(haslo), bcrypt.MinCost) // zwykły koszt trwałby sekundy
	sprawdz(t, err)
	sprawdz(t, m.DodajKonto(t.Context(), nick, nick, skrot))
	klucz, err := k.Zaloguj(t.Context(), nick, haslo, netip.Addr{})
	sprawdz(t, err)
	osoba, err := k.Rozpoznaj(t.Context(), klucz)
	sprawdz(t, err)
	tablica, err := k.UtworzTablice(t.Context(), osoba)
	sprawdz(t, err)
	przepustka, err := k.WydajPrzepustke(t.Context(), osoba, tablica)
	sprawdz(t, err)
	return przepustka
}

func sprawdz(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (s stanowisko) przyjmij(ctx context.Context, p konta.Przepustka, plik []byte) error {
	return s.Przyjmij(ctx, p, skrotPliku(plik), bytes.NewReader(plik), int64(len(plik)))
}

// zostaly sprawdza, że w folderze są dokładnie te pliki, także licząc tymczasowe.
func (s stanowisko) zostaly(pliki ...[]byte) {
	s.t.Helper()
	jest, err := fs.Glob(os.DirFS(s.folder), "*")
	sprawdz(s.t, err)
	var chce []string
	for _, plik := range pliki {
		chce = append(chce, skrotPliku(plik))
	}
	slices.Sort(chce)
	if !slices.Equal(jest, chce) {
		s.t.Errorf("w folderze jest %q, a miało być %q", jest, chce)
	}
}

func skrotPliku(plik []byte) string {
	skrot := sha256.Sum256(plik)
	return hex.EncodeToString(skrot[:])
}

func plikPNG(t *testing.T, szerokosc int) []byte {
	t.Helper()
	var plik bytes.Buffer
	sprawdz(t, png.Encode(&plik, image.NewGray(image.Rect(0, 0, szerokosc, 1))))
	return plik.Bytes()
}

func TestPustaPrzepustkaNicNieOtwiera(t *testing.T) {
	s := noweStanowisko(t)
	plik := plikPNG(t, 1)
	sprawdz(t, s.przyjmij(t.Context(), s.ola, plik))
	if err := s.przyjmij(t.Context(), konta.Przepustka{}, plik); !errors.Is(err, errPustaPrzepustka) {
		t.Errorf("wysłanie: błąd %v", err)
	}
	if _, err := s.Uzyj(t.Context(), konta.Przepustka{}, skrotPliku(plik), ""); !errors.Is(err, errPustaPrzepustka) {
		t.Errorf("ponowne użycie: błąd %v", err)
	}
	if _, _, err := s.Otworz(t.Context(), konta.Przepustka{}, skrotPliku(plik)); !errors.Is(err, errPustaPrzepustka) {
		t.Errorf("pobranie: błąd %v", err)
	}
}

func TestPrzerwaneWysylanieNicNieZostawia(t *testing.T) {
	s := noweStanowisko(t)
	plik := plikPNG(t, 100)
	urwany := io.MultiReader(bytes.NewReader(plik[:20]), zerwane{})
	if err := s.Przyjmij(t.Context(), s.ola, skrotPliku(plik), urwany, int64(len(plik))); !errors.Is(err, ErrNiedokonczony) {
		t.Errorf("błąd %v, a miał być ErrNiedokonczony", err)
	}
	s.zostaly()
	if s.miejsce.bajty != 0 || len(s.miejsce.wysylane) != 0 {
		t.Errorf("zostało zajęte miejsce: %d bajtów, wysyłania %v", s.miejsce.bajty, s.miejsce.wysylane)
	}
}

func TestOryginalMusiBycSkrotem(t *testing.T) {
	s := noweStanowisko(t)
	plik := plikPNG(t, 1)
	sprawdz(t, s.przyjmij(t.Context(), s.ola, plik))
	dobry := skrotPliku([]byte("oryginał"))
	for _, zly := range []string{"abc", dobry[1:], dobry + "00", "x" + dobry[1:]} {
		if _, err := s.Uzyj(t.Context(), s.ola, skrotPliku(plik), zly); !errors.Is(err, ErrZlyOryginal) {
			t.Errorf("oryginał %q: błąd %v, a miał być ErrZlyOryginal", zly, err)
		}
	}
	for _, oryginal := range []string{"", dobry} {
		if skrot, err := s.Uzyj(t.Context(), s.ola, skrotPliku(plik), oryginal); err != nil || skrot != skrotPliku(plik) {
			t.Errorf("oryginał %q: skrót %q i błąd %v", oryginal, skrot, err)
		}
	}
}

// zerwane udaje połączenie, które się zerwało.
type zerwane struct{}

func (zerwane) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// Prawo może skończyć się, gdy plik jest już pod ostateczną nazwą, a wpisu jeszcze nie ma.
func TestUtrataPrawaCofaTylkoPlikBezWpisu(t *testing.T) {
	s := noweStanowisko(t)
	kuba := nowaOsoba(t, s.magazyn, "kuba")
	wspolny, nowy := plikPNG(t, 1), plikPNG(t, 2)
	sprawdz(t, s.przyjmij(t.Context(), kuba, wspolny))

	for _, plik := range [][]byte{wspolny, nowy} {
		ctx, zabierz := context.WithCancel(t.Context())
		const nazwa = przedrostekWysylanych + "test"
		sprawdz(t, os.WriteFile(filepath.Join(s.folder, nazwa), plik, 0o600))
		zabierz()
		err := s.dodaj(ctx, nazwa, s.ola.Tablica(), magazyn.Plik{Skrot: skrotPliku(plik), Typ: "image/png", Bajty: 1})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("błąd %v, a miał być context.Canceled", err)
		}
	}
	s.zostaly(wspolny)
}

func TestLimitMiejscaLiczyTakzeTrwajaceWysylania(t *testing.T) {
	s := noweStanowisko(t)
	kuba := nowaOsoba(t, s.magazyn, "kuba")
	zapisany, drugi := plikPNG(t, 1), plikPNG(t, 2)
	sprawdz(t, s.przyjmij(t.Context(), kuba, zapisany)) // liczy się jak 4096 bajtów
	s.miejsce.limit = 4096 + 1000 + int64(len(drugi))

	sprawdz(t, s.zajmijMiejsce(t.Context(), kuba.Konto(), 1001))
	if err := s.przyjmij(t.Context(), s.ola, drugi); !errors.Is(err, ErrBrakMiejsca) {
		t.Errorf("przy trwającym wysyłaniu: błąd %v, a miał być ErrBrakMiejsca", err)
	}
	s.miejsce.zwolnij(kuba.Konto(), 1001)
	sprawdz(t, s.zajmijMiejsce(t.Context(), kuba.Konto(), 1000))
	sprawdz(t, s.przyjmij(t.Context(), s.ola, drugi))
	s.zostaly(zapisany, drugi)
}

func TestJednaOsobaNieZajmujeWszystkichWysylan(t *testing.T) {
	s := noweStanowisko(t)
	for range maksNaraz {
		sprawdz(t, s.zajmijMiejsce(t.Context(), s.ola.Konto(), maksRozmiar))
	}
	plik := plikPNG(t, 1)
	if err := s.przyjmij(t.Context(), s.ola, plik); !errors.Is(err, ErrZaDuzoNaraz) {
		t.Errorf("błąd %v, a miał być ErrZaDuzoNaraz", err)
	}
	sprawdz(t, s.przyjmij(t.Context(), nowaOsoba(t, s.magazyn, "kuba"), plik))
	s.miejsce.zwolnij(s.ola.Konto(), maksRozmiar)
	sprawdz(t, s.przyjmij(t.Context(), s.ola, plik))
}

func TestStartKasujeTylkoPrzerwaneWysylania(t *testing.T) {
	s := noweStanowisko(t)
	plik := plikPNG(t, 1)
	sprawdz(t, s.przyjmij(t.Context(), s.ola, plik))
	sprawdz(t, os.WriteFile(filepath.Join(s.folder, przedrostekWysylanych+"stary"), plik[:10], 0o600))
	_, err := Nowe(s.magazyn, s.folder)
	sprawdz(t, err)
	s.zostaly(plik)
}
