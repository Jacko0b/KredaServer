// Tablice i przepustki na nie. Przepustka to dowód, że konta sprawdziły prawa tej osoby do tej tablicy.

package konta

import (
	"context"
	"errors"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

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

// MojeTablice zwraca tablice tej osoby od najnowszej.
func (k *Konta) MojeTablice(ctx context.Context, osoba Osoba) ([]magazyn.Tablica, error) {
	return k.magazyn.TabliceOsoby(ctx, osoba.id)
}

// NazwaIRola opisuje tablicę, na którą jest przepustka.
func (k *Konta) NazwaIRola(ctx context.Context, p Przepustka) (nazwa, rola string, err error) {
	if p.Pusta() {
		return "", "", ErrPustaPrzepustka
	}
	nazwa, err = k.magazyn.NazwaTablicy(ctx, p.tablica)
	return nazwa, string(p.rola), err
}
