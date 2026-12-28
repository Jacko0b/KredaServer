// Testy przypięć: koniec strzałki idzie za celem, co odpina go i przypina z powrotem, czego nie wolno przypiąć i limity.

package magazyn

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"
	"uuid"
)

func ksztaltW(id uuid.UUID, x, y, szerokosc, wysokosc int64) Element {
	return Element{
		ID: id, Rodzaj: rodzajCelu, Obrys: Obrys{X0: x - 10, Y0: y - 10, X1: x + szerokosc + 10, Y1: y + wysokosc + 10},
		Wyglad: json.RawMessage(fmt.Sprintf(`{"figura":"kolo","x":%d,"y":%d,"szerokosc":%d,"wysokosc":%d}`, x, y, szerokosc, wysokosc)),
	}
}

// strzalkaMiedzy ma obrys, który wystaje poza końce o 50.
func strzalkaMiedzy(od, do Punkt, przypiecia map[KoniecStrzalki]Przypiecie) Element {
	return Element{
		ID: uuid.NewV4(), Rodzaj: rodzajStrzalki, Przypiecia: przypiecia,
		Obrys:  Obrys{X0: min(od.X, do.X) - 50, Y0: min(od.Y, do.Y) - 50, X1: max(od.X, do.X) + 50, Y1: max(od.Y, do.Y) + 50},
		Wyglad: json.RawMessage(fmt.Sprintf(`{"x":%d,"y":%d,"dx":%d,"dy":%d,"groty":"koniec"}`, od.X, od.Y, do.X-od.X, do.Y-od.Y)),
	}
}

func przypietyKoniec(cel uuid.UUID, x, y float64) map[KoniecStrzalki]Przypiecie {
	return map[KoniecStrzalki]Przypiecie{Koniec: {Cel: cel, X: x, Y: y}}
}

// konceStrzalki czyta strzałkę z kawałka 0,0.
func konceStrzalki(t *testing.T, m *Magazyn, tablica, strzalka uuid.UUID) (od, do Punkt, przypiecia map[KoniecStrzalki]Przypiecie) {
	t.Helper()
	e, jest := zawartosc(t, m, tablica)[strzalka]
	if !jest {
		t.Fatalf("w kawałku 0,0 nie ma strzałki %s", strzalka)
	}
	var w struct{ X, Y, Dx, Dy int64 }
	if err := json.Unmarshal(e.Wyglad, &w); err != nil {
		t.Fatal(err)
	}
	od, do = Punkt{w.X, w.Y}, Punkt{w.X + w.Dx, w.Y + w.Dy}
	if chce := strzalkaMiedzy(od, do, nil).Obrys; e.Obrys != chce {
		t.Errorf("obrys strzałki %+v, a miał być %+v", e.Obrys, chce)
	}
	return od, do, e.Przypiecia
}

func sprawdzStrzalke(t *testing.T, m *Magazyn, tablica, strzalka uuid.UUID, kiedy string, od, do Punkt, przypiecia map[KoniecStrzalki]Przypiecie) {
	t.Helper()
	jestOd, jestDo, jestPrzypiecia := konceStrzalki(t, m, tablica, strzalka)
	if jestOd != od || jestDo != do || !reflect.DeepEqual(jestPrzypiecia, przypiecia) {
		t.Errorf("%s: strzałka biegnie od %v do %v z przypięciami %v, a miała od %v do %v z %v",
			kiedy, jestOd, jestDo, jestPrzypiecia, od, do, przypiecia)
	}
}

