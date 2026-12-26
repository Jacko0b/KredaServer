// Zakładanie konta i zmiana hasła. Bez zaproszenia robi to tylko komenda właściciela serwera.

package konta

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

var (
	dozwolonyNick = regexp.MustCompile(`^[\p{L}\p{Nd}._-]{1,30}$`)

	errZlyNick    = BladPola{"nick", "Dozwolony nick to od 1 do 30 liter, cyfr, kropek, podkreśleń i myślników."}
	errZajetyNick = BladPola{"nick", "Ten nick jest zajęty. Wybierz inny."}
	errBrakKonta  = errors.New("nie ma konta o tym nicku")
)

// BladPola mówi osobie, które pole formularza ma poprawić ("nick", "haslo" albo "nazwa") i dlaczego.
type BladPola struct {
	Pole, Powod string
}

func (b BladPola) Error() string {
	return b.Powod
}

// ZalozKonto dodaje osobę bez zaproszenia. Od razu może się zalogować, ale nie jest na żadnej tablicy.
func (k *Konta) ZalozKonto(ctx context.Context, nick, haslo string) error {
	if err := sprawdzNoweDane(nick, haslo); err != nil {
		return err
	}
	skrot, err := k.hasla.nowySkrot(ctx, haslo)
	if err != nil {
		return err
	}
	return bladNicku(k.magazyn.DodajKonto(ctx, nick, nickMaly(nick), skrot))
}

// ZalozKontoZZaproszenia dodaje osobę, wpuszcza ją na tablicę z zaproszenia i zwraca identyfikator tablicy oraz klucz
// nowej sesji. Zaproszenie sprawdza najpierw: bez ważnego nikt nie pyta o nicki i nie staje w kolejce.
func (k *Konta) ZalozKontoZZaproszenia(ctx context.Context, zaproszenie, nick, haslo string) (tablica uuid.UUID, sesja string, err error) {
	skrotZaproszenia := skrotKlucza(zaproszenie)
	if err := k.sprawdzZaproszenie(ctx, skrotZaproszenia); err != nil {
		return uuid.UUID{}, "", err
	}
	if err := sprawdzNoweDane(nick, haslo); err != nil {
		return uuid.UUID{}, "", err
	}
	if err := k.zakladanie.zajmij(ctx); err != nil {
		return uuid.UUID{}, "", err
	}
	defer k.zakladanie.zwolnij()
	return k.zalozKontoPoKolei(ctx, skrotZaproszenia, nick, haslo)
}

// zalozKontoPoKolei działa dla jednej osoby naraz. Liczy skrót hasła dopiero wtedy, gdy konto może powstać, i każdy
// policzony skrót zajmuje miejsce w zaproszeniu. Zaproszenie ogranicza więc także liczbę skrótów.
func (k *Konta) zalozKontoPoKolei(ctx context.Context, skrotZaproszenia []byte, nick, haslo string) (tablica uuid.UUID, sesja string, err error) {
	if err := k.sprawdzZaproszenie(ctx, skrotZaproszenia); err != nil { // mogło się zużyć w trakcie czekania
		return uuid.UUID{}, "", err
	}
	if err := k.sprawdzWolnyNick(ctx, nick); err != nil {
		return uuid.UUID{}, "", err
	}
	skrot, err := k.hasla.nowySkrot(ctx, haslo)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	ctx = context.WithoutCancel(ctx) // rozłączenie nie oddaje miejsca, na które policzono już skrót
	konto, tablica, err := k.magazyn.DodajKontoZZaproszenia(ctx, skrotZaproszenia, nick, nickMaly(nick), skrot, time.Now())
	if err != nil {
		return uuid.UUID{}, "", bladNicku(bladZaproszenia(err))
	}
	sesja, err = k.nowaSesja(ctx, konto)
	return tablica, sesja, err
}

func sprawdzNoweDane(nick, haslo string) error {
	if !dozwolonyNick.MatchString(nick) {
		return errZlyNick
	}
	return sprawdzNoweHaslo(haslo)
}

func (k *Konta) sprawdzWolnyNick(ctx context.Context, nick string) error {
	_, err := k.magazyn.ZnajdzKonto(ctx, nickMaly(nick))
	if errors.Is(err, magazyn.ErrBrak) {
		return nil
	}
	if err != nil {
		return err
	}
	return errZajetyNick
}

func bladNicku(err error) error {
	if errors.Is(err, magazyn.ErrNickZajety) {
		return errZajetyNick
	}
	return err
}

// ZmienHaslo ustawia nowe hasło i kończy wszystkie sesje tej osoby.
func (k *Konta) ZmienHaslo(ctx context.Context, nick, haslo string) error {
	if err := sprawdzNoweHaslo(haslo); err != nil {
		return err
	}
	skrot, err := k.hasla.nowySkrot(ctx, haslo)
	if err != nil {
		return err
	}
	err = k.magazyn.ZmienHaslo(ctx, nickMaly(nick), skrot)
	if errors.Is(err, magazyn.ErrBrak) {
		return errBrakKonta
	}
	return err
}

// nickMaly to postać, po której porównujemy nicki: "Ola" i "ola" to ta sama osoba.
func nickMaly(nick string) string {
	return strings.ToLower(nick)
}
