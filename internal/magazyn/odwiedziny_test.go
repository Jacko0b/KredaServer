// Test migracji bazy sprzed tabeli odwiedzin: dane zostają, a wizyt nikt nie zgaduje.

package magazyn

import (
	"database/sql"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// bazaSprzedOdwiedzin wykonuje tylko migracje 0001–0006, tak jak starszy program, i wpisuje trochę danych.
func bazaSprzedOdwiedzin(t *testing.T, folder string) {
	t.Helper()
	baza, err := polacz(filepath.Join(folder, "kreda.db"), url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := baza.Close(); err != nil {
			t.Error(err)
		}
	}()
	wykonaj := func(sql string, argumenty ...any) {
		t.Helper()
		if _, err := baza.ExecContext(t.Context(), sql, argumenty...); err != nil {
			t.Fatal(err)
		}
	}

	pliki, err := fs.Glob(plikiMigracji, "migracje/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	wykonaj("CREATE TABLE migracje (plik TEXT PRIMARY KEY) STRICT")
	for _, plik := range pliki {
		if plik >= "migracje/0007" {
			break
		}
		tresc, err := plikiMigracji.ReadFile(plik)
		if err != nil {
			t.Fatal(err)
		}
		wykonaj(string(tresc))
		wykonaj("INSERT INTO migracje (plik) VALUES (?)", plik)
	}

	wykonaj("INSERT INTO konta (id, nick, nick_maly, haslo) VALUES (1, 'Ola', 'ola', x'01'), (2, 'Kuba', 'kuba', x'02')")
	wykonaj("INSERT INTO tablice (id, utworzono, nazwa, wersja) VALUES ('a', 100, 'Plan', 1), ('b', 200, 'Szkic', 0)")
	wykonaj(`INSERT INTO czlonkowie (tablica, konto, rola)
		VALUES ('a', 1, 'wlasciciel'), ('a', 2, 'czlonek'), ('b', 1, 'wlasciciel')`)
	wykonaj(`INSERT INTO elementy (tablica, id, rodzaj, x0, y0, x1, y1, kolejnosc, wersja, wyglad, autor)
		VALUES ('a', 'e', 'kreska', 0, 0, 10, 10, 1, 1, '{}', 2)`)
}

// zawartoscTabel zwraca wszystkie wiersze tabel, których migracja nie może naruszyć.
func zawartoscTabel(t *testing.T, folder string) map[string][][]any {
	t.Helper()
	baza, err := sql.Open("sqlite3", filepath.Join(folder, "kreda.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := baza.Close(); err != nil {
			t.Error(err)
		}
	}()
	tabele := map[string][][]any{}
	for tabela, zapytanie := range map[string]string{
		"konta":      "SELECT id, nick, nick_maly, haslo FROM konta ORDER BY id",
		"tablice":    "SELECT id, utworzono, nazwa, wersja FROM tablice ORDER BY id",
		"czlonkowie": "SELECT tablica, konto, rola FROM czlonkowie ORDER BY tablica, konto",
		"elementy":   "SELECT * FROM elementy ORDER BY tablica, id",
	} {
		wiersze, err := zbierz(t.Context(), baza, func(w *sql.Rows) ([]any, error) {
			kolumny, err := w.Columns()
			if err != nil {
				return nil, err
			}
			wartosci, cele := make([]any, len(kolumny)), make([]any, len(kolumny))
			for i := range wartosci {
				cele[i] = &wartosci[i]
			}
			return wartosci, w.Scan(cele...)
		}, zapytanie)
		if err != nil {
			t.Fatal(err)
		}
		tabele[tabela] = wiersze
	}
	return tabele
}

func TestMigracjaOdwiedzinZachowujeDane(t *testing.T) {
	folder := nowyFolder(t)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	bazaSprzedOdwiedzin(t, folder)
	przed := zawartoscTabel(t, folder)

	m := otworz(t, folder)

	if po := zawartoscTabel(t, folder); !reflect.DeepEqual(przed, po) {
		t.Errorf("po migracji %v, a przed nią %v", po, przed)
	}
	var wizyty int
	if err := m.odczyt.QueryRowContext(t.Context(), "SELECT count(*) FROM odwiedziny").Scan(&wizyty); err != nil {
		t.Fatal(err)
	}
	if wizyty != 0 {
		t.Errorf("migracja wpisała %d wizyt, których nikt nie widział", wizyty)
	}
}