func TestPrzypietyKoniecIdzieZaCelem(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	cel := ksztaltW(uuid.NewV4(), 1000, 1000, 301, 200)
	przypiecia := przypietyKoniec(cel.ID, 0.5, 1)
	// Strzałka jest na liście przed celem i ma koniec w złym miejscu.
	s := strzalkaMiedzy(Punkt{100, 100}, Punkt{0, 0}, przypiecia)
	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, 1, dodania(s, cel)...))
	if err != nil {
		t.Fatal(err)
	}
	sprawdzStrzalke(t, m, id, s.ID, "po dodaniu", Punkt{100, 100}, Punkt{1151, 1200}, przypiecia)
	if len(zapis.Dopasowane) != 1 || !reflect.DeepEqual(*zapis.Dopasowane[0].ZBazy, zawartosc(t, m, id)[s.ID]) {
		t.Errorf("dopasowane %+v, a miała być sama strzałka", zapis.Dopasowane)
	}

	zapis, err = m.Zapisz(t.Context(), listaOsoby(id, 1, przesuniecia(Punkt{1000, 15_000}, cel)...))
	if err != nil {
		t.Fatal(err)
	}
	sprawdzStrzalke(t, m, id, s.ID, "po przesunięciu", Punkt{100, 100}, Punkt{1151, 15_200}, przypiecia)
	if chce := []string{"0,0", "0,0", "0,1"}; len(zapis.Dopasowane) != 1 || !reflect.DeepEqual(zapis.Dopasowane[0].Kawalki, chce) {
		t.Errorf("dopasowane %+v, a miała być strzałka z kawałkami %v", zapis.Dopasowane, chce)
	}

	zapiszListy(t, m, listaOsoby(id, 1, Zmiana{Operacja: Zmien, Element: ksztaltW(cel.ID, 2000, 1000, 100, 100)}))
	sprawdzStrzalke(t, m, id, s.ID, "po zmianie rozmiaru", Punkt{100, 100}, Punkt{2050, 1100}, przypiecia)
	zapiszListy(t, m, listaOsoby(id, 1, przesuniecia(Punkt{300, 300}, s)...))
	sprawdzStrzalke(t, m, id, s.ID, "po przesunięciu samej strzałki", Punkt{300, 300}, Punkt{2050, 1100}, przypiecia)

	s.Przypiecia = nil
	zapiszListy(t, m, listaOsoby(id, 1, Zmiana{Operacja: Zmien, Element: s}), listaOsoby(id, 1, przesuniecia(Punkt{}, cel)...))
	sprawdzStrzalke(t, m, id, s.ID, "po odpięciu", Punkt{100, 100}, Punkt{0, 0}, nil)
}

func TestStrzalkaPrzesunietaZCelemZachowujeDlugosc(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	cel := ksztaltW(uuid.NewV4(), 1000, 1000, 200, 200)
	przypiecia := map[KoniecStrzalki]Przypiecie{Poczatek: {Cel: cel.ID, X: 1, Y: 0.5}}
	s := strzalkaMiedzy(Punkt{1200, 1100}, Punkt{3000, 1100}, przypiecia)
	zapiszListy(t, m, listaOsoby(id, 1, dodania(cel, s)...))

	// W obu kolejnościach, bo koniec dopasowuje się dopiero po całej liście.
	zapiszListy(t, m, listaOsoby(id, 1, append(przesuniecia(Punkt{1100, 1010}, cel), przesuniecia(Punkt{1300, 1110}, s)...)...))
	sprawdzStrzalke(t, m, id, s.ID, "najpierw cel", Punkt{1300, 1110}, Punkt{3100, 1110}, przypiecia)
	zapiszListy(t, m, listaOsoby(id, 1, append(przesuniecia(Punkt{1200, 1100}, s), przesuniecia(Punkt{1000, 1000}, cel)...)...))
	sprawdzStrzalke(t, m, id, s.ID, "najpierw strzałka", Punkt{1200, 1100}, Punkt{3000, 1100}, przypiecia)
}

func TestPrzywroceniePrzypinaTylkoKoniecKtoregoNiktNieRuszyl(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	cel := ksztaltW(uuid.NewV4(), 1000, 1000, 200, 200)
	przypiecia := przypietyKoniec(cel.ID, 0, 0.5)
	od, do := Punkt{100, 100}, Punkt{1000, 1100}
	nieruszona, ruszona := strzalkaMiedzy(od, do, przypiecia), strzalkaMiedzy(od, do, przypiecia)
	zapiszListy(t, m, listaOsoby(id, 1, dodania(cel, nieruszona, ruszona)...))

	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, 1, operacje(Usun, cel)...))
	if err != nil {
		t.Fatal(err)
	}
	if len(zapis.Dopasowane) != 2 {
		t.Errorf("dopasowane %+v, a miały być obie strzałki, bo przestały być przypięte", zapis.Dopasowane)
	}
	sprawdzStrzalke(t, m, id, nieruszona.ID, "po usunięciu celu", od, do, nil)

	// Ktoś zmienia tylko wygląd jednej strzałki, a drugiej także koniec. Żadna nie ma w elemencie przypięcia.
	nieruszona.Przypiecia = nil
	przesunieta := strzalkaMiedzy(od, Punkt{500, 500}, nil)
	przesunieta.ID = ruszona.ID
	zapiszListy(t, m,
		listaOsoby(id, 2, Zmiana{Operacja: Zmien, Element: nieruszona}, Zmiana{Operacja: Zmien, Element: przesunieta}),
		listaOsoby(id, 1, operacje(Dodaj, cel)...))
	sprawdzStrzalke(t, m, id, nieruszona.ID, "nieruszona", od, do, przypiecia)
	sprawdzStrzalke(t, m, id, ruszona.ID, "ruszona", od, Punkt{500, 500}, nil)
}

