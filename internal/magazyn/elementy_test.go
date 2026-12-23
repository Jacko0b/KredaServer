// Testy elementów i kawałków: zapis list zmian, pełny odczyt, różnice, ślady usunięć i szybkość.
//
// Testy zakładają taki interfejs magazynu (nie może on wołać protokol, więc ma własne typy):
//
//	Obrys{X0, Y0, X1, Y1 int64}  // dziesiąte części jednostki
//	Element{ID uuid.UUID; Rodzaj string; Obrys Obrys; Kolejnosc int64; Autor uuid.UUID; Wersja int64; Wyglad json.RawMessage}
//	Zmiana{Operacja; Element}    // Operacja: Dodaj, Zmien, Usun; przy Usun liczy się tylko Element.ID
//	Lista{ID, Tablica, Autor uuid.UUID; Zmiany []Zmiana}  // ID listy nadaje przeglądarka, po nim poznaje się powtórkę
//	Kawalek{X, Y int64}
//	Odczyt{Wersja int64; OdNowa bool; Elementy []Element; Usuniete []uuid.UUID}
//	(*Magazyn).Zapisz(ctx, Lista) (wersja int64, error)
//	(*Magazyn).CzytajKawalek(ctx, tablica uuid.UUID, Kawalek, od int64) (Odczyt, error)
//	ErrBrakElementu              // zmiana elementu, którego na tej tablicy nie ma
//
// Autora, kolejność i wersję elementu ustala magazyn. od == 0 to pełny odczyt. Przy OdNowa w Elementy jest cały
// kawałek, a bez niego czytający najpierw usuwa Usuniete, a potem wstawia Elementy.
// Czas śladów pochodzi z time.Now (nie z SQL), a Zamknij kończy gorutyny magazynu: tego wymaga testing/synctest.
package magazyn_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

const (
	bok  = 10240 // bok kawałka w dziesiątych częściach jednostki
	doba = 24 * time.Hour
)

// tablica to otwarty magazyn z jedną tablicą i autorem.
type tablica struct {
	t         *testing.T
	m         *magazyn.Magazyn
	id, autor uuid.UUID
}

func nowaTablica(t *testing.T) tablica {
	t.Helper()
	m, err := magazyn.Otworz(t.Context(), filepath.Join(t.TempDir(), "dane"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Zamknij(); err != nil {
			t.Error(err)
		}
	})
	return tablica{t: t, m: m}.inna()
}

// inna zakłada drugą tablicę w tym samym magazynie.
func (b tablica) inna() tablica {
	b.t.Helper()
	b.id, b.autor = uuid.NewV4(), uuid.NewV4()
	if err := b.m.DodajTablice(b.t.Context(), b.id); err != nil {
		b.t.Fatal(err)
	}
	return b
}

func (b tablica) lista(zmiany ...magazyn.Zmiana) magazyn.Lista {
	return magazyn.Lista{ID: uuid.NewV4(), Tablica: b.id, Autor: b.autor, Zmiany: zmiany}
}

func (b tablica) wyslij(l magazyn.Lista) int64 {
	b.t.Helper()
	wersja, err := b.m.Zapisz(b.t.Context(), l)
	if err != nil {
		b.t.Fatal(err)
	}
	return wersja
}

func (b tablica) zapisz(zmiany ...magazyn.Zmiana) int64 {
	b.t.Helper()
	return b.wyslij(b.lista(zmiany...))
}

func (b tablica) czytaj(x, y, od int64) magazyn.Odczyt {
	b.t.Helper()
	o, err := b.m.CzytajKawalek(b.t.Context(), b.id, magazyn.Kawalek{X: x, Y: y}, od)
	if err != nil {
		b.t.Fatal(err)
	}
	return o
}

