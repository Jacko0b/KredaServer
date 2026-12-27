// Testy sprawdzania danych od przeglądarki: przyjęta lista zmian i powody odrzucenia.
//
// protokol.Czytaj(dane []byte) przyjmuje JSON wiadomości i zwraca (cokolwiek, error):
//
//	{"typ": "zmiana", "id": UUID listy, "zmiany": [
//	  {"operacja": "dodaj" | "zmien", "element": {"id": UUID, "rodzaj": "kreska", "x": int, "y": int,
//	    "przesuniecia": [[dx, dy] | [dx, dy, nacisk]], "kolor": "#rrggbb", "grubosc": int, "krycie": 1–100}},
//	  {"operacja": "przesun", "id": UUID, "x": int, "y": int},
//	  {"operacja": "naWierzch" | "podSpod", "id": UUID},
//	  {"operacja": "cofnijKolejnosc", "id": UUID, "lista": UUID},
//	  {"operacja": "usun", "id": UUID}]}
//
// x, y, przesunięcia i grubość są w dziesiątych częściach jednostki, nacisk to liczba całkowita od 0.
package protokol_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

const (
	id     = `"1b4e28ba-2fa1-41d2-883f-0016d3cca427"`
	kreska = `{"id":` + id + `,"rodzaj":"kreska","x":-1000000,"y":1000000,` +
		`"przesuniecia":[[10,0],[-5,7,0],[3,3,1]],"kolor":"#f76c00","grubosc":40,"krycie":100}`
	dodanie = `{"operacja":"dodaj","element":` + kreska + `}`
)

func lista(zmiany ...string) []byte {
	return []byte(`{"typ":"zmiana","id":` + id + `,"zmiany":[` + strings.Join(zmiany, ",") + `]}`)
}

// zle to dodanie poprawnej kreski z jednym podmienionym fragmentem.
func zle(t *testing.T, bylo, jest string) string {
	t.Helper()
	if !strings.Contains(dodanie, bylo) {
		t.Fatalf("w poprawnej kresce nie ma %s", bylo)
	}
	return strings.Replace(dodanie, bylo, jest, 1)
}

func punkty(ile int) string {
	return `"przesuniecia":[` + strings.Repeat("[1,1],", ile-1) + "[1,1]]"
}

const przesuniecia = `"przesuniecia":[[10,0],[-5,7,0],[3,3,1]]`

func TestPoprawnaListaZmian(t *testing.T) {
	for nazwa, dane := range map[string][]byte{
		"dodanie":        lista(dodanie),
		"zmiana":         lista(strings.Replace(dodanie, "dodaj", "zmien", 1)),
		"usunięcie":      lista(`{"operacja":"usun","id":` + id + `}`),
		"przesunięcie":   lista(`{"operacja":"przesun","id":` + id + `,"x":0,"y":-1000000000}`),
		"na wierzch":     lista(`{"operacja":"naWierzch","id":` + id + `}`),
		"pod spód":       lista(`{"operacja":"podSpod","id":` + id + `}`),
		"cofnięcie":      lista(`{"operacja":"cofnijKolejnosc","id":` + id + `,"lista":` + id + `}`),
		"przywrócenie":   lista(`{"operacja":"dodaj","id":` + id + `}`),
		"kilka zmian":    lista(dodanie, `{"operacja":"usun","id":`+id+`}`),
		"tysiąc punktów": lista(zle(t, przesuniecia, punkty(1000))),
		"sam punkt":      lista(zle(t, przesuniecia, `"przesuniecia":[]`)),
	} {
		if _, err := protokol.Czytaj(dane); err != nil {
			t.Errorf("%s: %v", nazwa, err)
		}
	}
}

func TestTylkoDodanieCalychElementowNieCzytaWygladuZBazy(t *testing.T) {
	usuniecie, przywrocenie := `{"operacja":"usun","id":`+id+`}`, `{"operacja":"dodaj","id":`+id+`}`
	przesuniecie := `{"operacja":"przesun","id":` + id + `,"x":1,"y":2}`
	for _, przypadek := range []struct {
		dane []byte
		chce bool
	}{
		{lista(dodanie), false},
		{lista(dodanie, usuniecie), true}, // strzałki przypięte do usuniętego
		{lista(dodanie, przywrocenie), true},
		{lista(strings.Replace(dodanie, `"dodaj"`, `"zmien"`, 1)), true},
		{lista(dodanie, przesuniecie), true},
		{lista(`{"operacja":"podSpod","id":` + id + `}`), true},
	} {
		w, err := protokol.Czytaj(przypadek.dane)
		if err != nil {
			t.Fatal(err)
		}
		if jest := w.(protokol.ListaZmian).CzytaWyglad(); jest != przypadek.chce {
			t.Errorf("%s: czyta wygląd %t, a miało być %t", przypadek.dane, jest, przypadek.chce)
		}
	}
}

