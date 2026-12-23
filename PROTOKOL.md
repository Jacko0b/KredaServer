# Protokół klient–serwer

Na razie serwer ma tylko HTTP. Rozmowy przez WebSocket (rysowanie na żywo) jeszcze nie obsługuje.

| Żądanie | Odpowiedź |
|---|---|
| `GET /zdrowie` | 200, gdy serwer przyjmuje ruch i ma połączenie z bazą, w przeciwnym razie 503 |
| `POST /api/tablice` | 200 i UUID nowej tablicy jako tekst JSON, np. `"6f1c…"`. Treść żądania jest pomijana. |
| `GET /api/tablice/{id}` | 200 i UUID tablicy jako tekst JSON, 404, gdy jej nie ma, 400, gdy `id` nie jest UUID-em |
| `GET /api/…`, każdy inny adres | 404 |
| `GET` każdego innego adresu | plik strony. Gdy go nie ma: `index.html` dla adresu bez kropki w ostatniej części, a 404 dla adresu z kropką. |

Identyfikator to UUID z kreskami (36 znaków), wielkość liter nie ma znaczenia.
Błędy mają treść `text/plain` po polsku, a błąd po stronie serwera to 500. Wyjątkiem są odpowiedzi 404 i 405 na nieznany
adres lub metodę: ich treść pochodzi z biblioteki Go.

## Strona

- Pliki z `assets/` mają skrót treści w nazwie, więc przeglądarka trzyma je rok. O pozostałe, także `index.html`, pyta za
  każdym razem i dostaje 304, gdy się nie zmieniły.
- Przeglądarka, która przyjmuje gzip, dostaje pliki skompresowane.

## Ochrona

- Żądanie inne niż `GET`, `HEAD` i `OPTIONS` musi mieć nagłówek `Origin` z jednym z własnych adresów Kredy (`KREDA_ADRESY`).
  Z innym albo bez niego dostaje 403 i nie jest wykonywane. Przeglądarka wysyła ten nagłówek sama.
- Strona i API mają jeden adres, więc serwer nie wysyła nagłówków CORS.
- Każda odpowiedź ma `Content-Security-Policy` tylko z własnym źródłem i bez ramek, `X-Content-Type-Options: nosniff`
  i `Referrer-Policy: no-referrer`.
