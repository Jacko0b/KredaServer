// Skróty haseł: zasady dla nowego hasła, bcrypt i ograniczenie liczby skrótów liczonych naraz.

package konta

import (
	"context"
	_ "embed" // lista popularnych haseł
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	kosztSkrotu     = 12
	skrotyNaraz     = 2 // każdy zajmuje cały rdzeń, a serwer musi w tym czasie obsługiwać rysowanie
	najmniejZnakow  = 10
	najwiecejBajtow = 72 // dalszej części hasła bcrypt nie bierze pod uwagę
)

// Skrót losowego hasła, którego nikt nie zna. Porównanie z nim trwa tyle samo, co z hasłem istniejącego konta.
const skrotNikogo = "$2a$12$K9UvehURLFSrxqQ6hvXL3e3UKTvMgFDKOhQTfjr2o6mEHNBvDttOi"

// Hasła od 10 znaków z listy 100 000 najpopularniejszych (SecLists, xato-net), małymi literami.
//
//go:embed popularne_hasla.txt
var popularneHasla string

var (
	errKrotkieHaslo   = BladPola{"haslo", "Hasło musi mieć co najmniej 10 znaków."}
	errDlugieHaslo    = BladPola{"haslo", "Hasło jest za długie."}
	errPopularneHaslo = BladPola{"haslo", "To hasło jest zbyt popularne. Wybierz inne."}
)

// hasla liczy skróty, najwyżej tyle naraz, ile jest miejsc.
type hasla struct {
	miejsca miejsca
}

func noweHasla() hasla {
	return hasla{miejsca: make(miejsca, skrotyNaraz)}
}

// nowySkrot nie sprawdza zasad. Kto go woła, zaczyna od sprawdzNoweHaslo, zanim stanie w jakiejkolwiek kolejce.
func (h hasla) nowySkrot(ctx context.Context, haslo string) ([]byte, error) {
	if err := h.miejsca.zajmij(ctx); err != nil {
		return nil, err
	}
	defer h.miejsca.zwolnij()
	return bcrypt.GenerateFromPassword([]byte(haslo), kosztSkrotu)
}

func (h hasla) pasuje(ctx context.Context, skrot []byte, haslo string) (bool, error) {
	if err := h.miejsca.zajmij(ctx); err != nil {
		return false, err
	}
	defer h.miejsca.zwolnij()
	err := bcrypt.CompareHashAndPassword(skrot, []byte(haslo))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	return err == nil && len(haslo) <= najwiecejBajtow, err
}

func sprawdzNoweHaslo(haslo string) error {
	switch {
	case utf8.RuneCountInString(haslo) < najmniejZnakow:
		return errKrotkieHaslo
	case len(haslo) > najwiecejBajtow:
		return errDlugieHaslo
	case slices.Contains(strings.Fields(popularneHasla), strings.ToLower(haslo)):
		return errPopularneHaslo
	}
	return nil
}
