// Ustawienia ze środowiska: jedyne miejsce, w którym serwer i komendy czytają zmienne. Co znaczy każda z nich,
// opisuje UMOWA.md w KredaE2E.

package main

import (
	"fmt"
	"os"
	"strings"
)

type ustawienia struct {
	port         string
	folderDanych string
	folderStrony string
	adresy       []string // własne adresy strony
}

func ustawieniaSerwera() (ustawienia, error) {
	port, err := wymagana("PORT")
	if err != nil {
		return ustawienia{}, err
	}
	folder, err := folderDanych()
	if err != nil {
		return ustawienia{}, err
	}
	folderStrony, err := wymagana("KREDA_STRONA")
	if err != nil {
		return ustawienia{}, err
	}
	return ustawienia{
		port:         port,
		folderDanych: folder,
		folderStrony: folderStrony,
		adresy:       wlasneAdresy(os.Getenv("KREDA_ADRESY"), port),
	}, nil
}

// folderDanych to jedyne ustawienie, którego potrzebują komendy.
func folderDanych() (string, error) {
	return wymagana("KREDA_DANE")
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
