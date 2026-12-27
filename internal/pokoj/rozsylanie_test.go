// Testy rozsyłania: co dostają karty po liście zmian, w jakiej kolejności wersji i jak dociera kursor i widok.

package pokoj

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/coder/websocket"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

func TestKartaDostajeWersjeWKolejnosci(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	const list = 40
	oglada := polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	for range 3 {
		autor := polacz(t, p, przepustka)
		go func() {
			for range list {
				_ = autor.polaczenie.Write(t.Context(), websocket.MessageText, []byte(dodanie()))
				time.Sleep(time.Second / 25) // trzech autorów to jedna osoba, więc razem mieszczą się w limicie
			}
		}()
	}

	var ostatnia int64
	for zmiany := 0; zmiany < 3*list; {
		_, dane, err := oglada.polaczenie.Read(t.Context())
		sprawdz(t, err)
		var w odebrana
		sprawdz(t, json.Unmarshal(dane, &w))
		switch w.Typ {
		case "zmiana":
			zmiany++
			if zmiany%10 == 0 {
				oglada.wyslij(patrzTu)
			}
		case "kawalek":
		default:
			continue
		}
		if w.Wersja < ostatnia {
			t.Fatalf("po wersji %d przyszła %q z wersją %d", ostatnia, w.Typ, w.Wersja)
		}
		ostatnia = w.Wersja
	}
}

func TestListaDocieraMimoRozlaczeniaAutora(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	oglada, autor := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	autor.wyslij(dodanie())
	sprawdz(t, autor.polaczenie.Close(websocket.StatusNormalClosure, ""))
	oglada.odbierz("zmiana")
}

func TestBladListyMaJejIdentyfikatorARozmowaTrwa(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	lista := uuid.NewV4().String()
	for nazwa, zmiana := range map[string]string{"zły kształt": `{"operacja":"wymaz"}`, "brak elementu": strings.Replace(dodanaKreska(uuid.NewV4(), 5000, ""), "dodaj", "zmien", 1)} {
		b.wyslij(`{"typ":"zmiana","id":"` + lista + `","zmiany":[` + zmiana + `]}`)
		if blad := b.odbierz("blad"); blad.ID != lista || blad.Powod == "" {
			t.Errorf("%s: %+v, a miał być powód i identyfikator %s", nazwa, blad, lista)
		}
	}
	b.wyslij(dodanie())
	b.odbierz("potwierdzenie")
}

func TestPoUsunieciuBrakujacegoElementuInniDostajaWlasciweZmiany(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	lista := func(zmiany ...string) string {
		return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), strings.Join(zmiany, ","))
	}
	usuniecie := func(id uuid.UUID) string { return fmt.Sprintf(`{"operacja":"usun","id":%q}`, id) }
	jest := uuid.NewV4()
	autor.wyslij(lista(dodanaKreska(jest, 5000, "")))
	oglada.odbierz("zmiana")

	autor.wyslij(lista(usuniecie(uuid.NewV4()), usuniecie(jest)))

	zmiany := oglada.odbierz("zmiana").Zmiany
	if len(zmiany) != 1 || zmiany[0].Operacja != "usun" || zmiany[0].ID != jest.String() {
		t.Errorf("zmiany %+v, a miało być samo usunięcie %s", zmiany, jest)
	}
}

func przywrocenia(ids ...uuid.UUID) string {
	zmiany := make([]string, len(ids))
	for i, id := range ids {
		zmiany[i] = fmt.Sprintf(`{"operacja":"dodaj","id":%q}`, id)
	}
	return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), strings.Join(zmiany, ","))
}

