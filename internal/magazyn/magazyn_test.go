// Testy bazy na prawdziwym pliku. Każdy test ma własny folder tymczasowy.

package magazyn

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"uuid"
)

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

func dodaj(t *testing.T, m *Magazyn) uuid.UUID {
	t.Helper()
	id := uuid.NewV4()
	if err := m.DodajTablice(t.Context(), id); err != nil {
		t.Error(err)
	}
	return id
}

func sprawdzTablice(t *testing.T, m *Magazyn, id uuid.UUID, chce bool) {
	t.Helper()
	jest, err := m.TablicaIstnieje(t.Context(), id)
	if err != nil {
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

func TestDaneZostajaPoPonownymOtwarciu(t *testing.T) {
	folder := t.TempDir()
	pierwszy, err := Otworz(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	id := dodaj(t, pierwszy)
	if err := pierwszy.Zamknij(); err != nil {
		t.Fatal(err)
	}

	drugi := otworz(t, folder)
	sprawdzTablice(t, drugi, id, true)
	sprawdzTablice(t, drugi, uuid.NewV4(), false)
}

func TestUstawieniaPolaczen(t *testing.T) {
	m := otworz(t, t.TempDir())
	for nazwa, baza := range map[string]*sql.DB{"zapis": m.zapis, "odczyt": m.odczyt} {
		for ustawienie, chce := range map[string]string{"journal_mode": "wal", "foreign_keys": "1", "cache_size": "-8192"} {
			var jest string
			if err := baza.QueryRowContext(t.Context(), "PRAGMA "+ustawienie).Scan(&jest); err != nil {
				t.Fatal(err)
			}
			if jest != chce {
				t.Errorf("%s, %s: %s, a miało być %s", nazwa, ustawienie, jest, chce)
			}
		}
	}
}

func TestOdczytNieZapisuje(t *testing.T) {
	m := otworz(t, t.TempDir())
	if _, err := m.odczyt.ExecContext(t.Context(), "DELETE FROM tablice"); err == nil {
		t.Error("połączenie do odczytu pozwoliło na zapis")
	}
}

func TestRownoczesneZapisyIOdczyty(t *testing.T) {
	folder := t.TempDir()
	// Drugi magazyn działa jak druga kopia serwera na tym samym folderze.
	magazyny := []*Magazyn{otworz(t, folder), otworz(t, folder)}
	wspolna := dodaj(t, magazyny[0])

	var grupa sync.WaitGroup
	for i := range 20 {
		m := magazyny[i%len(magazyny)]
		grupa.Go(func() {
			for range 20 {
				sprawdzTablice(t, m, dodaj(t, m), true)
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
