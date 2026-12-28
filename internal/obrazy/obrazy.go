// Package obrazy przyjmuje i oddaje pliki obrazów. Plik leży w swoim folderze pod nazwą równą skrótowi treści, więc ten
// sam obraz z wielu tablic zajmuje miejsce raz. O tym, na której tablicy jest, mówi wpis w bazie.
package obrazy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

const (
	maksRozmiar = 10 << 20 // bajtów jednego pliku
	maksRazem   = 5 << 30  // bajtów wszystkich plików

	dlugoscSkrotu = 2 * sha256.Size // zapisanego szesnastkowo

	// Plik, który dopiero przychodzi, ma ten przedrostek w nazwie, więc nie da się go wziąć za gotowy.
	przedrostekWysylanych = "wysylany-"
)

// Powody, dla których serwer nie przyjmuje albo nie oddaje obrazu.
var (
	ErrBrakObrazu      = errors.New("nie ma takiego obrazu")
	ErrZlyOryginal     = errors.New("to nie jest skrót oryginału")
	ErrInnySkrot       = errors.New("skrót nie zgadza się z treścią")
	ErrZaDuzy          = errors.New("za duży plik")
	ErrZaDuzoPikseli   = errors.New("za dużo pikseli")
	ErrNieObraz        = errors.New("to nie jest obraz w przyjmowanym formacie")
	ErrZGPS            = errors.New("plik mówi, gdzie zrobiono zdjęcie")
	ErrZaDuzoNaraz     = errors.New("za dużo obrazów wysyłanych naraz")
	ErrBrakMiejsca     = errors.New("nie ma miejsca na następne obrazy")
	ErrNiedokonczony   = errors.New("treść nie dotarła w całości")
	errPustaPrzepustka = errors.New("pusta przepustka")
)

// Obrazy to pliki w jednym folderze i wpisy o nich w magazynie.
type Obrazy struct {
	magazyn *magazyn.Magazyn
	folder  *os.Root // nie wypuszcza poza folder, niezależnie od nazwy pliku
	miejsce miejsce
	gotowe  sync.Mutex // plik i jego wpis zmieniają się razem
}

// Nowe otwiera folder obrazów, a gdy go nie ma, zakłada go. Kasuje pliki, których wysyłanie przerwał koniec programu.
func Nowe(m *magazyn.Magazyn, sciezka string) (*Obrazy, error) {
	if err := os.MkdirAll(sciezka, 0o700); err != nil {
		return nil, fmt.Errorf("folder obrazów: %w", err)
	}
	folder, err := os.OpenRoot(sciezka)
	if err != nil {
		return nil, fmt.Errorf("folder obrazów: %w", err)
	}
	przerwane, err := fs.Glob(folder.FS(), przedrostekWysylanych+"*")
	if err != nil {
		return nil, err
	}
	for _, nazwa := range przerwane {
		if err := folder.Remove(nazwa); err != nil {
			return nil, fmt.Errorf("sprzątanie obrazów: %w", err)
		}
	}
	return &Obrazy{magazyn: m, folder: folder, miejsce: miejsce{limit: maksRazem, wysylane: map[int64]int{}}}, nil
}

// Otworz zwraca plik i jego typ albo ErrBrakObrazu, gdy obrazu nie ma na tablicy z przepustki. Plik zamyka wołający.
func (o *Obrazy) Otworz(ctx context.Context, p konta.Przepustka, skrot string) (*os.File, string, error) {
	if p.Pusta() {
		return nil, "", errPustaPrzepustka
	}
	typ, err := o.magazyn.TypPliku(ctx, p.Tablica(), skrot)
	if errors.Is(err, magazyn.ErrBrak) {
		return nil, "", ErrBrakObrazu
	}
	if err != nil {
		return nil, "", err
	}
	plik, err := o.folder.Open(skrot)
	return plik, typ, err
}

// Uzyj dodaje na tablicę z przepustki obraz, do którego osoba ma już dostęp na którejś ze swoich tablic, i zwraca jego skrót.
// Może to być plik o innym skrócie niż podany, jeśli ta osoba sama powiązała go wcześniej z tym samym oryginałem. Pusty
// oryginał znaczy, że nie ma czego wiązać. ErrBrakObrazu nie mówi, czy plik jest na cudzej tablicy.
func (o *Obrazy) Uzyj(ctx context.Context, p konta.Przepustka, skrot, oryginal string) (string, error) {
	if p.Pusta() {
		return "", errPustaPrzepustka
	}
	if _, err := hex.DecodeString(oryginal); err != nil || oryginal != "" && len(oryginal) != dlugoscSkrotu {
		return "", ErrZlyOryginal
	}
	uzyty, err := o.magazyn.UzyjPliku(ctx, p.Tablica(), p.Konto(), skrot, oryginal)
	if errors.Is(err, magazyn.ErrBrak) {
		return "", ErrBrakObrazu
	}
	return uzyty, err
}

