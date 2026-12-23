# Protokół klient–serwer

Na razie serwer ma tylko HTTP. Rozmowy przez WebSocket (rysowanie na żywo) jeszcze nie obsługuje.

| Żądanie | Kto | Odpowiedź |
|---|---|---|
| `GET /zdrowie` | każdy | 200, gdy serwer przyjmuje ruch i ma połączenie z bazą, w przeciwnym razie 503 |
| `POST /api/logowanie` | każdy | [logowanie](#logowanie-i-sesja) |
| `DELETE /api/logowanie` | zalogowany | 204, kończy bieżącą sesję i usuwa ciasteczko |
| `GET /api/tablice` | zalogowany | 200 i `{"nick", "tablice": [{"id", "nazwa", "rola", "utworzono"}]}`, od najnowszej. `utworzono` to czas UTC, np. `"2026-12-23T14:05:00Z"`. |
| `POST /api/tablice` | zalogowany | 200 i UUID nowej tablicy jako tekst JSON, np. `"6f1c…"`. Autor zostaje jej właścicielem, a nazwę nadaje serwer. Treść żądania jest pomijana. |
| `GET /api/tablice/{id}` | członek | 200 i `{"nazwa", "rola"}` |
| `GET /api/…`, każdy inny adres | każdy | 404 |
| `GET` każdego innego adresu | każdy | plik strony. Gdy go nie ma: `index.html` dla adresu bez kropki w ostatniej części, a 404 dla adresu z kropką. |

`rola` to `"wlasciciel"` albo `"czlonek"` i dotyczy osoby, która pyta.

Adres dla zalogowanych bez ważnej sesji odpowiada 401. Adres dla członka odpowiada też 400, gdy `id` nie jest UUID-em,
a cudza i nieistniejąca tablica dają dokładnie to samo 404.

Identyfikator to UUID z kreskami (36 znaków), wielkość liter nie ma znaczenia.
Błędy mają treść `text/plain` po polsku, a błąd po stronie serwera to 500. Wyjątkiem są odpowiedzi 404 i 405 na nieznany
adres lub metodę: ich treść pochodzi z biblioteki Go.

## Logowanie i sesja

`POST /api/logowanie` przyjmuje JSON `{"nick": "ola", "haslo": "…"}`, najwyżej 4 KB. Wielkość liter w nicku nie ma znaczenia.

| Odpowiedź | Kiedy |
|---|---|
| 204 i ciasteczko | nick i hasło się zgadzają |
| 401 | zły nick albo złe hasło, zawsze tak samo |
| 429 z `Retry-After` w sekundach | tyle prób czeka w kolejce, że następna czekałaby ponad 30 sekund |
| 400 | treść nie jest takim JSON-em |

- Po każdej nieudanej próbie następna dla tego samego nicku czeka dłużej: 0,25 s, 0,5 s, 1 s i tak dalej do 10 s. Osobno liczą
  się próby spod jednego adresu, ale dopiero od jedenastej. Udane logowanie zeruje licznik nicku, a 15 minut bez prób oba.
- Adres to ten, z którego przyszło połączenie. Nagłówków w rodzaju `X-Forwarded-For` serwer nie czyta, bo może je wpisać
  każdy. Za proxy HTTPS wszyscy mają więc jeden wspólny adres: po dziesięciu nieudanych próbach jednej osoby czekają też
  pozostali, a przy pełnej kolejce każdy dostaje 429, także z dobrym hasłem. Zalogowanych to nie dotyczy.
- Liczników jest stała liczba, po 65 536 dla nicków i adresów. Dwa nicki mogą więc wyjątkowo trafić na wspólny licznik
  i czekać razem. Nicki, których nie może mieć żadne konto, zawsze liczą się razem.
- Ciasteczko `__Host-kreda` ma `Secure`, `HttpOnly`, `SameSite=Lax` i `Path=/`. Chromium przyjmuje je także na
  `http://localhost`.
- O ważności sesji decyduje serwer: kończy się po 14 dniach bez użycia, po wylogowaniu i po zmianie hasła.

## Strona

- Pliki z `assets/` mają skrót treści w nazwie, więc przeglądarka trzyma je rok. O pozostałe, także `index.html`, pyta za
  każdym razem i dostaje 304, gdy się nie zmieniły.
- Przeglądarka, która przyjmuje gzip, dostaje pliki skompresowane.

## Ochrona

- Całe żądanie musi dotrzeć w ciągu minuty, a same nagłówki w 10 sekund. Potem serwer zamyka połączenie.
- Żądanie inne niż `GET`, `HEAD` i `OPTIONS` musi mieć nagłówek `Origin` z jednym z własnych adresów Kredy (`KREDA_ADRESY`).
  Z innym albo bez niego dostaje 403 i nie jest wykonywane. Przeglądarka wysyła ten nagłówek sama.
- Strona i API mają jeden adres, więc serwer nie wysyła nagłówków CORS.
- Każda odpowiedź ma `Content-Security-Policy` tylko z własnym źródłem i bez ramek, `X-Content-Type-Options: nosniff`
  i `Referrer-Policy: no-referrer`.
