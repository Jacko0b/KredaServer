// Program kreda to cała tablica do wspólnego rysowania: podaje stronę, obsługuje API i trzyma dane.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/obrazy"
	"github.com/KredaWhiteboard/KredaServer/internal/pokoj"
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

// Wspólny termin dla rozmów na żywo i żądań. Umowa daje na zakończenie 5 sekund, a po terminie serwer kończy jeszcze
// transakcję, którą zaczął, i zamyka bazę.
const czasNaZamkniecie = 3 * time.Second

// Limit na przysłanie całego żądania. Po nim serwer przerywa także obsługę, więc musi być dłuższy niż najdłuższe
// czekanie na logowanie.
const czasNaZadanie = time.Minute

// Cel dla pamięci zarządzanej przez Go. Bez niego sterta rośnie do dwukrotności danych, zanim Go ją posprząta. Reszta
// z 60 MB na cały serwer zostaje dla SQLite i dla samego programu.
const celPamieci = 32 << 20

func main() {
	if len(os.Args) > 1 {
		if err := wykonajKomende(); err != nil {
			fmt.Fprintln(os.Stderr, "kreda:", err)
			os.Exit(1)
		}
		return
	}
	// Dziennik serwera: jedna linia JSON na zdarzenie.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	debug.SetMemoryLimit(celPamieci)
	u, err := ustawieniaSerwera()
	if err == nil {
		err = uruchom(u)
	}
	if err != nil {
		slog.Error("serwer zakończył się błędem", "blad", err)
		os.Exit(1)
	}
}

func wykonajKomende() error {
	folder, err := folderDanych()
	if err != nil {
		return err
	}
	wynik, err := komenda(context.Background(), folder, os.Args[1:], os.Stdin)
	if err != nil {
		return err
	}
	fmt.Println(wynik)
	return nil
}

// uruchom prowadzi serwer od otwarcia bazy do zamknięcia po SIGTERM.
func uruchom(u ustawienia) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	dane, err := magazyn.Otworz(ctx, u.folderDanych)
	if err != nil {
		return err
	}
	// Odroczone, więc baza zamyka się ostatnia: rozmowy i żądania do końca mogą z niej korzystać.
	defer zamknijBaze(dane)

	pliki, err := obrazy.Nowe(dane, filepath.Join(u.folderDanych, "obrazy"))
	if err != nil {
		return err
	}
	pokoje := pokoj.Nowe(dane)
	srv, err := nowySerwerHTTP(u, dane, pokoje, pliki)
	if err != nil {
		return err
	}
	if err := przyjmujRuch(ctx, srv, u.port); err != nil {
		return err
	}
	return zakonczRozmowyIZadania(srv, pokoje)
}

func zamknijBaze(dane *magazyn.Magazyn) {
	if err := dane.Zamknij(); err != nil {
		slog.Error("zamykanie bazy", "blad", err)
	}
}

// nowySerwerHTTP składa serwisy w serwer, który jeszcze nie nasłuchuje.
func nowySerwerHTTP(u ustawienia, dane *magazyn.Magazyn, pokoje *pokoj.Pokoje, pliki *obrazy.Obrazy) (*http.Server, error) {
	obsluga, err := serwer.Nowy(konta.Nowe(dane), pokoje, pliki, os.DirFS(u.folderStrony), u.adresy)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Addr:              net.JoinHostPort("", u.port),
		Handler:           obsluga,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       czasNaZadanie,
	}, nil
}

// przyjmujRuch nasłuchuje do sygnału zakończenia z ctx. Błąd znaczy, że nasłuch padł sam.
func przyjmujRuch(ctx context.Context, srv *http.Server, port string) error {
	bladNasluchu := make(chan error, 1)
	go func() { bladNasluchu <- srv.ListenAndServe() }()
	slog.Info("serwer przyjmuje ruch", "port", port)

	select {
	case err := <-bladNasluchu:
		return fmt.Errorf("nasłuch na porcie %s: %w", port, err)
	case <-ctx.Done():
		return nil
	}
}

// zakonczRozmowyIZadania zamyka WebSockety i czeka na trwające żądania. Jedno i drugie idzie naraz, bo ma wspólny
// termin: po kolei to pierwsze mogłoby zużyć cały czas drugiego. Funkcja wraca dopiero po końcu rozmów, także gdy
// żądania trzeba było przerwać, więc wołający może potem bezpiecznie zamknąć bazę.
func zakonczRozmowyIZadania(srv *http.Server, pokoje *pokoj.Pokoje) error {
	slog.Info("serwer kończy pracę")
	ctx, anuluj := context.WithTimeout(context.Background(), czasNaZamkniecie)
	defer anuluj()
	var rozmowy sync.WaitGroup
	rozmowy.Go(func() { pokoje.Zamknij(ctx) }) // Shutdown nie zajmuje się WebSocketami
	defer rozmowy.Wait()
	err := srv.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("przerywam niedokończone żądania")
		return srv.Close()
	}
	return err
}
