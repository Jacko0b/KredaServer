# KredaServer

Serwer Kredy, tablicy do wspólnego rysowania. Go, biblioteka standardowa i SQLite. Pod jednym adresem podaje stronę
i API. Rozmowę z klientem opisuje [PROTOKOL.md](PROTOKOL.md), a budowę serwera [serwer.md](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/serwer.md).

## Uruchomienie

Potrzebne są Go 1.27 i kompilator C, na przykład `gcc`, bo SQLite jest napisany w C. Strona to folder `dist/`, który
w [KredaClient](https://github.com/Jacko0b/KredaClient/blob/rozwoj/README.md) tworzy `npm run build`.

```bash
export PORT=5000
export KREDA_DANE="$HOME/kreda-dane"
export KREDA_STRONA=../KredaClient/dist
go run ./cmd/kreda      # http://localhost:5000
```

Pierwsze konto zakłada osobna komenda, a zapomniane hasło zmienia `haslo` zamiast `konto`. Serwer może w tym czasie działać:

```bash
read -rs HASLO && echo "$HASLO" | go run ./cmd/kreda konto ola   # hasło wpisz i zatwierdź Enterem, nie będzie go widać
```

Do pracy z `npm run dev` dodaj `export KREDA_ADRESY=http://localhost:8080`.
Znaczenie zmiennych opisuje [UMOWA.md](https://github.com/Jacko0b/KredaE2E/blob/rozwoj/UMOWA.md).

`sh buduj.sh PLIK` buduje serwer jako jeden statyczny plik. Całą Kredę w kontenerze uruchamia
[KredaEnvironment](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/uruchamianie.md).

## Praca nad kodem

```bash
go test ./...        # każdy test bazy ma własny folder tymczasowy
golangci-lint run
```

Migracje to pliki `internal/magazyn/migracje/NNNN_opis.sql`, wykonywane raz, w kolejności nazw.
Pliku, który trafił na `rozwoj`, już się nie zmienia: poprawka to nowy plik.
