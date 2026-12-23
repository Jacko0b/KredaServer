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

// BladPola mówi osobie zakładającej konto, które pole ma poprawić ("nick" albo "haslo") i dlaczego.
type BladPola struct {
	Pole, Powod string
}

func (b BladPola) Error() string {
	return b.Powod
}

// ZalozKonto dodaje osobę bez zaproszenia. Od razu może się zalogować, ale nie jest na żadnej tablicy.
func (k *Konta) ZalozKonto(ctx context.Context, nick, haslo string) error {
	skrot, err := k.skrotNowegoKonta(ctx, nick, haslo)
	if err != nil {
		return err
	}
	return bladNicku(k.magazyn.DodajKonto(ctx, nick, nickMaly(nick), skrot))
}

// ZalozKontoZZaproszenia dodaje osobę, wpuszcza ją na tablicę z zaproszenia i zwraca identyfikator tablicy oraz klucz
// nowej sesji. Zaproszenie sprawdza najpierw: bez ważnego nikt nie pyta o nicki i nie zajmuje procesora hasłami.
func (k *Konta) ZalozKontoZZaproszenia(ctx context.Context, zaproszenie, nick, haslo string) (tablica uuid.UUID, sesja string, err error) {
	skrotZaproszenia := skrotKlucza(zaproszenie)
	if err := k.magazyn.SprawdzZaproszenie(ctx, skrotZaproszenia, time.Now()); err != nil {
		return uuid.UUID{}, "", bladZaproszenia(err)
	}
	skrot, err := k.skrotNowegoKonta(ctx, nick, haslo)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	konto, tablica, err := k.magazyn.DodajKontoZZaproszenia(ctx, skrotZaproszenia, nick, nickMaly(nick), skrot, time.Now())
	if err != nil {
		return uuid.UUID{}, "", bladNicku(bladZaproszenia(err))
	}
	sesja, err = k.nowaSesja(ctx, konto)
	return tablica, sesja, err
}

func (k *Konta) skrotNowegoKonta(ctx context.Context, nick, haslo string) ([]byte, error) {
	if !dozwolonyNick.MatchString(nick) {
		return nil, errZlyNick
	}
	return k.hasla.nowySkrot(ctx, haslo)
}

func bladNicku(err error) error {
	if errors.Is(err, magazyn.ErrNickZajety) {
		return errZajetyNick
	}
	return err
}

// ZmienHaslo ustawia nowe hasło i kończy wszystkie sesje tej osoby.
func (k *Konta) ZmienHaslo(ctx context.Context, nick, haslo string) error {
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
