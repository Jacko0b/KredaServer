// Podział tablicy na kawałki: przez które z nich przechodzi obrys elementu.

package magazyn

import "fmt"

const (
	bokKawalka   = 10240 // 1024 jednostki w dziesiątych częściach
	maksKawalkow = 64    // element w większej liczbie kawałków ładuje się zawsze

	// WszystkieKawalki stoi w kolumnie "kawalek" zamiast położenia, gdy element ładuje się zawsze.
	WszystkieKawalki = "wszystkie"
)

// Obrys to prostokąt zajęty przez element, razem z krawędziami, w dziesiątych częściach jednostki.
type Obrys struct{ X0, Y0, X1, Y1 int64 }

// Kawalek to położenie kwadratu 1024×1024 jednostki. Kawałek 0,0 zaczyna się w środku tablicy.
type Kawalek struct{ X, Y int64 }

func (k Kawalek) String() string { return fmt.Sprintf("%d,%d", k.X, k.Y) }

// Kawalki zwraca nazwy kawałków, przez które przechodzi obrys, czyli Kawalek.String albo samo WszystkieKawalki.
func (o Obrys) Kawalki() []string {
	od, do := kawalekPunktu(o.X0, o.Y0), kawalekPunktu(o.X1, o.Y1)
	if (do.X-od.X+1)*(do.Y-od.Y+1) > maksKawalkow {
		return []string{WszystkieKawalki}
	}
	var nazwy []string
	for x := od.X; x <= do.X; x++ {
		for y := od.Y; y <= do.Y; y++ {
			nazwy = append(nazwy, Kawalek{X: x, Y: y}.String())
		}
	}
	return nazwy
}

func (o Obrys) naTablicy() bool {
	return min(o.X0, o.Y0) >= -MaksWspolrzedna && max(o.X1, o.Y1) <= MaksWspolrzedna
}

func kawalekPunktu(x, y int64) Kawalek {
	return Kawalek{X: podzielWDol(x, bokKawalka), Y: podzielWDol(y, bokKawalka)}
}

// podzielWDol zaokrągla w dół także liczby ujemne, a zwykłe dzielenie w Go zaokrągla do zera.
func podzielWDol(a, b int64) int64 {
	if a < 0 {
		return (a+1)/b - 1
	}
	return a / b
}