func TestOdrzuconaListaZmian(t *testing.T) {
	przypadki := map[string]string{
		"nieznany rodzaj":          zle(t, `"kreska"`, `"banan"`),
		"nieznana operacja":        zle(t, `"dodaj"`, `"wymaz"`),
		"identyfikator":            zle(t, id, `"abc"`),
		"x poza zakresem":          zle(t, `"x":-1000000`, `"x":-1000000000000000`),
		"y poza zakresem":          zle(t, `"y":1000000`, `"y":1000000000000000`),
		"liczba ułamkowa":          zle(t, `"x":-1000000`, `"x":1.5`),
		"przesunięcie":             zle(t, `[10,0]`, `[1000000000000000,0]`),
		"przesunięcie bez y":       zle(t, `[10,0]`, `[10]`),
		"za długie przesunięcie":   zle(t, `[10,0]`, `[10,0,1,1]`),
		"ujemny nacisk":            zle(t, `[-5,7,0]`, `[-5,7,-1]`),
		"za duży nacisk":           zle(t, `[-5,7,0]`, `[-5,7,1000000000]`),
		"zbyt długa kreska":        zle(t, przesuniecia, punkty(100_000)),
		"kolor":                    zle(t, `"#f76c00"`, `"url(x)"`),
		"zerowa grubość":           zle(t, `"grubosc":40`, `"grubosc":0`),
		"za duża grubość":          zle(t, `"grubosc":40`, `"grubosc":1000000000`),
		"ujemne krycie":            zle(t, `"krycie":100`, `"krycie":-1`),
		"za duże krycie":           zle(t, `"krycie":100`, `"krycie":101`),
		"zmiana bez elementu":      `{"operacja":"zmien"}`,
		"usunięcie bez elementu":   `{"operacja":"usun"}`,
		"dodanie bez elementu":     `{"operacja":"dodaj"}`,
		"zmiana z samym id":        `{"operacja":"zmien","id":` + id + `}`,
		"przesunięcie bez id":      `{"operacja":"przesun","x":1,"y":2}`,
		"przesunięcie bez miejsca": `{"operacja":"przesun","id":` + id + `,"x":1}`,
		"przesunięcie poza zakres": `{"operacja":"przesun","id":` + id + `,"x":1,"y":1000000001}`,
		"na wierzch bez id":        `{"operacja":"naWierzch"}`,
		"cofnięcie bez listy":      `{"operacja":"cofnijKolejnosc","id":` + id + `}`,
		"cofnięcie złej listy":     `{"operacja":"cofnijKolejnosc","id":` + id + `,"lista":"abc"}`,
		"jedna błędna wśród wielu": dodanie + "," + zle(t, `"kreska"`, `"banan"`),
	}
	for nazwa, zmiana := range przypadki {
		t.Run(nazwa, func(t *testing.T) { odrzucona(t, lista(zmiana)) })
	}
	t.Run("to nie JSON", func(t *testing.T) { odrzucona(t, []byte("{")) })
	t.Run("lista bez identyfikatora", func(t *testing.T) { odrzucona(t, []byte(`{"typ":"zmiana","zmiany":[`+dodanie+`]}`)) })
}

func TestBladMowiCoMaZlyTyp(t *testing.T) {
	const nieObiekt = "to nie jest obiekt JSON"
	for nazwa, p := range map[string]struct {
		dane []byte
		chce string
	}{
		"wiadomość": {[]byte("5"), nieObiekt},
		"zmiana":    {lista("5"), nieObiekt},
		"element":   {lista(`{"operacja":"dodaj","element":5}`), nieObiekt},
		"pole":      {lista(zle(t, `"grubosc":40`, `"grubosc":"40"`)), `pole "grubosc"`},
	} {
		if _, err := protokol.Czytaj(p.dane); err == nil || !strings.Contains(err.Error(), p.chce) {
			t.Errorf("%s: błąd %v, a miał zawierać %q", nazwa, err, p.chce)
		}
	}
}

// Czytelny błąd to własne zdanie serwera, a nie przepisany komunikat dekodera JSON.
func odrzucona(t *testing.T, dane []byte) {
	t.Helper()
	_, err := protokol.Czytaj(dane)
	if err == nil {
		t.Fatal("lista została przyjęta")
	}
	if tresc := fmt.Sprint(err); strings.HasPrefix(tresc, "json:") || tresc == "unexpected end of JSON input" {
		t.Errorf("nieczytelny błąd: %s", tresc)
	}
}
