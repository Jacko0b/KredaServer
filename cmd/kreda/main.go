// Program kreda uruchamia serwer tablicy do wspólnego rysowania.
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
	"strings"
	"syscall"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

// Umowa daje na zakończenie 5 sekund, więc trwające żądania dostają trochę mniej.
const czasNaZamkniecie = 3 * time.Second

func main() {
	if err := uruchom(); err != nil {
		slog.Error("serwer zakończył się błędem", "blad", err)
		os.Exit(1)
	}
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
	zrodla, err := wymagana("DOZWOLONE_ZRODLA")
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

	srv := &http.Server{
		Addr:              net.JoinHostPort("", port),
		Handler:           serwer.Nowy(konta.Nowe(dane), strings.Split(zrodla, ",")),
		ReadHeaderTimeout: 10 * time.Second,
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