func TestPrzypiecieDoUsunietegoCeluNieOdrzucaListy(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	cel := ksztaltW(uuid.NewV4(), 1000, 1000, 200, 200)
	zapiszListy(t, m, listaOsoby(id, 1, dodania(cel)...), listaOsoby(id, 1, operacje(Usun, cel)...))
	s := strzalkaMiedzy(Punkt{100, 100}, Punkt{900, 900}, przypietyKoniec(cel.ID, 0, 0.5))

	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, 2, dodania(s)...))
	if err != nil || zapis.Skutki[0].ZBazy.Przypiecia != nil {
		t.Errorf("skutki %+v i błąd %v, a miała się zapisać strzałka bez przypięcia", zapis.Skutki, err)
	}
	sprawdzStrzalke(t, m, id, s.ID, "z usuniętym celem", Punkt{100, 100}, Punkt{900, 900}, nil)
}

func TestZlyCelOdrzucaListe(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id, inna := DodajTablice(t, m), DodajTablice(t, m)
	cel, obcy, kreska := ksztaltW(uuid.NewV4(), 0, 0, 100, 100), ksztaltW(uuid.NewV4(), 0, 0, 100, 100), kreskaO(1)
	s := strzalkaMiedzy(Punkt{500, 500}, Punkt{100, 50}, przypietyKoniec(cel.ID, 1, 0.5))
	zapiszListy(t, m, listaOsoby(id, 1, dodania(cel, kreska, s)...), listaOsoby(inna, 1, dodania(obcy)...))
	kreskaZamiastCelu := kreskaO(1)
	kreskaZamiastCelu.ID = cel.ID
	przypieta := func(cel uuid.UUID) Element {
		return strzalkaMiedzy(Punkt{500, 500}, Punkt{0, 0}, przypietyKoniec(cel, 0, 0))
	}
	naInny := przypieta(obcy.ID)
	naInny.ID = s.ID
	przed := zawartosc(t, m, id)

	for nazwa, zmiana := range map[string]Zmiana{
		"element innej tablicy":           {Operacja: Dodaj, Element: przypieta(obcy.ID)},
		"zmiana na element innej tablicy": {Operacja: Zmien, Element: naInny},
		"element, którego nie było":       {Operacja: Dodaj, Element: przypieta(uuid.NewV4())},
		"kreska":                          {Operacja: Dodaj, Element: przypieta(kreska.ID)},
		"inna strzałka":                   {Operacja: Dodaj, Element: przypieta(s.ID)},
		"cel, który przestaje być celem":  {Operacja: Zmien, Element: kreskaZamiastCelu},
	} {
		_, err := m.Zapisz(t.Context(), listaOsoby(id, 1, append(dodania(kreskaO(1)), zmiana)...))
		if !errors.Is(err, ErrZlyCel) {
			t.Errorf("%s: błąd %v, a miał być ErrZlyCel", nazwa, err)
		}
		if po := zawartosc(t, m, id); !reflect.DeepEqual(po, przed) {
			t.Errorf("%s: tablica zmieniła się z %+v na %+v", nazwa, przed, po)
		}
	}
}

// dodajPrzypiete dodaje krótkie strzałki przypięte do lewego górnego rogu celu, porcjami, bo naraz nie zmieściłyby się w limicie.
func dodajPrzypiete(t *testing.T, m *Magazyn, tablica uuid.UUID, cel Element, ile int) (strzalki []Element) {
	t.Helper()
	for range ile {
		strzalki = append(strzalki, strzalkaMiedzy(Punkt{500, 500}, Punkt{100, 100}, przypietyKoniec(cel.ID, 0, 0)))
	}
	for porcja := range slices.Chunk(strzalki, 500) {
		zapiszListy(t, m, listaOsoby(tablica, 1, dodania(porcja...)...))
	}
	return strzalki
}

// kosztPrzesuniecia to koszt elementu w jednym kawałku: stary i nowy wpis. Strzałka kosztuje jeszcze szukanie i sprawdzenie.
const kosztPrzesuniecia = 2

