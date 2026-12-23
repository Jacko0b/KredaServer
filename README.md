# KredaServer

Serwer Kredy, tablicy do wspólnego rysowania. Go, biblioteka standardowa i SQLite.
Rozmowę z klientem opisuje [PROTOKOL.md](PROTOKOL.md), a budowę serwera [serwer.md](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/serwer.md).

## Uruchomienie

Potrzebne są Go 1.27 i kompilator C, na przykład `gcc`, bo SQLite jest napisany w C.

```bash
export PORT=5000
export KREDA_DANE="$HOME/kreda-dane"
export DOZWOLONE_ZRODLA=http://localhost:8080
go run ./cmd/kreda
```

| Zmienna | Znaczenie |
|---|---|
| `PORT` | port HTTP |
| `KREDA_DANE` | folder danych, serwer sam go tworzy. Istniejący musi mieć prawa 700. |
| `DOZWOLONE_ZRODLA` | adresy klienta dla CORS, rozdzielone przecinkami |

Wszystkie są wymagane. Serwer przy starcie sam wykonuje migracje. Gdy działa, `GET /zdrowie` zwraca 200.

`sh buduj.sh PLIK` buduje serwer jako jeden statyczny plik. Tego samego skryptu używają Dockerfile i bramka.

W kontenerze:

```bash
docker build -t kreda-server .
docker run --rm -p 127.0.0.1:5000:5000 -v kreda-dane:/home/nonroot \
  -e PORT=5000 -e KREDA_DANE=/home/nonroot/dane -e DOZWOLONE_ZRODLA kreda-server
```

Dane zostają w woluminie `kreda-dane`.

## Praca nad kodem

```bash
go test ./...        # każdy test bazy ma własny folder tymczasowy
golangci-lint run
```

Migracje to pliki `internal/magazyn/migracje/NNNN_opis.sql`, wykonywane raz, w kolejności nazw.
Pliku, który trafił na `rozwoj`, już się nie zmienia: poprawka to nowy plik.
