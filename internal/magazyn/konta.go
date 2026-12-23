// Zapis i odczyt kont oraz sesji. Magazyn zna tylko skróty haseł i kluczy sesji.

package magazyn

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	// ErrBrak znaczy, że w bazie nie ma szukanego wpisu.
	ErrBrak = errors.New("nie ma takiego wpisu")
	// ErrNickZajety znaczy, że konto o tym nicku już istnieje.
	ErrNickZajety = errors.New("nick jest zajęty")
)

// Konto to osoba, która może się zalogować.
type Konto struct {
	ID    int64
	Nick  string
	Haslo []byte // skrót bcrypt
}

// Sesja mówi, kto jest zalogowany i kiedy ostatnio się odezwał.
type Sesja struct {
	Konto int64
	Nick  string
	Uzyto time.Time
}

// DodajKonto zapisuje nową osobę. Nick małymi literami rozstrzyga, czy jest już zajęty.
func (m *Magazyn) DodajKonto(ctx context.Context, nick, nickMaly string, haslo []byte) error {
	return wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		_, err := wstawKonto(ctx, tx, nick, nickMaly, haslo)
		return err
	})
}

func wstawKonto(ctx context.Context, tx *sql.Tx, nick, nickMaly string, haslo []byte) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx,
		"INSERT INTO konta (nick, nick_maly, haslo) VALUES (?, ?, ?) ON CONFLICT DO NOTHING RETURNING id",
		nick, nickMaly, haslo).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNickZajety
	}
	return id, err
}

// ZnajdzKonto szuka osoby po nicku zapisanym małymi literami.
func (m *Magazyn) ZnajdzKonto(ctx context.Context, nickMaly string) (Konto, error) {
	var k Konto
	err := m.odczyt.QueryRowContext(ctx, "SELECT id, nick, haslo FROM konta WHERE nick_maly = ?", nickMaly).
		Scan(&k.ID, &k.Nick, &k.Haslo)
	return k, brakZamiastPustego(err)
}

// ZmienHaslo zapisuje nowy skrót hasła i kończy wszystkie sesje tej osoby.
func (m *Magazyn) ZmienHaslo(ctx context.Context, nickMaly string, haslo []byte) error {
	return wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		wynik, err := tx.ExecContext(ctx, "UPDATE konta SET haslo = ? WHERE nick_maly = ?", haslo, nickMaly)
		if err := zmieniono(wynik, err, ErrBrak); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"DELETE FROM sesje WHERE konto = (SELECT id FROM konta WHERE nick_maly = ?)", nickMaly)
		return err
	})
}

// DodajSesje zapisuje sesję tylko wtedy, gdy hasło konta jest nadal tym, które sprawdzono. Bez tego logowanie
// trwające w chwili zmiany hasła zostawiłoby sesję ze starym hasłem.
func (m *Magazyn) DodajSesje(ctx context.Context, skrot []byte, sprawdzone Konto, teraz time.Time) error {
	wynik, err := m.zapis.ExecContext(ctx,
		"INSERT INTO sesje (skrot, konto, uzyto) SELECT ?, id, ? FROM konta WHERE id = ? AND haslo = ?",
		skrot, teraz.Unix(), sprawdzone.ID, sprawdzone.Haslo)
	return zmieniono(wynik, err, ErrBrak)
}

// ZnajdzSesje szuka sesji używanej po podanej chwili.
func (m *Magazyn) ZnajdzSesje(ctx context.Context, skrot []byte, uzytaPo time.Time) (Sesja, error) {
	var s Sesja
	var uzyto int64
	err := m.odczyt.QueryRowContext(ctx,
		"SELECT konta.id, konta.nick, sesje.uzyto FROM sesje JOIN konta ON konta.id = sesje.konto WHERE skrot = ? AND uzyto > ?",
		skrot, uzytaPo.Unix()).Scan(&s.Konto, &s.Nick, &uzyto)
	s.Uzyto = time.Unix(uzyto, 0)
	return s, brakZamiastPustego(err)
}

// OdnotujUzycie przesuwa chwilę ostatniego użycia sesji.
func (m *Magazyn) OdnotujUzycie(ctx context.Context, skrot []byte, teraz time.Time) error {
	_, err := m.zapis.ExecContext(ctx, "UPDATE sesje SET uzyto = ? WHERE skrot = ?", teraz.Unix(), skrot)
	return err
}

// UsunSesje kończy jedną sesję.
func (m *Magazyn) UsunSesje(ctx context.Context, skrot []byte) error {
	_, err := m.zapis.ExecContext(ctx, "DELETE FROM sesje WHERE skrot = ?", skrot)
	return err
}

// UsunStareSesje sprząta sesje nieużywane od podanej chwili.
func (m *Magazyn) UsunStareSesje(ctx context.Context, od time.Time) error {
	_, err := m.zapis.ExecContext(ctx, "DELETE FROM sesje WHERE uzyto <= ?", od.Unix())
	return err
}

// zmieniono zamienia zapis, który nie ruszył żadnego wiersza, w podany błąd.
func zmieniono(wynik sql.Result, err, gdyNic error) error {
	if err != nil {
		return err
	}
	ile, err := wynik.RowsAffected()
	if err == nil && ile == 0 {
		return gdyNic
	}
	return err
}

func brakZamiastPustego(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBrak
	}
	return err
}