// ma sprawdza, które elementy są w kawałku przy pełnym odczycie.
func (b tablica) ma(x, y int64, chce ...uuid.UUID) {
	b.t.Helper()
	sprawdzZbior(b.t, fmt.Sprintf("kawałek %d,%d", x, y), identyfikatory(b.czytaj(x, y, 0).Elementy), chce)
}

// roznice sprawdza, co w kawałku przybyło lub się zmieniło, a co z niego zniknęło od podanej wersji.
func (b tablica) roznice(x, y, od int64, elementy, usuniete []uuid.UUID) {
	b.t.Helper()
	o := b.czytaj(x, y, od)
	if o.OdNowa {
		b.t.Errorf("kawałek %d,%d od wersji %d: każe wczytać od nowa zamiast podać różnice", x, y, od)
	}
	sprawdzZbior(b.t, fmt.Sprintf("kawałek %d,%d od %d, elementy", x, y, od), identyfikatory(o.Elementy), elementy)
	sprawdzZbior(b.t, fmt.Sprintf("kawałek %d,%d od %d, usunięte", x, y, od), o.Usuniete, usuniete)
}

func identyfikatory(elementy []magazyn.Element) (ids []uuid.UUID) {
	for _, e := range elementy {
		ids = append(ids, e.ID)
	}
	return ids
}

func sprawdzZbior(t *testing.T, co string, jest, chce []uuid.UUID) {
	t.Helper()
	napisy := func(ids []uuid.UUID) (n []string) {
		for _, id := range ids {
			n = append(n, id.String())
		}
		slices.Sort(n)
		return n
	}
	if j, c := napisy(jest), napisy(chce); !slices.Equal(j, c) {
		t.Errorf("%s: jest %v, a miało być %v", co, j, c)
	}
}

func element(x0, y0, x1, y1 int64) magazyn.Element {
	return magazyn.Element{
		ID:     uuid.NewV4(),
		Rodzaj: "kreska",
		Obrys:  magazyn.Obrys{X0: x0, Y0: y0, X1: x1, Y1: y1},
		Wyglad: json.RawMessage(`{"kolor":"#f76c00","grubosc":40}`),
	}
}

func dodanie(e magazyn.Element) magazyn.Zmiana {
	return magazyn.Zmiana{Operacja: magazyn.Dodaj, Element: e}
}

func zmiana(e magazyn.Element) magazyn.Zmiana {
	return magazyn.Zmiana{Operacja: magazyn.Zmien, Element: e}
}

func usuniecie(id uuid.UUID) magazyn.Zmiana {
	return magazyn.Zmiana{Operacja: magazyn.Usun, Element: magazyn.Element{ID: id}}
}

func TestElementWracaTakiJakZapisany(t *testing.T) {
	b := nowaTablica(t)
	pierwszy, drugi := element(100, 100, 200, 200), element(100, 100, 200, 200)
	drugi.Rodzaj = "nowy-rodzaj" // magazyn przyjmuje dalsze rodzaje bez zmiany tabel
	if v := b.zapisz(dodanie(pierwszy)); v != 1 {
		t.Errorf("pierwsza lista na tablicy dostała wersję %d, a miała 1", v)
	}
	if v := b.zapisz(dodanie(drugi)); v != 2 {
		t.Errorf("druga lista dostała wersję %d, a miała 2", v)
	}

	jest := map[uuid.UUID]magazyn.Element{}
	for _, e := range b.czytaj(0, 0, 0).Elementy {
		jest[e.ID] = e
	}
	if jest[pierwszy.ID].Kolejnosc >= jest[drugi.ID].Kolejnosc {
		t.Error("element dodany później ma być wyżej w kolejności")
	}
	for wersja, chce := range []magazyn.Element{pierwszy, drugi} {
		chce.Autor, chce.Wersja, chce.Kolejnosc = b.autor, int64(wersja+1), jest[chce.ID].Kolejnosc
		if !reflect.DeepEqual(jest[chce.ID], chce) {
			t.Errorf("odczytany element %+v, a miał być %+v", jest[chce.ID], chce)
		}
	}
}

