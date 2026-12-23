// Zakładanie konta i zmiana hasła. Prawa do tego sprawdza ten, kto woła: komenda właściciela serwera.

package konta

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

var (
	dozwolonyNick = regexp.MustCompile(`^[\p{L}\p{Nd}._-]{1,30}$`)

	errZlyNick   = errors.New("nick to od 1 do 30 liter, cyfr, kropek, podkreśleń i myślników")
	errBrakKonta = errors.New("nie ma konta o tym nicku")
)

// ZalozKonto dodaje osobę, która od razu może się zalogować.
func (k *Konta) ZalozKonto(ctx context.Context, nick, haslo string) error {
	if !dozwolonyNick.MatchString(nick) {
		return errZlyNick
	}
	skrot, err := k.hasla.nowySkrot(ctx, haslo)
	if err != nil {
		return err
	}
	return k.magazyn.DodajKonto(ctx, nick, nickMaly(nick), skrot)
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
