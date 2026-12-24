// Powody, dla których serwer zamyka połączenie. Kody i to, co ma po nich zrobić przeglądarka, opisuje PROTOKOL.md.

package pokoj

import (
	"context"
	"errors"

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

// zegnaj zamyka połączenie z kodem, który wynika z przyczyny końca ctx. Kontekst z pakietu konta kończy się bez podania
// przyczyny i oznacza utratę prawa. Gdy połączenie zerwała przeglądarka, kod i tak do niej nie dotrze.
func zegnaj(ctx context.Context, polaczenie *websocket.Conn) {
	powod, znany := errors.AsType[rozlaczenie](context.Cause(ctx))
	if !znany {
		powod = errBrakPrawa
	}
	_ = polaczenie.Close(powod.kod, powod.opis) // połączenie jest zamknięte także po błędzie
}
