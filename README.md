# KredaServer

Serwer Kredy, tablicy do wspólnego rysowania. Go, biblioteka standardowa i Postgres.
Rozmowę z klientem opisuje [PROTOKOL.md](PROTOKOL.md), a budowę serwera [serwer.md](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/serwer.md).

## Uruchomienie

Potrzebne są Go 1.27 i Postgres.

```bash
export PORT=5000
export DATABASE_URL='postgres://uzytkownik:haslo@localhost:5432/kreda?sslmode=disable'
export DOZWOLONE_ZRODLA=http://localhost:8080
go run ./cmd/kreda
```

| Zmienna | Znaczenie |
|---|---|
| `PORT` | port HTTP |
| `DATABASE_URL` | adres Postgresa, baza musi istnieć |
| `DOZWOLONE_ZRODLA` | adresy klienta dla CORS, rozdzielone przecinkami |

Wszystkie są wymagane. Serwer przy starcie sam wykonuje migracje. Gdy działa, `GET /zdrowie` zwraca 200.

W kontenerze:

```bash
docker build -t kreda-server .
docker run --rm -p 5000:5000 -e PORT=5000 -e DATABASE_URL -e DOZWOLONE_ZRODLA kreda-server
```

W kontenerze `localhost` oznacza sam kontener, więc `DATABASE_URL` musi wskazywać bazę widoczną z jego sieci.

## Praca nad kodem

```bash
go test ./...        # potrzebuje DATABASE_URL, każdy test ma własny schemat i usuwa go po sobie
golangci-lint run
```

Migracje to pliki `internal/serwer/migracje/NNNN_opis.sql`, wykonywane raz, w kolejności nazw.
Pliku, który trafił na `rozwoj`, już się nie zmienia: poprawka to nowy plik.