func TestPrzywroconyElementInniDostajaWCalosci(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	id, brak := uuid.NewV4(), uuid.NewV4()
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), dodanaKreska(id, 5000, "[7,8]")))
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[{"operacja":"usun","id":%q}]}`, uuid.NewV4(), id))
	autor.odbierz("potwierdzenie")
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; kolejnosc == nil || len(kolejnosc) != 0 {
		t.Errorf("po usunięciu kolejność to %v, a miała być pusta: jej brak oznacza powtórzoną listę", kolejnosc)
	}
	oglada.odbierz("zmiana")
	oglada.odbierz("zmiana")

	powrot := przywrocenia(brak, id)
	autor.wyslij(powrot)
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; len(kolejnosc) != 1 || kolejnosc[id.String()] != 1 {
		t.Errorf("po przywróceniu kolejność to %v, a miała podać tylko %s na miejscu 1", kolejnosc, id)
	}
	zmiany := oglada.odbierz("zmiana").Zmiany
	if len(zmiany) != 1 || zmiany[0].Operacja != "dodaj" || zmiany[0].Element.ID != id.String() ||
		zmiany[0].Element.Kolejnosc != 1 || fmt.Sprint(zmiany[0].Element.Przesuniecia) != "[[7 8]]" {
		t.Errorf("zmiany %+v, a miała być cała kreska %s", zmiany, id)
	}
	autor.wyslij(powrot)
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; kolejnosc != nil {
		t.Errorf("powtórzona lista ma kolejność %v, a miała jej nie mieć", kolejnosc)
	}
}

func przesuniecia(x int64, ids ...uuid.UUID) string {
	zmiany := make([]string, len(ids))
	for i, id := range ids {
		zmiany[i] = fmt.Sprintf(`{"operacja":"przesun","id":%q,"x":%d,"y":5000}`, id, x)
	}
	return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), strings.Join(zmiany, ","))
}

func TestPrzesunietyElementInniDostajaWCalosci(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzDalej) // tylko nowe miejsce, więc tej kreski jeszcze nie zna
	oglada.odbierz("kawalek")
	id, brak := uuid.NewV4(), uuid.NewV4()
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), dodanaKreska(id, 5000, "[7,8]")))
	autor.odbierz("potwierdzenie")

	autor.wyslij(przesuniecia(12_000, brak, id))

	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; len(kolejnosc) != 1 || kolejnosc[id.String()] != 1 {
		t.Errorf("kolejność to %v, a miała podać tylko %s na miejscu 1", kolejnosc, id)
	}
	zmiany := oglada.odbierz("zmiana").Zmiany
	if len(zmiany) != 1 || zmiany[0].Operacja != "zmien" || zmiany[0].Element.ID != id.String() ||
		zmiany[0].Element.X != 12_000 || fmt.Sprint(zmiany[0].Element.Przesuniecia) != "[[7 8]]" {
		t.Errorf("zmiany %+v, a miała być cała kreska %s w nowym miejscu", zmiany, id)
	}
}

func TestZmianaKolejnosciDocieraDoInnychIDajeSieCofnac(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	id, podSpod := uuid.NewV4(), uuid.NewV4()
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), dodanaKreska(id, 5000, "[7,8]")))
	autor.odbierz("potwierdzenie")
	oglada.odbierz("zmiana")

	for _, krok := range []struct {
		wiadomosc string
		chce      int64
	}{
		{fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[{"operacja":"podSpod","id":%q}]}`, podSpod, id), -1},
		{fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[{"operacja":"cofnijKolejnosc","id":%q,"lista":%q}]}`, uuid.NewV4(), id, podSpod), 1},
	} {
		autor.wyslij(krok.wiadomosc)
		if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; len(kolejnosc) != 1 || kolejnosc[id.String()] != krok.chce {
			t.Errorf("kolejność to %v, a miała podać tylko %s na miejscu %d", kolejnosc, id, krok.chce)
		}
		zmiany := oglada.odbierz("zmiana").Zmiany
		if len(zmiany) != 1 || zmiany[0].Operacja != "zmien" || zmiany[0].Element.Kolejnosc != krok.chce ||
			fmt.Sprint(zmiany[0].Element.Przesuniecia) != "[[7 8]]" {
			t.Errorf("zmiany %+v, a miała być cała kreska na miejscu %d", zmiany, krok.chce)
		}
	}
}

func TestOdrzuconePrzesuniecieMowiCzyListaJestZaDuza(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	id := uuid.NewV4()
	dlugaKreska := strings.TrimSuffix(strings.Repeat("[10,0,500],", 5000), ",")
	b.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), dodanaKreska(id, 0, dlugaKreska)))
	b.odbierz("potwierdzenie")

	b.wyslij(przesuniecia(100, slices.Repeat([]uuid.UUID{id}, 12)...))
	if blad := b.odbierz("blad"); !blad.ZaDuza {
		t.Errorf("%+v, a miało być zaDuza", blad)
	}
	b.wyslij(przesuniecia(protokol.MaksWspolrzedna, id))
	if blad := b.odbierz("blad"); blad.ZaDuza || blad.ID == "" {
		t.Errorf("%+v, a miał być identyfikator bez zaDuza", blad)
	}
}

// Protokół i magazyn nie mogą się wołać, więc granicę tablicy ma każdy z nich.
func TestGranicaTablicyJestWspolna(t *testing.T) {
	if protokol.MaksWspolrzedna != magazyn.MaksWspolrzedna {
		t.Errorf("w protokole %d, a w magazynie %d", protokol.MaksWspolrzedna, magazyn.MaksWspolrzedna)
	}
}

func TestDuzePrzywrocenieDocieraPoPowrocieKarty(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	const ile = 25 // po około 54 KB, więc razem ponad limit karty
	narysujDuzyKawalek(autor, ile)
	autor.wyslij(patrzTu)
	var ids []uuid.UUID
	for dalej := true; dalej; {
		porcja := autor.odbierz("kawalek")
		for _, e := range porcja.Elementy {
			ids = append(ids, uuid.MustParse(e.ID))
		}
		dalej = porcja.Dalej
	}
	autor.wyslij(strings.ReplaceAll(przywrocenia(ids...), "dodaj", "usun"))
	usuniete := autor.odbierz("potwierdzenie").Wersja
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")

	autor.wyslij(przywrocenia(ids...))
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; len(kolejnosc) != ile {
		t.Errorf("wróciło %d kresek, a miało %d", len(kolejnosc), ile)
	}
	if kod := oglada.kodZamkniecia(); kod != websocket.StatusTryAgainLater {
		t.Errorf("kod zamknięcia %d, a miał być %d", kod, websocket.StatusTryAgainLater)
	}
	wraca := polacz(t, p, przepustka)
	wraca.wyslij(fmt.Sprintf(`{"typ":"kawalki","kawalki":[{"x":0,"y":0,"wersja":%d}]}`, usuniete))
	elementow := 0
	for dalej := true; dalej; {
		porcja := wraca.odbierz("kawalek")
		elementow += len(porcja.Elementy)
		dalej = porcja.Dalej
	}
	if elementow != ile {
		t.Errorf("po powrocie karta dostała %d kresek, a miała %d", elementow, ile)
	}
}

const patrzDalej = `{"typ":"kawalki","kawalki":[{"x":1,"y":0,"wersja":0}]}`

func TestKursorIWidok(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor := polacz(t, p, przepustka)
	autor.odbierz("osoby") // dopiero teraz autor na pewno jest na liście osób przed oglądającym
	oglada := polacz(t, p, przepustka)
	oglada.wyslij(patrzDalej)
	oglada.odbierz("kawalek")

	// Pierwszy kursor jest poza widokiem. Trzeci już z niego wyszedł, ale oglądający musi o tym wiedzieć.
	for _, x := range []int64{1, 10240, 2} {
		autor.wyslij(fmt.Sprintf(`{"typ":"kursor","x":%d,"y":0}`, x))
	}
	autor.wyslij(`{"typ":"widok","x":-7,"y":0,"szerokosc":300,"wysokosc":200,"temu":5000,"za":7}`)
	for _, x := range []int64{10240, 2} {
		if kursor := oglada.odbierz("kursor"); kursor.X != x {
			t.Errorf("kursor na x=%d, a miał być na %d", kursor.X, x)
		}
	}
	if widok := oglada.odbierz("widok"); widok.X != -7 || widok.Temu != 5000 || widok.Za != 7 {
		t.Errorf("widok %+v", widok)
	}

	osoby := polacz(t, p, przepustka).odbierz("osoby").Osoby
	if len(osoby) != 3 || osoby[0].Widok == nil || osoby[0].Widok.X != -7 || osoby[0].Widok.Temu < 5000 || osoby[0].Widok.Za != 7 || osoby[0].Nick != "ola" {
		t.Errorf("nowa karta dowiedziała się o osobach %+v", osoby)
	}
}

func TestTemuWidokuNarasta(t *testing.T) {
	t.Parallel()
	odebrano := time.Now()
	k := &karta{widok: &protokol.Widok{X: 1, Szerokosc: 300, Wysokosc: 200, Temu: 5000}, widokOdebrano: odebrano}
	// Dwa razy, bo podanie widoku nie może zmieniać zapamiętanego.
	for range 2 {
		if widok := k.widokPo(odebrano.Add(2 * time.Second)); widok.X != 1 || widok.Temu != 7000 {
			t.Errorf("po 2 sekundach widok %+v, a temu miało być 7000", widok)
		}
	}
	if widok := (&karta{}).widokPo(odebrano); widok != nil {
		t.Errorf("karta bez widoku podała %+v", widok)
	}
}

func TestDopasowanaStrzalkePrzedPotwierdzeniemDostajeTezAutor(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	for _, karta := range []przegladarka{autor, oglada} {
		karta.wyslij(patrzTu)
		karta.odbierz("kawalek")
	}
	cel, strzalka := uuid.NewV4(), uuid.NewV4()
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[
		{"operacja":"dodaj","element":{"id":%q,"rodzaj":"ksztalt","figura":"kolo","x":5000,"y":5000,"szerokosc":100,
			"wysokosc":100,"kolor":"#000000","grubosc":10,"krycie":100}},
		{"operacja":"dodaj","element":{"id":%q,"rodzaj":"strzalka","x":5000,"y":5050,"dx":-900,"dy":0,"groty":"brak",
			"kolor":"#000000","grubosc":10,"krycie":100,"przypiecia":{"poczatek":{"element":%q,"x":0,"y":0.5}}}}]}`,
		uuid.NewV4(), cel, strzalka, cel))
	wersja := autor.odbierz("potwierdzenie").Wersja
	oglada.odbierz("zmiana")

	autor.wyslij(przesuniecia(6000, cel))

	uAutora := autor.odbierz("zmiana") // przed potwierdzeniem, bo odbierz pomija wcześniejsze wiadomości
	if uAutora.Wersja != wersja || len(uAutora.Zmiany) != 1 || uAutora.Zmiany[0].Element.ID != strzalka.String() ||
		uAutora.Zmiany[0].Element.X != 6000 {
		t.Errorf("autor dostał %+v, a miał dostać samą strzałkę i wersję %d sprzed listy", uAutora, wersja)
	}
	if potwierdzenie := autor.odbierz("potwierdzenie"); potwierdzenie.Wersja != wersja+1 || len(potwierdzenie.Kolejnosc) != 1 {
		t.Errorf("potwierdzenie %+v, a miało mieć wersję %d i kolejność samego celu", potwierdzenie, wersja+1)
	}
	if uInnych := oglada.odbierz("zmiana"); uInnych.Wersja != wersja+1 || len(uInnych.Zmiany) != 2 {
		t.Errorf("inni dostali %+v, a mieli dostać cel i strzałkę w jednej wiadomości", uInnych)
	}
}
