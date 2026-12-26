// Tablice i przepustki na nie. Przepustka to dowód, że konta sprawdziły prawa tej osoby do tej tablicy.

package konta

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

const maksZnakowNazwy = 60 // nazwy tablicy, liczonych jako znaki Unicode, a nie bajty

var (
	// ErrBrakTablicy znaczy, że tablicy nie ma albo ta osoba nie jest jej członkiem. Celowo nie wiadomo co z tych dwóch.
	ErrBrakTablicy = errors.New("nie ma takiej tablicy")
	// ErrPustaPrzepustka znaczy, że ktoś pominął sprawdzenie praw.
	ErrPustaPrzepustka = errors.New("pusta przepustka")
	// ErrTylkoWlasciciel znaczy, że członek tablicy nie ma prawa do tej czynności.
	ErrTylkoWlasciciel = errors.New("to może zrobić tylko właściciel tablicy")
)

// Przepustka mówi, kto, na której tablicy i co może. Wydaje ją tylko WydajPrzepustke.
type Przepustka struct {
	osoba   Osoba
	tablica uuid.UUID
	rola    magazyn.Rola
}

// Pusta mówi, że nikt nie sprawdził praw. Każda wydana przepustka ma rolę, więc bez niej to tylko Przepustka{}.
func (p Przepustka) Pusta() bool {
	return p.rola == ""
}

// Tablica zwraca identyfikator tablicy, na którą wpuszcza przepustka.
func (p Przepustka) Tablica() uuid.UUID {
	return p.tablica
}

// Konto zwraca numer konta osoby.
func (p Przepustka) Konto() int64 {
	return p.osoba.id
}

// Nick zwraca nazwę osoby widoczną dla innych.
func (p Przepustka) Nick() string {
	return p.osoba.nick
}

// Wlasciciel mówi, czy tablica należy do tej osoby.
func (p Przepustka) Wlasciciel() bool {
	return p.rola == magazyn.Wlasciciel
}

func (p Przepustka) wymagajWlasciciela() error {
	if p.Pusta() {
		return ErrPustaPrzepustka
	}
	if !p.Wlasciciel() {
		return ErrTylkoWlasciciel
	}
	return nil
}

// WydajPrzepustke sprawdza, czy osoba jest członkiem tablicy.
func (k *Konta) WydajPrzepustke(ctx context.Context, osoba Osoba, tablica uuid.UUID) (Przepustka, error) {
	rola, err := k.magazyn.RolaNaTablicy(ctx, tablica, osoba.id)
	if errors.Is(err, magazyn.ErrBrak) {
		return Przepustka{}, ErrBrakTablicy
	}
	if err != nil {
		return Przepustka{}, err
	}
	return Przepustka{osoba: osoba, tablica: tablica, rola: rola}, nil
}

// UtworzTablice zapisuje nową tablicę, której właścicielem jest ta osoba.
func (k *Konta) UtworzTablice(ctx context.Context, osoba Osoba) (uuid.UUID, error) {
	id := uuid.NewV4()
	return id, k.magazyn.DodajTablice(ctx, id, osoba.id)
}

// MojeTablice zwraca tablice tej osoby od ostatnio przez nią używanej.
func (k *Konta) MojeTablice(ctx context.Context, osoba Osoba) ([]magazyn.Tablica, error) {
	return k.magazyn.TabliceOsoby(ctx, osoba.id)
}

// ZmienNazwe nadaje tablicy nową nazwę i zwraca ją w zapisanej postaci, bez spacji z brzegów. Może to każdy członek.
// Nazwę do poprawienia opisuje BladPola. Prawo rozstrzyga się w chwili zapisu, bo treść żądania mogła przyjść długo
// po wydaniu przepustki. Kto je w tym czasie stracił, dostaje ErrBrakSesji albo ErrBrakTablicy.
func (k *Konta) ZmienNazwe(ctx context.Context, p Przepustka, nazwa string) (string, error) {
	if p.Pusta() {
		return "", ErrPustaPrzepustka
	}
	nazwa = strings.TrimSpace(nazwa)
	if err := sprawdzNazwe(nazwa); err != nil {
		return "", err
	}
	err := k.magazyn.ZmienNazwe(ctx, p.tablica, nazwa, p.osoba.sesja, time.Now().Add(-waznoscSesji))
	if errors.Is(err, magazyn.ErrBrak) {
		return "", k.czegoBrak(ctx, p)
	}
	return nazwa, err
}

// czegoBrak mówi, dlaczego zapis odrzucił przepustkę: skończyła się sesja czy członkostwo.
func (k *Konta) czegoBrak(ctx context.Context, p Przepustka) error {
	if _, err := k.waznaSesja(ctx, p.osoba.sesja); err != nil {
		return err
	}
	return ErrBrakTablicy
}

func sprawdzNazwe(nazwa string) error {
	znaki := utf8.RuneCountInString(nazwa)
	switch {
	case strings.ContainsFunc(nazwa, unicode.IsControl):
		return BladPola{"nazwa", "Nazwa zawiera niedozwolone znaki."}
	case !strings.ContainsFunc(nazwa, widoczny):
		return BladPola{"nazwa", "Wpisz nazwę tablicy."}
	case znaki > maksZnakowNazwy:
		return BladPola{"nazwa", fmt.Sprintf("Nazwa może mieć najwyżej %d znaków. Ta ma %d.", maksZnakowNazwy, znaki)}
	}
	return nil
}

// widoczny mówi, czy znak zostawia ślad na ekranie. Niektóre litery Unicode, np. wypełniacze hangul, nie zostawiają.
func widoczny(znak rune) bool {
	return unicode.IsGraphic(znak) && !unicode.IsSpace(znak) && !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, znak)
}

// NazwaIRola opisuje tablicę, na którą jest przepustka.
func (k *Konta) NazwaIRola(ctx context.Context, p Przepustka) (nazwa, rola string, err error) {
	if p.Pusta() {
		return "", "", ErrPustaPrzepustka
	}
	nazwa, err = k.magazyn.NazwaTablicy(ctx, p.tablica)
	return nazwa, string(p.rola), err
}
