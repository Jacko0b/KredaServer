// Komendy właściciela serwera: założenie konta i zmiana hasła. Działają na folderze danych, także gdy serwer pracuje.

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

var errUzycie = errors.New("użycie: kreda (serwer), kreda konto NICK albo kreda haslo NICK (hasło w pierwszej linii wejścia)")

// komenda wykonuje polecenie z argumentów i zwraca zdanie o tym, co zrobiła.
func komenda(ctx context.Context, folder string, argumenty []string, wejscie io.Reader) (wynik string, err error) {
	if len(argumenty) != 2 {
		return "", errUzycie
	}
	polecenie, nick := argumenty[0], argumenty[1]
	if polecenie != "konto" && polecenie != "haslo" {
		return "", errUzycie
	}
	haslo, err := pierwszaLinia(wejscie)
	if err != nil {
		return "", fmt.Errorf("odczyt hasła: %w", err)
	}

	dane, err := magazyn.Otworz(ctx, folder)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, dane.Zamknij()) }()
	k := konta.Nowe(dane)
	if polecenie == "konto" {
		return "Konto jest gotowe.", k.ZalozKonto(ctx, nick, haslo)
	}
	return "Hasło jest zmienione, a wszystkie sesje zakończone.", k.ZmienHaslo(ctx, nick, haslo)
}

func pierwszaLinia(wejscie io.Reader) (string, error) {
	linia, err := bufio.NewReader(wejscie).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(linia, "\r\n"), nil
}