func TestStrzalkiCeluLiczaSieDoLimituListy(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	cel := ksztaltW(uuid.NewV4(), 100, 100, 100, 100)
	zapiszListy(t, m, listaOsoby(id, 1, dodania(cel)...))
	przesun := func(x int64) error {
		_, err := m.Zapisz(t.Context(), listaOsoby(id, 1, przesuniecia(Punkt{X: x, Y: 100}, cel)...))
		return err
	}
	dodajPrzypiete(t, m, id, cel, (maksWpisow-kosztPrzesuniecia)/(1+kosztSprawdzenia+kosztPrzesuniecia))
	if err := przesun(200); err != nil {
		t.Errorf("tyle strzałek mieści się w limicie, a jest błąd %v", err)
	}
	dodajPrzypiete(t, m, id, cel, 1)
	przed := wszystkieElementy(t, m)
	if err := przesun(300); !errors.Is(err, ErrZaDuzaLista) {
		t.Errorf("błąd %v, a miał być ErrZaDuzaLista", err)
	}
	if !reflect.DeepEqual(wszystkieElementy(t, m), przed) {
		t.Error("odrzucona lista coś zmieniła")
	}
}

// Sprawdzenie strzałki zajmuje zapisującego także wtedy, gdy nie ma w niej czego zmienić.
func TestStrzalkiKtorychNieTrzebaRuszacTezLiczaSieDoLimitu(t *testing.T) {
	for nazwa, usuniete := range map[string]bool{"cel zostaje w miejscu": false, "strzałki są usunięte": true} {
		t.Run(nazwa, func(t *testing.T) {
			m := otworz(t, nowyFolder(t))
			id := DodajTablice(t, m)
			cel := ksztaltW(uuid.NewV4(), 100, 100, 100, 100)
			zapiszListy(t, m, listaOsoby(id, 1, dodania(cel)...))
			przypnij := func(ile int) {
				strzalki := dodajPrzypiete(t, m, id, cel, ile)
				if usuniete {
					for porcja := range slices.Chunk(strzalki, 500) {
						zapiszListy(t, m, listaOsoby(id, 1, operacje(Usun, porcja...)...))
					}
				}
			}
			przesunWToSamoMiejsce := func() error {
				_, err := m.Zapisz(t.Context(), listaOsoby(id, 1, przesuniecia(Punkt{100, 100}, cel)...))
				return err
			}
			const najwiecej = (maksWpisow - kosztPrzesuniecia) / (1 + kosztSprawdzenia)
			przypnij(najwiecej)
			if err := przesunWToSamoMiejsce(); err != nil {
				t.Errorf("tyle strzałek mieści się w limicie, a jest błąd %v", err)
			}
			przypnij(1)
			if err := przesunWToSamoMiejsce(); !errors.Is(err, ErrZaDuzaLista) {
				t.Errorf("o jedną za dużo: błąd %v, a miał być ErrZaDuzaLista", err)
			}
			przypnij(maksWpisow - kosztPrzesuniecia - najwiecej - 1) // samo szukanie jeszcze mieści się w limicie
			if err := przesunWToSamoMiejsce(); !errors.Is(err, ErrZaDuzaLista) {
				t.Errorf("tuż pod limitem szukania: błąd %v, a miał być ErrZaDuzaLista", err)
			}
		})
	}
}

func TestPrzypieciaZnikajaZDawnoUsunietymiPorcjami(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := otworz(t, nowyFolder(t))
		id := DodajTablice(t, m)
		cel := ksztaltW(uuid.NewV4(), 0, 0, 100, 100)
		zapiszListy(t, m, listaOsoby(id, 1, dodania(cel)...), listaOsoby(id, 1, operacje(Usun, cel)...))
		_, err := m.zapis.ExecContext(t.Context(), `
			WITH RECURSIVE numery (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM numery WHERE i < ?)
			INSERT INTO przypiecia (tablica, strzalka, koniec, cel, x, y)
			SELECT ?, lower(hex(randomblob(16))), 'koniec', ?, 0, 0 FROM numery`, maksWpisow+1, id, cel.ID)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(czasSladow + time.Second)

		for _, chce := range []struct{ przypiec, celow int }{{1, 1}, {0, 0}} {
			zapiszListy(t, m, listaZKreska(id))
			var przypiec, celow int
			err := m.odczyt.QueryRowContext(t.Context(),
				"SELECT (SELECT count(*) FROM przypiecia), (SELECT count(*) FROM elementy WHERE id = ?)", cel.ID).Scan(&przypiec, &celow)
			if err != nil || przypiec != chce.przypiec || celow != chce.celow {
				t.Errorf("zostało %d przypięć i %d celów (błąd %v), a miało być %+v", przypiec, celow, err, chce)
			}
		}
	})
}

