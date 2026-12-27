// Testy planów zapytań: zapis ma szukać po indeksie, żeby duża tablica nie spowalniała zapisów na wszystkich,
// a odczyt porcji nie może za każdym razem sortować całego kawałka.

package magazyn

import (
	"slices"
	"strings"
	"testing"
)

func TestZapisSzukaKawalkowPoIndeksie(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	for nazwa, p := range map[string]struct {
		polecenie string
		argumenty int
		chce      string
	}{
		"ślady po zmianie elementu":  {zostawSlady, 4, "SEARCH kawalki USING INDEX kawalki_elementu (tablica=? AND element=?)"},
		"początek śladów":            {przesunPoczatekSladow, 2, "SEARCH kawalki USING INDEX kawalki_slady (odszedl<?)"},
		"wybór śladów do skasowania": {skasujSlady, 2, "SEARCH kawalki USING COVERING INDEX kawalki_slady (odszedl<?)"},
		"kasowanie śladów":           {skasujSlady, 2, "SEARCH kawalki USING PRIMARY KEY (tablica=? AND kawalek=? AND element=?)"},
		"kasowanie elementów":        {skasujElementy, 2, "SEARCH e USING COVERING INDEX sqlite_autoindex_elementy_1 (tablica=? AND id=?)"},
		"strzałki po celu":           {strzalkiElementu, 3, "SEARCH przypiecia USING INDEX przypiecia_celu (tablica=? AND cel=?)"},
		"przypięcia strzałek":        {przypieciaStrzalek, 2, "SEARCH p USING INDEX sqlite_autoindex_przypiecia_1 (tablica=? AND strzalka=?)"},
		"przypięcia do celu":         {skasujPrzypieciaCelow, 3, "SEARCH p USING COVERING INDEX przypiecia_celu (tablica=? AND cel=?)"},
		"przypięcia strzałki":        {skasujPrzypieciaStrzalek, 3, "SEARCH p USING COVERING INDEX sqlite_autoindex_przypiecia_1 (tablica=? AND strzalka=?)"},
		"kasowanie przypięć":         {skasujPrzypieciaCelow, 3, "SEARCH przypiecia USING INTEGER PRIMARY KEY (rowid=?)"},
		"dawne kolejności":           {skasujKolejnosci, 2, "SEARCH dawne_kolejnosci USING COVERING INDEX dawne_kolejnosci_kiedy (kiedy<?)"},
		"wybór dawno usuniętych":     {skasujUsuniete, 2, "SEARCH usuniete USING COVERING INDEX usuniete_kiedy (kiedy<?)"},
	} {
		if plan := planZapytania(t, m, p.polecenie, p.argumenty); !slices.Contains(plan, p.chce) {
			t.Errorf("%s: plan\n%s\na miał zawierać\n%s", nazwa, strings.Join(plan, "\n"), p.chce)
		}
	}
}

// Miejsce sprawdza każde wysyłanie obrazu, więc koszt nie może rosnąć z liczbą wpisów o plikach.
func TestMiejscePlikowNiePrzegladaPlikow(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	const jedynyWiersz = "SCAN miejsce_plikow"
	if plan := planZapytania(t, m, zajeteMiejsce, 0); !slices.Equal(plan, []string{jedynyWiersz}) {
		t.Errorf("odczyt: plan\n%s\na miał być tylko\n%s", strings.Join(plan, "\n"), jedynyWiersz)
	}
	const poKluczu = "SEARCH pliki USING PRIMARY KEY (skrot=?)"
	if plan := planZapytania(t, m, doliczMiejsce, 2); !slices.Contains(plan, poKluczu) {
		t.Errorf("doliczanie: plan\n%s\na miał zawierać\n%s", strings.Join(plan, "\n"), poKluczu)
	}
}

func TestOdczytPorcjiNiczegoNieSortuje(t *testing.T) {
	plan := planZapytania(t, otworz(t, nowyFolder(t)), wpisyPoKolei, 5)
	for _, krok := range plan {
		if strings.Contains(krok, "TEMP B-TREE") || strings.HasPrefix(krok, "SCAN") {
			t.Errorf("plan\n%s\nzawiera %q", strings.Join(plan, "\n"), krok)
		}
	}
	const chce = "SEARCH k USING PRIMARY KEY (tablica=? AND kawalek=? AND element>?)"
	if !slices.Contains(plan, chce) {
		t.Errorf("plan\n%s\na miał zawierać\n%s", strings.Join(plan, "\n"), chce)
	}
}

func planZapytania(t *testing.T, m *Magazyn, polecenie string, argumenty int) (plan []string) {
	t.Helper()
	wiersze, err := m.zapis.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+polecenie, make([]any, argumenty)...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wiersze.Close() }()
	for wiersze.Next() {
		var id, rodzic, nieuzywane int
		var krok string
		if err := wiersze.Scan(&id, &rodzic, &nieuzywane, &krok); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, krok)
	}
	if err := wiersze.Err(); err != nil {
		t.Fatal(err)
	}
	return plan
}
