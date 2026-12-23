// Połączenie z Postgresem i migracje, które serwer wykonuje przy każdym starcie.

package serwer

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migracje/*.sql
var plikiMigracji embed.FS

// Dowolna stała liczba, wspólna dla wszystkich kopii serwera.
const blokadaMigracji = 5_733_201

// OtworzBaze łączy się z Postgresem i wykonuje brakujące migracje.
func OtworzBaze(ctx context.Context, adres string) (*pgxpool.Pool, error) {
	pula, err := pgxpool.New(ctx, adres)
	if err != nil {
		return nil, fmt.Errorf("adres bazy: %w", err)
	}
	if err := migruj(ctx, pula); err != nil {
		pula.Close()
		return nil, fmt.Errorf("migracje: %w", err)
	}
	return pula, nil
}

// migruj wykonuje w jednej transakcji pliki, których baza jeszcze nie zna, w kolejności nazw.
// Blokada sprawia, że serwery startujące naraz robią to po kolei.
func migruj(ctx context.Context, pula *pgxpool.Pool) error {
	pliki, err := fs.Glob(plikiMigracji, "migracje/*.sql")
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pula, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", blokadaMigracji); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS migracje (plik TEXT PRIMARY KEY)"); err != nil {
			return err
		}
		for _, plik := range pliki {
			wynik, err := tx.Exec(ctx, "INSERT INTO migracje (plik) VALUES ($1) ON CONFLICT DO NOTHING", plik)
			if err != nil {
				return err
			}
			if wynik.RowsAffected() == 0 {
				continue
			}
			sql, err := plikiMigracji.ReadFile(plik)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", plik, err)
			}
		}
		return nil
	})
}
