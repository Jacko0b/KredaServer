// Testy bazy na prawdziwym pliku. Każdy test ma własny folder tymczasowy.

package magazyn

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"uuid"
)

// nowyFolder podaje ścieżkę, pod którą nic jeszcze nie ma, więc folder zakłada magazyn.
func nowyFolder(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "dane")
}

func otworz(t *testing.T, folder string) *Magazyn {
	t.Helper()
	m, err := Otworz(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Zamknij(); err != nil {
			t.Error(err)
		}
	})
	return m
}

// DodajTablice zakłada tablicę razem z kontem właściciela. Wielka litera, bo używa jej też pakiet magazyn_test.
func DodajTablice(t *testing.T, m *Magazyn) uuid.UUID {
	t.Helper()
	id := uuid.NewV4()
	if err := m.DodajTablice(t.Context(), id, dodajKonto(t, m).ID); err != nil {
		t.Error(err)
	}
	return id
}

func dodajKonto(t *testing.T, m *Magazyn) Konto {
	t.Helper()
	nick := uuid.NewV4().String()
	if err := m.DodajKonto(t.Context(), nick, nick, []byte("skrót")); err != nil {
		t.Error(err)
	}
	konto, err := m.ZnajdzKonto(t.Context(), nick)
	if err != nil {
		t.Error(err)
	}
	return konto
}

func sprawdzTablice(t *testing.T, m *Magazyn, id uuid.UUID, chce bool) {
	t.Helper()
	_, err := m.NazwaTablicy(t.Context(), id)
	jest := err == nil
	if !jest && !errors.Is(err, ErrBrak) {
		t.Error(err)
	} else if jest != chce {
		t.Errorf("tablica %s: istnieje=%t, a miało być %t", id, jest, chce)
	}
}

func TestNowyFolderJestPrywatny(t *testing.T) {
	// Znaki specjalne w ścieżce nie mogą pomylić się z ustawieniami w adresie bazy.
	folder := filepath.Join(t.TempDir(), "nowy", "dane ?#%41")
	otworz(t, folder)

	opis, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}
	if prawa := opis.Mode().Perm(); prawa != 0o700 {
		t.Errorf("prawa folderu %o, a miały być 700", prawa)
	}
	if _, err := os.Stat(filepath.Join(folder, "kreda.db")); err != nil {
		t.Error(err)
	}
}

func TestFolderDostepnyDlaInnychZatrzymujeStart(t *testing.T) {
	for _, prawa := range []os.FileMode{0o750, 0o701} {
		folder := t.TempDir()
		if err := os.Chmod(folder, prawa); err != nil {
			t.Fatal(err)
		}
		if m, err := Otworz(t.Context(), folder); err == nil {
			t.Errorf("prawa %o: baza się otworzyła", prawa)
			if err := m.Zamknij(); err != nil {
				t.Error(err)
			}
		}
		if _, err := os.Stat(filepath.Join(folder, "kreda.db")); !os.IsNotExist(err) {
			t.Errorf("prawa %o: plik bazy powstał mimo odmowy (%v)", prawa, err)
		}
	}
}

// Pojedyncza próba często przechodzi nawet bez blokady folderu, dlatego jest ich wiele.
func TestRownoczesnyPierwszyStart(t *testing.T) {
	for range 50 {
		folder := nowyFolder(t)
		var grupa sync.WaitGroup
		for range 4 {
			grupa.Go(func() {
				m, err := Otworz(t.Context(), folder)
				if err != nil {
					t.Error(err)
					return
				}
				sprawdzTablice(t, m, DodajTablice(t, m), true)
				if err := m.Zamknij(); err != nil {
					t.Error(err)
				}
			})
		}
		grupa.Wait()
	}
}

func TestDaneZostajaPoPonownymOtwarciu(t *testing.T) {
	folder := nowyFolder(t)
	pierwszy, err := Otworz(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	id := DodajTablice(t, pierwszy)
	if err := pierwszy.Zamknij(); err != nil {
		t.Fatal(err)
	}

	drugi := otworz(t, folder)
	sprawdzTablice(t, drugi, id, true)
	sprawdzTablice(t, drugi, uuid.NewV4(), false)
}

func TestUstawieniaPolaczen(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	for nazwa, polaczenie := range map[string]struct {
		baza  *sql.DB
		bufor string
	}{"zapis": {m.zapis, buforZapisu}, "odczyt": {m.odczyt, buforOdczytu}} {
		for ustawienie, chce := range map[string]string{"journal_mode": "wal", "foreign_keys": "1", "cache_size": polaczenie.bufor} {
			var jest string
			if err := polaczenie.baza.QueryRowContext(t.Context(), "PRAGMA "+ustawienie).Scan(&jest); err != nil {
				t.Fatal(err)
			}
			if jest != chce {
				t.Errorf("%s, %s: %s, a miało być %s", nazwa, ustawienie, jest, chce)
			}
		}
	}
}

func TestOdczytNieZapisuje(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	if _, err := m.odczyt.ExecContext(t.Context(), "DELETE FROM tablice"); err == nil {
		t.Error("połączenie do odczytu pozwoliło na zapis")
	}
}

func TestRownoczesneZapisyIOdczyty(t *testing.T) {
	folder := nowyFolder(t)
	// Drugi magazyn działa jak druga kopia serwera na tym samym folderze.
	magazyny := []*Magazyn{otworz(t, folder), otworz(t, folder)}
	wspolna := DodajTablice(t, magazyny[0])

	var grupa sync.WaitGroup
	for i := range 20 {
		m := magazyny[i%len(magazyny)]
		grupa.Go(func() {
			for range 20 {
				sprawdzTablice(t, m, DodajTablice(t, m), true)
			}
		})
		grupa.Go(func() {
			for range 50 {
				sprawdzTablice(t, m, wspolna, true)
			}
		})
	}
	grupa.Wait()
}
