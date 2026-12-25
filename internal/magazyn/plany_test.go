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
		"wybór dawno usuniętych":     {skasujUsuniete, 2, "SEARCH usuniete USING COVERING INDEX usuniete_kiedy (kiedy<?)"},
	} {
		if plan := planZapytania(t, m, p.polecenie, p.argumenty); !slices.Contains(plan, p.chce) {
			t.Errorf("%s: plan\n%s\na miał zawierać\n%s", nazwa, strings.Join(plan, "\n"), p.chce)
		}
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