func TestKreskaPrzezTrzyKawalkiPrzenosiSie(t *testing.T) {
	b := nowaTablica(t)
	e := element(100, 100, 2*bok+100, 200)
	v1 := b.zapisz(dodanie(e))
	for x := range int64(3) {
		b.ma(x, 0, e.ID)
	}
	b.ma(3, 0)
	b.ma(0, 1)

	// Przesunięcie w dół i o jeden kawałek w lewo, także na ujemne współrzędne.
	e.Obrys = magazyn.Obrys{X0: 100 - bok, Y0: 5*bok + 100, X1: bok + 100, Y1: 5*bok + 200}
	v2 := b.zapisz(zmiana(e))
	for x := range int64(3) {
		b.ma(x, 0)
		b.roznice(x, 0, v1, nil, []uuid.UUID{e.ID})
		b.ma(x-1, 5, e.ID)
		b.roznice(x-1, 5, v1, []uuid.UUID{e.ID}, nil)
		b.roznice(x-1, 5, v2, nil, nil)
	}

	v3 := b.zapisz(usuniecie(e.ID))
	b.ma(0, 5)
	b.roznice(0, 5, v2, nil, []uuid.UUID{e.ID})
	b.roznice(0, 5, v3, nil, nil)
}

func TestElementWiekszyNiz64KawalkiLadujeSieZawsze(t *testing.T) {
	b := nowaTablica(t)
	graniczny := element(100, 100, 7*bok+100, 7*bok+100) // 8×8 = 64 kawałki
	wielki := element(100, 100, 12*bok+100, 5*bok+100)   // 13×6 = 78 kawałków
	b.zapisz(dodanie(graniczny))
	v := b.zapisz(dodanie(wielki))
	b.ma(0, 0, graniczny.ID, wielki.ID)
	b.ma(100, -100, wielki.ID)

	wielki.Obrys = magazyn.Obrys{X0: 100, Y0: 100, X1: 200, Y1: 200}
	b.zapisz(zmiana(wielki))
	b.ma(100, -100)
	b.roznice(100, -100, v, nil, []uuid.UUID{wielki.ID})
}

func TestListaZBlednaZmianaNieZapisujeNiczego(t *testing.T) {
	b := nowaTablica(t)
	stary := element(100, 100, 200, 200)
	v1 := b.zapisz(dodanie(stary))

	_, err := b.m.Zapisz(t.Context(), b.lista(dodanie(element(100, 100, 200, 200)), usuniecie(stary.ID),
		zmiana(element(100, 100, 200, 200))))
	if !errors.Is(err, magazyn.ErrBrakElementu) {
		t.Errorf("zmiana nieistniejącego elementu: błąd %v, a miał być ErrBrakElementu", err)
	}
	b.ma(0, 0, stary.ID)
	b.roznice(0, 0, v1, nil, nil)
	if v := b.zapisz(dodanie(element(100, 100, 200, 200))); v != v1+1 {
		t.Errorf("po odrzuconej liście wersja %d, a miała być %d", v, v1+1)
	}
}

func TestPowtorzonaListaNiczegoNieDubluje(t *testing.T) {
	b := nowaTablica(t)
	e := element(100, 100, 200, 200)
	dodana := b.lista(dodanie(e))
	v1 := b.wyslij(dodana)
	e.Obrys.X1 = 300
	przesunieta := b.lista(zmiana(e))
	v2 := b.wyslij(przesunieta)
	e.Obrys.X1 = 400
	v3 := b.zapisz(zmiana(e))

	// Spóźniona powtórka nie może cofnąć późniejszej zmiany.
	if v := b.wyslij(przesunieta); v != v2 {
		t.Errorf("powtórzona zmiana: wersja %d, a miała być %d", v, v2)
	}
	b.roznice(0, 0, v3, nil, nil)
	if jest := b.czytaj(0, 0, 0).Elementy; len(jest) != 1 || jest[0].Obrys != e.Obrys {
		t.Errorf("po powtórce zmiany: %+v", jest)
	}

	v4 := b.zapisz(usuniecie(e.ID))
	if v := b.wyslij(dodana); v != v1 {
		t.Errorf("powtórzone dodanie: wersja %d, a miała być %d", v, v1)
	}
	b.ma(0, 0)
	b.roznice(0, 0, v4, nil, nil)
}