// Autor listy, która przywraca strzałkę, mógł jej nie widzieć, gdy ktoś ruszał jej cel, więc nie wie, czy jest przypięta.
func TestPrzywroconaStrzalkaWracaDoAutoraZTymCoMaBaza(t *testing.T) {
	const kuba, ola = 1, 2
	od, do := Punkt{100, 100}, Punkt{1000, 1100}
	for nazwa, celWraca := range map[string]bool{"cel wrócił, gdy jej nie było": true, "cel zniknął, gdy jej nie było": false} {
		t.Run(nazwa, func(t *testing.T) {
			m := otworz(t, nowyFolder(t))
			id := DodajTablice(t, m)
			cel := ksztaltW(uuid.NewV4(), 1000, 1000, 200, 200)
			przypiecia := przypietyKoniec(cel.ID, 0, 0.5)
			s := strzalkaMiedzy(od, do, przypiecia)
			usunCel, usunStrzalke := listaOsoby(id, kuba, operacje(Usun, cel)...), listaOsoby(id, ola, operacje(Usun, s)...)
			zapiszListy(t, m, listaOsoby(id, kuba, dodania(cel, s)...))
			if celWraca {
				zapiszListy(t, m, usunCel, usunStrzalke, listaOsoby(id, kuba, operacje(Dodaj, cel)...))
			} else {
				zapiszListy(t, m, usunStrzalke, usunCel)
				przypiecia = nil
			}

			zapis, err := m.Zapisz(t.Context(), listaOsoby(id, ola, operacje(Dodaj, s)...))
			if err != nil {
				t.Fatal(err)
			}
			sprawdzStrzalke(t, m, id, s.ID, "po przywróceniu", od, do, przypiecia)
			if len(zapis.Dopasowane) != 1 || !reflect.DeepEqual(*zapis.Dopasowane[0].ZBazy, zawartosc(t, m, id)[s.ID]) {
				t.Errorf("dopasowane %+v, a miała być sama strzałka, taka jak w bazie", zapis.Dopasowane)
			}
		})
	}
}

func TestCofniecieNajwiekszegoUsunieciaStrzalekMiesciSieWLimicie(t *testing.T) {
	const kosztUsuniecia = 4 + 1 + kosztSprawdzenia // cztery kawałki, szukanie i sprawdzenie
	for nazwa, zCelem := range map[string]bool{"same strzałki": false, "razem z celem": true} {
		t.Run(nazwa, func(t *testing.T) {
			ile := maksWpisow / kosztUsuniecia
			if zCelem { // strzałkę znajduje też szukanie celu, a sam cel to jeden kawałek
				ile = (maksWpisow - 1) / (kosztUsuniecia + 1)
			}
			m := otworz(t, nowyFolder(t))
			id := DodajTablice(t, m)
			cel := ksztaltW(uuid.NewV4(), 100, 100, 100, 100)
			var strzalki []Element
			for range ile {
				strzalki = append(strzalki, strzalkaMiedzy(Punkt{35_000, 100}, Punkt{100, 100}, przypietyKoniec(cel.ID, 0, 0)))
			}
			if kawalki := strzalki[0].Obrys.Kawalki(); len(kawalki) != 4 {
				t.Fatalf("strzałka leży w kawałkach %v, a miała w czterech", kawalki)
			}
			zapiszListy(t, m, listaOsoby(id, 1, dodania(cel)...), listaOsoby(id, 1, dodania(strzalki...)...))
			usuwane := strzalki
			if zCelem {
				usuwane = append([]Element{cel}, strzalki...)
			}
			zapiszListy(t, m, listaOsoby(id, 1, operacje(Usun, usuwane...)...))

			zapis, err := m.Zapisz(t.Context(), listaOsoby(id, 1, operacje(Dodaj, usuwane...)...))
			if err != nil {
				t.Fatalf("cofnięcie usunięcia: %v", err)
			}
			if len(zapis.Dopasowane) != ile {
				t.Errorf("autor dostał %d strzałek, a miał dostać %d", len(zapis.Dopasowane), ile)
			}
		})
	}
}
