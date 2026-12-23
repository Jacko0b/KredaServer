// Test tabeli adresów. Same prawa sprawdza na całej aplikacji cmd/kreda/dostep_test.go.

package serwer

import (
	"net/http"
	"testing"
)

func TestAdresBezPrawaNieDajeSieZarejestrowac(t *testing.T) {
	if _, err := zarejestruj([]adres{{"GET /otwarty", kazdy(http.NotFound)}, {wzorzec: "GET /zapomniany"}}); err == nil {
		t.Error("adres bez prawa został przyjęty")
	}
}