func TestElementZInnejTablicyNieIstnieje(t *testing.T) {
	a := nowaTablica(t)
	b := a.inna()
	e := element(100, 100, 200, 200)
	a.zapisz(dodanie(e))
	b.ma(0, 0)

	obcy := e
	obcy.Obrys.X1 = 300
	if _, err := b.m.Zapisz(t.Context(), b.lista(zmiana(obcy))); !errors.Is(err, magazyn.ErrBrakElementu) {
		t.Errorf("zmiana elementu z innej tablicy: błąd %v, a miał być ErrBrakElementu", err)
	}
	_, errObcy := b.m.Zapisz(t.Context(), b.lista(usuniecie(e.ID)))
	_, errBrak := b.m.Zapisz(t.Context(), b.lista(usuniecie(uuid.NewV4())))
	if fmt.Sprint(errObcy) != fmt.Sprint(errBrak) {
		t.Errorf("usunięcie cudzego elementu (%v) różni się od usunięcia nieistniejącego (%v)", errObcy, errBrak)
	}
	// Ten sam identyfikator na drugiej tablicy to osobny element.
	b.zapisz(dodanie(obcy))
	b.ma(0, 0, e.ID)
	if jest := a.czytaj(0, 0, 0).Elementy; len(jest) != 1 || jest[0].Obrys != e.Obrys {
		t.Errorf("element pierwszej tablicy się zmienił: %+v", jest)
	}
}

// kostka daje przy każdym uruchomieniu te same liczby od 0 do n-1, więc błąd da się powtórzyć.
func kostka(ziarno uint64) func(n int64) int64 {
	zrodlo := rand.NewPCG(ziarno, ziarno)
	return func(n int64) int64 {
		reszta := new(big.Int).SetUint64(zrodlo.Uint64())
		return reszta.Mod(reszta, big.NewInt(n)).Int64()
	}
}

// kopia to to, co o kawałku wie przeglądarka, która czyta tylko różnice.
type kopia struct {
	wersja   int64
	elementy map[uuid.UUID]magazyn.Element
}

func (k *kopia) dograj(o magazyn.Odczyt) {
	if o.OdNowa || k.elementy == nil {
		k.elementy = map[uuid.UUID]magazyn.Element{}
	}
	for _, id := range o.Usuniete {
		delete(k.elementy, id)
	}
	for _, e := range o.Elementy {
		k.elementy[e.ID] = e
	}
	k.wersja = o.Wersja
}

func wKawalku(o magazyn.Obrys, x, y int64) bool {
	od := func(w int64) int64 { // dzielenie w dół, także dla ujemnych
		if w < 0 {
			return (w+1)/bok - 1
		}
		return w / bok
	}
	if (od(o.X1)-od(o.X0)+1)*(od(o.Y1)-od(o.Y0)+1) > 64 {
		return true
	}
	return od(o.X0) <= x && x <= od(o.X1) && od(o.Y0) <= y && y <= od(o.Y1)
}

