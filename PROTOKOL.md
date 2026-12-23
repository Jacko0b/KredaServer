# Protokół klient–serwer

Na razie serwer ma tylko HTTP. Rozmowy przez WebSocket (rysowanie na żywo) jeszcze nie obsługuje.

| Żądanie | Odpowiedź |
|---|---|
| `GET /zdrowie` | 200, gdy serwer przyjmuje ruch i ma połączenie z bazą, w przeciwnym razie 503 |
| `POST /whiteboards` | 200 i UUID nowej tablicy jako tekst JSON, np. `"6f1c…"`. Treść żądania jest pomijana. |
| `GET /whiteboards/{id}` | 200 i UUID tablicy jako tekst JSON, 404, gdy jej nie ma, 400, gdy `id` nie jest UUID-em |

Identyfikator to UUID z kreskami (36 znaków), wielkość liter nie ma znaczenia.
Błędy mają treść `text/plain` po polsku, a błąd po stronie serwera to 500.

## Źródła

Przeglądarka może wywołać API tylko ze stron wymienionych w `DOZWOLONE_ZRODLA`. Żądanie z innym nagłówkiem
`Origin` dostaje 403 i nie jest wykonywane. Żądania bez `Origin` (spoza przeglądarki) są przyjmowane.
Dozwolone metody to `GET` i `POST`, a nagłówek `Content-Type`.
