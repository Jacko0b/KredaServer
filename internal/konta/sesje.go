// Logowanie i sesje: przeglądarka trzyma losowy klucz, a baza tylko jego skrót.

package konta

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

const (
	bajtyKlucza  = 32 // 256 bitów
	waznoscSesji = 14 * 24 * time.Hour
	// Dokładność czasu ostatniego użycia. Bez niej każde żądanie, także odczyt, zapisywałoby coś w bazie.
	dokladnoscUzycia = time.Hour
)

var (
	// ErrZleDane nie mówi, czy zły jest nick, czy hasło.
	ErrZleDane = errors.New("nieprawidłowy nick lub hasło")
	// ErrBrakSesji znaczy, że trzeba się zalogować.
	ErrBrakSesji = errors.New("brak ważnej sesji")
)

// Osoba jest zalogowana. Powstaje tylko w tym pakiecie, po sprawdzeniu sesji.
type Osoba struct {
	id    int64
	nick  string
	sesja []byte // skrót klucza
}

// Nick zwraca nazwę widoczną dla innych.
func (o Osoba) Nick() string {
	return o.nick
}

// Zaloguj sprawdza hasło i zwraca klucz nowej sesji. Po nieudanych próbach czeka coraz dłużej, a gdy czekających
// jest za dużo, zwraca ZaDuzoProb. Nieistniejący nick przechodzi tę samą drogę co istniejący.
func (k *Konta) Zaloguj(ctx context.Context, nick, haslo string, adres netip.Addr) (string, error) {
	nick, siec := nickMaly(nick), siecAdresu(adres)
	if !dozwolonyNick.MatchString(nick) {
		nick = "" // takiego konta nie może być, więc wszystkie te próby liczą się razem
	}
	czekanie, err := k.hamulec.zacznij(nick, siec)
	if err != nil {
		return "", err
	}
	if err := odczekaj(ctx, czekanie); err != nil {
		return "", err
	}
	konto, err := k.sprawdzHaslo(ctx, nick, haslo)
	if err != nil {
		return "", err
	}
	klucz, err := k.nowaSesja(ctx, konto)
	if err != nil {
		return "", err
	}
	k.hamulec.udalaSie(nick, siec)
	return klucz, nil
}

func (k *Konta) sprawdzHaslo(ctx context.Context, nick, haslo string) (magazyn.Konto, error) {
	konto, err := k.magazyn.ZnajdzKonto(ctx, nick)
	nieznane := errors.Is(err, magazyn.ErrBrak)
	if nieznane {
		konto.Haslo = []byte(skrotNikogo)
	} else if err != nil {
		return magazyn.Konto{}, err
	}
	pasuje, err := k.hasla.pasuje(ctx, konto.Haslo, haslo)
	if err != nil {
		return magazyn.Konto{}, err
	}
	if nieznane || !pasuje {
		return magazyn.Konto{}, ErrZleDane
	}
	return konto, nil
}

func (k *Konta) nowaSesja(ctx context.Context, konto magazyn.Konto) (string, error) {
	klucz := nowyKlucz()
	teraz := time.Now()
	if err := k.magazyn.UsunStareSesje(ctx, teraz.Add(-waznoscSesji)); err != nil {
		return "", err
	}
	err := k.magazyn.DodajSesje(ctx, skrotKlucza(klucz), konto, teraz)
	if errors.Is(err, magazyn.ErrBrak) { // hasło zmieniło się w trakcie logowania
		return "", ErrZleDane
	}
	return klucz, err
}

// Rozpoznaj zamienia klucz z przeglądarki na osobę albo zwraca ErrBrakSesji. Liczy się jako użycie sesji.
func (k *Konta) Rozpoznaj(ctx context.Context, klucz string) (Osoba, error) {
	skrot := skrotKlucza(klucz)
	sesja, err := k.waznaSesja(ctx, skrot)
	if err != nil {
		return Osoba{}, err
	}
	if err := k.odnotujUzycie(ctx, skrot, sesja.Uzyto); err != nil {
		return Osoba{}, err
	}
	return Osoba{id: sesja.Konto, nick: sesja.Nick, sesja: skrot}, nil
}

// waznaSesja tylko sprawdza sesję i jej nie przedłuża.
func (k *Konta) waznaSesja(ctx context.Context, skrot []byte) (magazyn.Sesja, error) {
	sesja, err := k.magazyn.ZnajdzSesje(ctx, skrot, time.Now().Add(-waznoscSesji))
	if errors.Is(err, magazyn.ErrBrak) {
		return magazyn.Sesja{}, ErrBrakSesji
	}
	return sesja, err
}

// odnotujUzycie przedłuża ważność sesji, licząc od teraz.
func (k *Konta) odnotujUzycie(ctx context.Context, skrot []byte, poprzednie time.Time) error {
	teraz := time.Now()
	if teraz.Sub(poprzednie) <= dokladnoscUzycia {
		return nil
	}
	return k.magazyn.OdnotujUzycie(ctx, skrot, teraz)
}

// Wyloguj kończy tę sesję, przez którą osoba przyszła, razem z jej kontekstami z DopokiMaPrawo. Pozostałe sesje
// tej osoby działają dalej.
func (k *Konta) Wyloguj(ctx context.Context, osoba Osoba) error {
	if err := k.magazyn.UsunSesje(ctx, osoba.sesja); err != nil {
		return err
	}
	k.przerwijObecnych(func(o Przepustka) bool { return bytes.Equal(o.osoba.sesja, osoba.sesja) })
	return nil
}

// nowyKlucz losuje klucz sesji albo zaproszenia. W bazie zostaje tylko jego skrót.
func nowyKlucz() string {
	losowe := make([]byte, bajtyKlucza)
	_, _ = rand.Read(losowe) // nigdy nie zwraca błędu
	return base64.RawURLEncoding.EncodeToString(losowe)
}

func skrotKlucza(klucz string) []byte {
	skrot := sha256.Sum256([]byte(klucz))
	return skrot[:]
}

func odczekaj(ctx context.Context, czas time.Duration) error {
	select {
	case <-time.After(czas):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