func TestRozniceDajaTenSamStanCoPelnyOdczyt(t *testing.T) {
	b := nowaTablica(t)
	los := kostka(1)
	// Krawędzie obrysu nie wypadają na granicy kawałków.
	wspolrzedna := func(kawalek int64) int64 { return kawalek*bok + 1 + los(bok-2) }
	obrys := func() magazyn.Obrys {
		x, y, szerokosc := los(5)-3, los(5)-3, int64(2)
		if los(10) == 0 {
			szerokosc = 9 // co najmniej 9×9, czyli ponad 64 kawałki
			return magazyn.Obrys{X0: wspolrzedna(x), Y0: wspolrzedna(y), X1: wspolrzedna(x + szerokosc), Y1: wspolrzedna(y + szerokosc)}
		}
		x1, y1 := wspolrzedna(x+los(szerokosc)), wspolrzedna(y+los(szerokosc))
		x0, y0 := wspolrzedna(x), wspolrzedna(y)
		return magazyn.Obrys{X0: min(x0, x1), Y0: min(y0, y1), X1: max(x0, x1), Y1: max(y0, y1)}
	}

	var zywe []magazyn.Element
	kopie := map[magazyn.Kawalek]*kopia{}
	for x := range int64(7) {
		for y := range int64(7) {
			kopie[magazyn.Kawalek{X: x - 3, Y: y - 3}] = &kopia{}
		}
	}
	odswiez := func(k magazyn.Kawalek) {
		kopie[k].dograj(b.czytaj(k.X, k.Y, kopie[k].wersja))
		pelna := kopia{}
		pelna.dograj(b.czytaj(k.X, k.Y, 0))
		model := []uuid.UUID{}
		for _, e := range zywe {
			if wKawalku(e.Obrys, k.X, k.Y) {
				model = append(model, e.ID)
			}
		}
		sprawdzZbior(t, fmt.Sprintf("pełny odczyt %v", k), slices.Collect(maps.Keys(pelna.elementy)), model)
		if !reflect.DeepEqual(kopie[k].elementy, pelna.elementy) {
			t.Fatalf("kawałek %v: z różnic %+v, a pełny odczyt daje %+v", k, kopie[k].elementy, pelna.elementy)
		}
	}

	for range 200 {
		var zmiany []magazyn.Zmiana
		for range 1 + los(5) {
			switch co := los(4); {
			case co < 2 || len(zywe) == 0:
				e := element(0, 0, 0, 0)
				e.Obrys = obrys()
				zywe = append(zywe, e)
				zmiany = append(zmiany, dodanie(e))
			case co == 2:
				i := los(int64(len(zywe)))
				zywe[i].Obrys = obrys()
				zmiany = append(zmiany, zmiana(zywe[i]))
			default:
				i := los(int64(len(zywe)))
				zmiany = append(zmiany, usuniecie(zywe[i].ID))
				zywe = slices.Delete(zywe, int(i), int(i)+1)
			}
		}
		b.zapisz(zmiany...)
		// Każdy kawałek jest odświeżany rzadko, więc różnice obejmują wiele list naraz.
		for range 3 {
			odswiez(magazyn.Kawalek{X: los(7) - 3, Y: los(7) - 3})
		}
		if t.Failed() {
			return
		}
	}
	for k := range kopie {
		odswiez(k)
	}
}

func TestSladyZostajaSiedemDni(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := nowaTablica(t)
		usuwany, przesuwany := element(100, 100, 200, 200), element(100, 100, 200, 200)
		zostaje := element(300, 300, 400, 400)
		v1 := b.zapisz(dodanie(usuwany), dodanie(przesuwany), dodanie(zostaje))
		przesuwany.Obrys = magazyn.Obrys{X0: bok + 100, Y0: 100, X1: bok + 200, Y1: 200}
		v2 := b.zapisz(usuniecie(usuwany.ID), zmiana(przesuwany))

		time.Sleep(6 * doba) // czas w synctest jest udawany i mija od razu
		b.zapisz(dodanie(element(5*bok+100, 100, 5*bok+200, 200)))
		b.roznice(0, 0, v1, nil, []uuid.UUID{usuwany.ID, przesuwany.ID})

		time.Sleep(2 * doba)
		b.zapisz(dodanie(element(5*bok+100, 100, 5*bok+200, 200)))
		stary := b.czytaj(0, 0, v1)
		if !stary.OdNowa {
			t.Error("po 8 dniach starsza wersja ma dostać polecenie wczytania od nowa")
		}
		sprawdzZbior(t, "kawałek wczytany od nowa", identyfikatory(stary.Elementy), []uuid.UUID{zostaje.ID})
		b.roznice(0, 0, v2, nil, nil) // kto widział już usunięcia, dalej dostaje różnice
	})
}

