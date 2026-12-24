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
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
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
	if err := uruchom(); err != nil {
		slog.Error("serwer zakończył się błędem", "blad", err)
		os.Exit(1)
	}
}

func wykonajKomende() error {
	folderDanych, err := wymagana("KREDA_DANE")
	if err != nil {
		return err
	}
	wynik, err := komenda(context.Background(), folderDanych, os.Args[1:], os.Stdin)
	if err != nil {
		return err
	}
	fmt.Println(wynik)
	return nil
}

func uruchom() error {
	port, err := wymagana("PORT")
	if err != nil {
		return err
	}
	folderDanych, err := wymagana("KREDA_DANE")
	if err != nil {
		return err
	}
	folderStrony, err := wymagana("KREDA_STRONA")
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	dane, err := magazyn.Otworz(ctx, folderDanych)
	if err != nil {
		return err
	}
	defer func() {
		if err := dane.Zamknij(); err != nil {
			slog.Error("zamykanie bazy", "blad", err)
		}
	}()

	pokoje := pokoj.Nowe(dane)
	adresy := wlasneAdresy(os.Getenv("KREDA_ADRESY"), port)
	obsluga, err := serwer.Nowy(konta.Nowe(dane), pokoje, os.DirFS(folderStrony), adresy)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              net.JoinHostPort("", port),
		Handler:           obsluga,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       czasNaZadanie,
	}
	bladNasluchu := make(chan error, 1)
	go func() { bladNasluchu <- srv.ListenAndServe() }()
	slog.Info("serwer przyjmuje ruch", "port", port)

	select {
	case err := <-bladNasluchu:
		return fmt.Errorf("nasłuch na porcie %s: %w", port, err)
	case <-ctx.Done():
	}

	slog.Info("serwer kończy pracę")
	ctxZamkniecia, anuluj := context.WithTimeout(context.Background(), czasNaZamkniecie)
	defer anuluj()
	var rozmowy sync.WaitGroup
	rozmowy.Go(func() { pokoje.Zamknij(ctxZamkniecia) }) // Shutdown nie zajmuje się WebSocketami
	defer rozmowy.Wait()
	err = srv.Shutdown(ctxZamkniecia)
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("przerywam niedokończone żądania")
		return srv.Close()
	}
	return err
}

func wymagana(nazwa string) (string, error) {
	wartosc := os.Getenv(nazwa)
	if wartosc == "" {
		return "", fmt.Errorf("brak zmiennej środowiska %s", nazwa)
	}
	return wartosc, nil
}

// wlasneAdresy czyta listę adresów strony po przecinku. Pusta znaczy, że strona jest tylko na tym komputerze.
func wlasneAdresy(lista, port string) []string {
	if lista == "" {
		return []string{"http://localhost:" + port}
	}
	var adresy []string
	for adres := range strings.SplitSeq(lista, ",") {
		// Przeglądarka podaje swój adres bez ukośnika na końcu. Pusty wpis pasowałby do żądania bez adresu.
		if adres = strings.TrimRight(strings.TrimSpace(adres), "/"); adres != "" {
			adresy = append(adresy, adres)
		}
	}
	return adresy
}
