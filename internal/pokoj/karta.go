// Karta: jedno połączenie WebSocket. Czyta wiadomości, wysyła to, co czeka w kolejce, i pilnuje, czy druga strona żyje.

package pokoj

import (
	"context"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/coder/websocket"

	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

const (
	coIlePodtrzymanie = 20 * time.Second       // tyle samo jest na odpowiedź
	czasPozegnania    = 500 * time.Millisecond // potem serwer zrywa połączenie bez czekania na odpowiedź
)

type karta struct {
	ctx        context.Context // trwa tak długo jak rozmowa
	przerwij   context.CancelCauseFunc
	polaczenie *websocket.Conn
	pokoj      *pokoj
	osoba      *osoba
	kolejka    *kolejka

	doWczytania   chan struct{} // karta czeka na porcję kawałka
	porcjaWyslana chan struct{}

	// Pola niżej rusza tylko gorutyna pokoju.
	nr               int64
	oglada           map[string]bool // nazwy kawałków, o których zmianach karta ma wiedzieć
	prosby           []prosba
	widok            *protokol.Widok
	kawalkiPodKursor []string
}

func nowaKarta(ctx context.Context, przerwij context.CancelCauseFunc, polaczenie *websocket.Conn, p *pokoj, o *osoba) *karta {
	return &karta{
		ctx:           ctx,
		przerwij:      przerwij,
		polaczenie:    polaczenie,
		pokoj:         p,
		osoba:         o,
		kolejka:       nowaKolejka(),
		doWczytania:   make(chan struct{}, 1),
		porcjaWyslana: make(chan struct{}, 1),
	}
}

// rozmawiaj wraca, gdy połączenie jest zamknięte i nic już dla tej karty nie pracuje.
func (k *karta) rozmawiaj() {
	k.pokoj.zlec(func() { k.pokoj.dodaj(k) })
	defer k.pokoj.zlec(func() { k.pokoj.usun(k) })

	var grupa sync.WaitGroup
	defer grupa.Wait()
	grupa.Go(k.wysylaj)
	grupa.Go(k.wczytuj)
	grupa.Go(k.podtrzymuj)
	grupa.Go(func() {
		<-k.ctx.Done()
		zegnaj(k.ctx, k.polaczenie)
	})
	k.czytaj()
}

// czytaj po końcu rozmowy nadal odbiera, ale już pomija wiadomości: przeglądarka musi odpowiedzieć na pożegnanie.
// Kończy się dopiero z połączeniem, bo przerwanie samego odczytu zerwałoby je bez podania powodu.
func (k *karta) czytaj() {
	for {
		_, dane, err := k.polaczenie.Read(context.WithoutCancel(k.ctx))
		if err != nil {
			k.przerwij(err)
			return
		}
		if k.ctx.Err() != nil {
			continue
		}
		if !k.osoba.tempo.wolno(time.Now()) {
			k.przerwij(errZaCzesto)
			continue
		}
		k.obsluz(dane)
	}
}

func (k *karta) obsluz(dane []byte) {
	wiadomosc, err := protokol.Czytaj(dane)
	if err != nil {
		lista, _ := wiadomosc.(protokol.ListaZmian) // inne wiadomości nie mają identyfikatora
		k.odrzuc(lista.ID, err)
		return
	}
	switch w := wiadomosc.(type) {
	case protokol.ListaZmian:
		k.pokoj.zapisz(k, w)
	case protokol.Kawalki:
		k.pokoj.zlec(func() { k.pokoj.pokazuj(k, w) })
	case protokol.Punkty:
		k.pokoj.zlec(func() { k.pokoj.przekazPunkty(k, w) })
	case protokol.Kursor:
		k.pokoj.zlec(func() { k.pokoj.przekazKursor(k, w) })
	case protokol.Widok:
		k.pokoj.zlec(func() { k.pokoj.przekazWidok(k, w) })
	}
}

func (k *karta) odrzuc(lista uuid.UUID, powod error) {
	k.wyslij(protokol.KodujBlad(lista, powod.Error()))
}

// wyslij ustawia w kolejce wiadomość, której nie wolno pominąć. Przyjmuje wprost wynik funkcji protokol.Koduj….
func (k *karta) wyslij(dane []byte, err error) {
	if err != nil {
		k.zawiedz("kodowanie wiadomości", err)
		return
	}
	k.ustaw(wiadomosc{dane: dane})
}

func (k *karta) ustaw(w wiadomosc) {
	if !k.kolejka.dodaj(w) {
		k.przerwij(errNieOdbiera)
	}
}

// zawiedz rozłącza kartę po błędzie serwera, żeby po powrocie poprosiła o wszystko jeszcze raz.
func (k *karta) zawiedz(co string, err error) {
	if k.ctx.Err() == nil { // po końcu rozmowy przerwane zapytania są zwyczajne
		slog.Error(co, "blad", err)
	}
	k.przerwij(errBladSerwera)
}

func (k *karta) wysylaj() {
	for {
		w, jest := k.kolejka.nastepna(k.ctx)
		if !jest {
			return
		}
		if err := k.polaczenie.Write(k.ctx, websocket.MessageText, w.dane); err != nil {
			k.przerwij(err)
			return
		}
		if w.porcja {
			k.porcjaWyslana <- struct{}{}
		}
	}
}

func (k *karta) podtrzymuj() {
	zegar := time.NewTicker(coIlePodtrzymanie)
	defer zegar.Stop()
	for {
		select {
		case <-k.ctx.Done():
			return
		case <-zegar.C:
			ctx, anuluj := context.WithTimeout(k.ctx, coIlePodtrzymanie)
			err := k.polaczenie.Ping(ctx)
			anuluj()
			if err != nil {
				k.przerwij(errMilczy)
			}
		}
	}
}
