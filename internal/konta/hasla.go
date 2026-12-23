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
	errKrotkieHaslo   = errors.New("hasło musi mieć co najmniej 10 znaków")
	errDlugieHaslo    = errors.New("hasło może mieć najwyżej 72 bajty")
	errPopularneHaslo = errors.New("to hasło jest na liście najpopularniejszych, wybierz inne")
)

// hasla liczy skróty. Kanał ma tyle miejsc, ile skrótów może liczyć się naraz.
type hasla struct {
	miejsca chan struct{}
}

func noweHasla() hasla {
	return hasla{miejsca: make(chan struct{}, skrotyNaraz)}
}

func (h hasla) nowySkrot(ctx context.Context, haslo string) ([]byte, error) {
	if err := sprawdzNoweHaslo(haslo); err != nil {
		return nil, err
	}
	if err := h.zajmij(ctx); err != nil {
		return nil, err
	}
	defer h.zwolnij()
	return bcrypt.GenerateFromPassword([]byte(haslo), kosztSkrotu)
}

func (h hasla) pasuje(ctx context.Context, skrot []byte, haslo string) (bool, error) {
	if err := h.zajmij(ctx); err != nil {
		return false, err
	}
	defer h.zwolnij()
	err := bcrypt.CompareHashAndPassword(skrot, []byte(haslo))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	return err == nil && len(haslo) <= najwiecejBajtow, err
}

func (h hasla) zajmij(ctx context.Context) error {
	select {
	case h.miejsca <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h hasla) zwolnij() {
	<-h.miejsca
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