// Przyjmij odbiera obraz i dodaje go na tablicę z przepustki. Rozmiar to zapowiedziana liczba bajtów albo -1, gdy nadawca
// jej nie podał. Koniec ctx w trakcie odbierania znaczy, że osoba straciła prawo, więc obraz nie zostanie dodany.
func (o *Obrazy) Przyjmij(ctx context.Context, p konta.Przepustka, skrot string, tresc io.Reader, rozmiar int64) error {
	switch {
	case p.Pusta():
		return errPustaPrzepustka
	case len(skrot) != dlugoscSkrotu: // taki nie będzie pasował do żadnej treści
		return ErrInnySkrot
	case rozmiar > maksRozmiar:
		return ErrZaDuzy
	case rozmiar < 0:
		rozmiar = maksRozmiar
	}
	if err := o.zajmijMiejsce(ctx, p.Konto(), rozmiar); err != nil {
		return err
	}
	defer o.miejsce.zwolnij(p.Konto(), rozmiar)

	nazwa := przedrostekWysylanych + uuid.NewV4().String()
	plik, err := o.folder.OpenFile(nazwa, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = plik.Close()
		_ = o.folder.Remove(nazwa) // gotowy plik ma już inną nazwę
	}()
	bajty, err := odbierz(plik, tresc, skrot, rozmiar)
	if err != nil {
		return err
	}
	typ, err := sprawdzObraz(plik)
	if err != nil {
		return err
	}
	if err := plik.Sync(); err != nil {
		return err
	}
	return o.dodaj(ctx, nazwa, p.Tablica(), magazyn.Plik{Skrot: skrot, Typ: typ, Bajty: bajty})
}

// odbierz przepisuje treść do pliku, licząc po drodze jej skrót.
func odbierz(plik io.Writer, tresc io.Reader, skrot string, najwyzej int64) (int64, error) {
	liczony := sha256.New()
	bajty, err := io.Copy(io.MultiWriter(plik, liczony), io.LimitReader(nadawca{tresc}, najwyzej+1))
	switch {
	case err != nil:
		return 0, err
	case bajty > najwyzej:
		return 0, ErrZaDuzy
	case hex.EncodeToString(liczony.Sum(nil)) != skrot:
		return 0, ErrInnySkrot
	}
	return bajty, nil
}

// nadawca oznacza swoje błędy, bo io.Copy zwraca tak samo błąd odbierania i błąd zapisu na dysk.
type nadawca struct{ tresc io.Reader }

func (n nadawca) Read(bufor []byte) (int, error) {
	ile, err := n.tresc.Read(bufor)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", ErrNiedokonczony, err)
	}
	return ile, err
}

// dodaj nadaje plikowi ostateczną nazwę, a dopiero potem zapisuje wpis, więc wpis zawsze ma swój plik.
func (o *Obrazy) dodaj(ctx context.Context, nazwa string, tablica uuid.UUID, p magazyn.Plik) error {
	o.gotowe.Lock()
	defer o.gotowe.Unlock()
	if err := o.folder.Rename(nazwa, p.Skrot); err != nil { // zastępuje najwyżej ten sam obraz
		return err
	}
	err := o.utrwalNazwy()
	if err == nil {
		err = o.magazyn.DodajPlik(ctx, tablica, p)
	}
	if err != nil {
		return errors.Join(err, o.usunNiepotrzebny(p.Skrot))
	}
	return nil
}

// utrwalNazwy zapisuje na dysk sam folder. Bez tego po awarii zasilania wpis mógłby nie mieć pliku.
func (o *Obrazy) utrwalNazwy() error {
	folder, err := o.folder.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

// usunNiepotrzebny kasuje plik, którego nie ma na żadnej tablicy. Nie zależy od kontekstu wysyłania, bo właśnie jego
// koniec mógł przerwać zapis.
func (o *Obrazy) usunNiepotrzebny(skrot string) error {
	potrzebny, err := o.magazyn.PlikPotrzebny(context.Background(), skrot)
	if err != nil || potrzebny {
		return err
	}
	return o.folder.Remove(skrot)
}
