// Folder danych: zakładanie, sprawdzanie praw i blokada na czas otwierania bazy.

package magazyn

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// zajmijFolder tworzy brakujący folder danych i czeka, aż nikt inny nie będzie w nim otwierał bazy.
// Blokada trwa do zamknięcia zwróconego pliku, a po śmierci procesu zwalnia ją system.
func zajmijFolder(sciezka string) (*os.File, error) {
	if err := os.MkdirAll(sciezka, 0o700); err != nil {
		return nil, err
	}
	folder, err := os.Open(sciezka) // #nosec G304 -- ścieżkę podaje ten, kto uruchamia serwer
	if err != nil {
		return nil, err
	}
	if err := sprawdzPrawa(folder); err != nil {
		return nil, errors.Join(err, folder.Close())
	}
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX); err != nil {
		return nil, errors.Join(fmt.Errorf("blokada %s: %w", sciezka, err), folder.Close())
	}
	return folder, nil
}

// sprawdzPrawa odrzuca folder dostępny dla innych użytkowników komputera, bo mogliby czytać z niego bazę.
func sprawdzPrawa(folder *os.File) error {
	opis, err := folder.Stat()
	if err != nil {
		return err
	}
	if prawa := opis.Mode().Perm(); prawa&0o077 != 0 {
		return fmt.Errorf("%s jest dostępny dla innych użytkowników (prawa %o), ustaw 700", folder.Name(), prawa)
	}
	return nil
}
