// Wiadomości od serwera do przeglądarki. Każda funkcja Koduj… zwraca gotowy JSON jednej wiadomości.

package protokol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2" // w odróżnieniu od v1 umie wpisać pola wyglądu między pola elementu
	"uuid"
)

// WyslanyElement to element z tym, co ustalił serwer. Pola wyglądu są obok pozostałych, tak jak przysłała je przeglądarka.
type WyslanyElement struct {
	ID        uuid.UUID      `json:"id"`
	Rodzaj    string         `json:"rodzaj"`
	Kolejnosc int64          `json:"kolejnosc"`
	Wersja    int64          `json:"wersja"`
	Wyglad    jsontext.Value `json:",embed"`

	Przypiecia Przypiecia `json:"przypiecia,omitempty"`
}

// WyslanaZmiana ma element przy Dodaj i Zmien, a sam identyfikator przy Usun.
type WyslanaZmiana struct {
	Operacja Operacja        `json:"operacja"`
	Element  *WyslanyElement `json:"element,omitempty"`
	ID       uuid.UUID       `json:"id,omitzero"`
}

// WyslanyKawalek to porcja całego kawałka albo różnic od wersji, którą karta już miała.
type WyslanyKawalek struct {
	X        int64            `json:"x"`
	Y        int64            `json:"y"`
	Wersja   int64            `json:"wersja"`
	OdNowa   bool             `json:"odNowa"`
	Elementy []WyslanyElement `json:"elementy"`
	Usuniete []uuid.UUID      `json:"usuniete"`
	Dalej    bool             `json:"dalej"` // to nie jest ostatnia porcja
}

// ObecnaKarta to jedna otwarta karta przeglądarki. Ta sama osoba może mieć ich kilka.
type ObecnaKarta struct {
	Karta int64  `json:"karta"`
	Konto int64  `json:"konto"` // po nim przeglądarka łączy karty jednej osoby i usuwa ją z tablicy
	Nick  string `json:"nick"`
	Kolor int    `json:"kolor"` // numer koloru osoby na tej tablicy, od 0
	Widok *Widok `json:"widok,omitempty"`
}

// KodujOsoby mówi karcie "ty", kto jest na tablicy, razem z nią.
func KodujOsoby(ty int64, osoby []ObecnaKarta) ([]byte, error) {
	return json.Marshal(struct {
		Typ   string        `json:"typ"`
		Ty    int64         `json:"ty"`
		Osoby []ObecnaKarta `json:"osoby"`
	}{"osoby", ty, osoby})
}

// KodujNazwe mówi, jak nazywa się tablica.
func KodujNazwe(nazwa string) ([]byte, error) {
	return json.Marshal(struct {
		Typ   string `json:"typ"`
		Nazwa string `json:"nazwa"`
	}{"nazwa", nazwa})
}

// KodujKawalek odpowiada na prośbę o jeden kawałek.
func KodujKawalek(k WyslanyKawalek) ([]byte, error) {
	return json.Marshal(struct {
		Typ string `json:"typ"`
		WyslanyKawalek
	}{"kawalek", k})
}

// KodujZmiane przekazuje zapisane zmiany, których odbiorca nie zna. Wersja to ta, do której po nich zna całą tablicę.
func KodujZmiane(wersja int64, zmiany []WyslanaZmiana) ([]byte, error) {
	return json.Marshal(struct {
		Typ    string          `json:"typ"`
		Wersja int64           `json:"wersja"`
		Zmiany []WyslanaZmiana `json:"zmiany"`
	}{"zmiana", wersja, zmiany})
}

// KodujPotwierdzenie mówi autorowi, że lista jest w bazie. Kolejność, choćby pusta, jest tylko przy
// pierwszym zapisie listy: po nil w wiadomości nie ma tego pola.
func KodujPotwierdzenie(lista uuid.UUID, wersja int64, kolejnosc map[uuid.UUID]int64) ([]byte, error) {
	return json.Marshal(struct {
		Typ       string              `json:"typ"`
		ID        uuid.UUID           `json:"id"`
		Wersja    int64               `json:"wersja"`
		Kolejnosc map[uuid.UUID]int64 `json:"kolejnosc,omitzero"`
	}{"potwierdzenie", lista, wersja, kolejnosc})
}

// KodujBlad mówi, dlaczego wiadomość została odrzucona. Przy liście zmian podaje też jej identyfikator i to, czy powodem
// jest jej wielkość.
func KodujBlad(lista uuid.UUID, powod string, zaDuza bool) ([]byte, error) {
	return json.Marshal(struct {
		Typ    string    `json:"typ"`
		ID     uuid.UUID `json:"id,omitzero"`
		Powod  string    `json:"powod"`
		ZaDuza bool      `json:"zaDuza,omitzero"`
	}{"blad", lista, powod, zaDuza})
}

// KodujPuls daje znak, że połączenie działa, choć nic się nie dzieje.
func KodujPuls() []byte {
	return []byte(`{"typ":"puls"}`)
}

// KodujPunkty przekazuje część kreski, którą rysuje inna karta.
func KodujPunkty(karta int64, p Punkty) ([]byte, error) {
	return json.Marshal(struct {
		Typ    string         `json:"typ"`
		Karta  int64          `json:"karta"`
		ID     uuid.UUID      `json:"id"`
		Wyglad jsontext.Value `json:",embed"`
	}{"punkty", karta, p.ID, p.Wyglad})
}

// KodujPorzuc mówi, że inna karta zrezygnowała z rysowanej kreski.
func KodujPorzuc(karta int64, p Porzuc) ([]byte, error) {
	return json.Marshal(struct {
		Typ   string    `json:"typ"`
		Karta int64     `json:"karta"`
		ID    uuid.UUID `json:"id"`
	}{"porzuc", karta, p.ID})
}

// KodujLaser przekazuje część śladu lasera innej karty.
func KodujLaser(karta int64, l Laser) ([]byte, error) {
	return json.Marshal(struct {
		Typ   string         `json:"typ"`
		Karta int64          `json:"karta"`
		Tresc jsontext.Value `json:",embed"`
	}{"laser", karta, l.Tresc})
}

// KodujKursor przekazuje położenie kursora innej karty.
func KodujKursor(karta int64, k Kursor) ([]byte, error) {
	return json.Marshal(struct {
		Typ   string `json:"typ"`
		Karta int64  `json:"karta"`
		Kursor
	}{"kursor", karta, k})
}

// KodujWidok przekazuje, na co patrzy inna karta.
func KodujWidok(karta int64, w Widok) ([]byte, error) {
	return json.Marshal(struct {
		Typ   string `json:"typ"`
		Karta int64  `json:"karta"`
		Widok
	}{"widok", karta, w})
}
