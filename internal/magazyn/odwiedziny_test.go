// Testy odwiedzin: migracja bazy sprzed nich, kolejność listy tablic i kto może mieć wpis.

package magazyn

import (
	"database/sql"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"uuid"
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
		"elementy": `SELECT tablica, id, rodzaj, x0, y0, x1, y1, kolejnosc, wersja, wyglad, autor
			FROM elementy ORDER BY tablica, id`,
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

// tabliceZOdwiedzinami otwiera bazę z dwiema tablicami jednej osoby i zwraca je od starszej.
func tabliceZOdwiedzinami(t *testing.T, folder string) (m *Magazyn, konto int64, starsza, nowsza uuid.UUID) {
	t.Helper()
	m = otworz(t, folder)
	konto = dodajKonto(t, m).ID
	starsza, nowsza = uuid.NewV4(), uuid.NewV4()
	for _, id := range []uuid.UUID{starsza, nowsza} {
		if err := m.DodajTablice(t.Context(), id, konto); err != nil {
			t.Fatal(err)
		}
	}
	return m, konto, starsza, nowsza
}

func odwiedz(t *testing.T, m *Magazyn, tablica uuid.UUID, konto int64, kiedy time.Time) {
	t.Helper()
	if err := m.ZapiszOdwiedziny(t.Context(), tablica, konto, kiedy); err != nil {
		t.Fatal(err)
	}
}

func tabliceOsoby(t *testing.T, m *Magazyn, konto int64) []Tablica {
	t.Helper()
	tablice, err := m.TabliceOsoby(t.Context(), konto)
	if err != nil {
		t.Fatal(err)
	}
	return tablice
}

func TestOdwiedzinyUkladajaListeTakzePoPonownymOtwarciu(t *testing.T) {
	folder := nowyFolder(t)
	m, konto, starsza, nowsza := tabliceZOdwiedzinami(t, folder)
	if lista := tabliceOsoby(t, m, konto); lista[0].ID != nowsza || !lista[0].Uzyto.IsZero() {
		t.Fatalf("bez wizyt nowsza ma być pierwsza i bez czasu użycia: %+v", lista)
	}
	kiedy := time.Now().Add(time.Hour).Truncate(time.Millisecond).UTC()

	odwiedz(t, m, starsza, konto, kiedy)
	odwiedz(t, m, starsza, konto, kiedy.Add(-time.Minute)) // spóźniony zapis nie cofa czasu
	przed := tabliceOsoby(t, m, konto)

	if przed[0].ID != starsza || !przed[0].Uzyto.Equal(kiedy) || !przed[1].Uzyto.IsZero() {
		t.Errorf("po wizycie na starszej: %+v", przed)
	}
	if po := tabliceOsoby(t, otworz(t, folder), konto); !reflect.DeepEqual(przed, po) {
		t.Errorf("po ponownym otwarciu %+v, a przed nim %+v", po, przed)
	}
}

func TestOdwiedzinyTylkoCzlonkaIDoJegoUsuniecia(t *testing.T) {
	m, wlasciciel, tablica, _ := tabliceZOdwiedzinami(t, nowyFolder(t))
	kuba := dodajKonto(t, m).ID
	wizyty := func() (ile int) {
		t.Helper()
		if err := m.odczyt.QueryRowContext(t.Context(), "SELECT count(*) FROM odwiedziny").Scan(&ile); err != nil {
			t.Fatal(err)
		}
		return ile
	}

	odwiedz(t, m, tablica, kuba, time.Now())
	if ile := wizyty(); ile != 0 {
		t.Fatalf("obca osoba dostała %d wpisów", ile)
	}
	odwiedz(t, m, tablica, wlasciciel, time.Now())
	if err := wTransakcji(t.Context(), m.zapis, func(tx *sql.Tx) error {
		return wstawCzlonka(t.Context(), tx, tablica, kuba, Czlonek)
	}); err != nil {
		t.Fatal(err)
	}
	odwiedz(t, m, tablica, kuba, time.Now())
	if ile := wizyty(); ile != 2 {
		t.Fatalf("po wizytach dwóch członków wpisów jest %d", ile)
	}

	if err := m.UsunCzlonka(t.Context(), tablica, kuba); err != nil {
		t.Fatal(err)
	}
	if ile := wizyty(); ile != 1 {
		t.Errorf("po usunięciu członka wpisów jest %d, a ma zostać tylko właściciela", ile)
	}
}
