// Powody, dla których serwer zamyka połączenie. Kody i to, co ma po nich zrobić przeglądarka, opisuje PROTOKOL.md.

package pokoj

import (
	"context"
	"errors"
	"time"

	"github.com/coder/websocket"
)

// rozlaczenie jest przyczyną końca kontekstu karty.
type rozlaczenie struct {
	kod  websocket.StatusCode
	opis string // najwyżej 123 bajty
}

func (r rozlaczenie) Error() string {
	return r.opis
}

var (
	errSerwerKonczy = rozlaczenie{websocket.StatusGoingAway, "serwer kończy pracę"}
	errBrakPrawa    = rozlaczenie{websocket.StatusPolicyViolation, "brak dostępu do tablicy"}
	errZaCzesto     = rozlaczenie{websocket.StatusPolicyViolation, "za dużo wiadomości"}
	errBladSerwera  = rozlaczenie{websocket.StatusInternalError, "błąd serwera"}
	errNieOdbiera   = rozlaczenie{websocket.StatusTryAgainLater, "za wolne odbieranie"}
	errZaDuzoKart   = rozlaczenie{websocket.StatusTryAgainLater, "za dużo otwartych kart"}
	errMilczy       = rozlaczenie{websocket.StatusTryAgainLater, "brak odpowiedzi na sprawdzenie połączenia"}
)

// zegnaj zamyka połączenie z kodem, który wynika z przyczyny końca ctx. Gdy połączenie zerwała przeglądarka, kod i tak
// do niej nie dotrze. Po czasPozegnania zrywa połączenie, co kończy też zablokowane na nim odczyty i zapisy.
func zegnaj(ctx context.Context, polaczenie Polaczenie) {
	zerwanie := time.AfterFunc(czasPozegnania, func() { _ = polaczenie.siec.Close() })
	defer zerwanie.Stop() // inaczej trzymałoby w pamięci połączenie, które jest już zamknięte
	powod := powodKonca(context.Cause(ctx))
	_ = polaczenie.Close(powod.kod, powod.opis) // połączenie jest zamknięte także po błędzie
}

// powodKonca rozróżnia też końce z pakietu konta: utrata prawa ma przyczynę context.Canceled, a błąd bazy każdą inną.
func powodKonca(przyczyna error) rozlaczenie {
	if powod, znany := errors.AsType[rozlaczenie](przyczyna); znany {
		return powod
	}
	if errors.Is(przyczyna, context.Canceled) {
		return errBrakPrawa
	}
	return errBladSerwera
}
