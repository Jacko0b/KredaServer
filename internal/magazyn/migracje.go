// Migracje bazy: pliki SQL wbudowane w program, każdy wykonywany raz.

package magazyn

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
)

//go:embed migracje/*.sql
var plikiMigracji embed.FS

// migruj wykonuje w jednej transakcji pliki, których baza jeszcze nie zna, w kolejności nazw.
func migruj(ctx context.Context, baza *sql.DB) error {
	pliki, err := fs.Glob(plikiMigracji, "migracje/*.sql")
	if err != nil {
		return err
	}
	tx, err := baza.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // po udanym Commit nic nie robi

	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS migracje (plik TEXT PRIMARY KEY) STRICT"); err != nil {
		return err
	}
	for _, plik := range pliki {
		if err := wykonajRaz(ctx, tx, plik); err != nil {
			return fmt.Errorf("%s: %w", plik, err)
		}
	}
	return tx.Commit()
}

func wykonajRaz(ctx context.Context, tx *sql.Tx, plik string) error {
	wynik, err := tx.ExecContext(ctx, "INSERT INTO migracje (plik) VALUES (?) ON CONFLICT DO NOTHING", plik)
	if err != nil {
		return err
	}
	nowe, err := wynik.RowsAffected()
	if err != nil || nowe == 0 {
		return err
	}
	tresc, err := plikiMigracji.ReadFile(plik)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, string(tresc))
	return err
}