func TestRownoczesneListy(t *testing.T) {
	b := nowaTablica(t)
	const ile = 100
	var grupa sync.WaitGroup
	wersje := make([]int64, ile)
	var dobre []uuid.UUID
	for i := range ile {
		e := element(100, 100, 200, 200)
		dobre = append(dobre, e.ID)
		grupa.Go(func() {
			wersja, err := b.m.Zapisz(t.Context(), b.lista(dodanie(e)))
			if err != nil {
				t.Error(err)
			}
			wersje[i] = wersja
		})
		// Błędna lista czekająca razem z dobrymi nie może ich zepsuć ani zapisać swojej połowy.
		grupa.Go(func() {
			_, err := b.m.Zapisz(t.Context(), b.lista(dodanie(element(100, 100, 200, 200)), zmiana(element(1, 1, 2, 2))))
			if !errors.Is(err, magazyn.ErrBrakElementu) {
				t.Errorf("błędna lista: %v", err)
			}
		})
	}
	grupa.Wait()
	b.ma(0, 0, dobre...)
	slices.Sort(wersje)
	for i, v := range wersje {
		if v != int64(i+1) {
			t.Fatalf("wersje list to %v, a miały być kolejne od 1", wersje)
		}
	}
}

func TestWidocznyFragmentDuzejTablicy(t *testing.T) {
	b := nowaTablica(t)
	los := kostka(2)
	// 20 punktów z naciskiem, jak krótka kreska pisma.
	wyglad := json.RawMessage(`{"x":0,"y":0,"przesuniecia":[` + strings.Repeat("[35,-20,500],", 19) +
		`[35,-20,500]],"kolor":"#f76c00","grubosc":40,"krycie":100}`)
	var zmiany []magazyn.Zmiana
	for i := range 50_000 {
		x, y := los(40*bok), los(40*bok)
		e := element(x, y, x+700, y+400)
		e.Wyglad = wyglad
		zmiany = append(zmiany, dodanie(e))
		if len(zmiany) == 500 || i == 49_999 {
			b.zapisz(zmiany...)
			zmiany = nil
		}
	}

	var czasy []time.Duration
	var rozmiar, ile int
	for range 5 {
		var odczyty []magazyn.Odczyt
		start := time.Now()
		// Ekran 1920×1080 przy 50% to najwyżej 5×4 kawałki.
		for x := range int64(5) {
			for y := range int64(4) {
				odczyty = append(odczyty, b.czytaj(10+x, 10+y, 0))
			}
		}
		czasy = append(czasy, time.Since(start))
		dane, err := json.Marshal(odczyty)
		if err != nil {
			t.Fatal(err)
		}
		rozmiar, ile = len(dane), 0
		for _, o := range odczyty {
			ile += len(o.Elementy)
		}
	}
	slices.Sort(czasy)
	t.Logf("%d elementów, %d B, mediana %v", ile, rozmiar, czasy[2])
	if ile < 300 {
		t.Errorf("w widocznym fragmencie tylko %d elementów, a powinno być kilkaset", ile)
	}
	if czasy[2] > 50*time.Millisecond {
		t.Errorf("odczyt widocznego fragmentu trwał %v, a może najwyżej 50 ms", czasy[2])
	}
	if rozmiar > 500_000 {
		t.Errorf("widoczny fragment ma %d B, a może najwyżej 500 KB", rozmiar)
	}
}
