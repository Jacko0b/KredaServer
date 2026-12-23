// Testy planów zapytań: zapis ma szukać po indeksie, żeby duża tablica nie spowalniała zapisów na wszystkich.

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
		"ślady po zmianie elementu": {zostawSlady, 4, "SEARCH kawalki USING INDEX kawalki_elementu (tablica=? AND element=?)"},
		"początek śladów":           {przesunPoczatekSladow, 1, "SEARCH kawalki USING INDEX kawalki_slady (odszedl<?)"},
		"kasowanie śladów":          {skasujSlady, 1, "SEARCH kawalki USING INDEX kawalki_slady (odszedl<?)"},
	} {
		if plan := planZapytania(t, m, p.polecenie, p.argumenty); !slices.Contains(plan, p.chce) {
			t.Errorf("%s: plan\n%s\na miał zawierać\n%s", nazwa, strings.Join(plan, "\n"), p.chce)
		}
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
