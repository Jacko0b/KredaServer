# Protokół klient–serwer

Na razie serwer ma tylko HTTP. Rozmowy przez WebSocket (rysowanie na żywo) jeszcze nie obsługuje, ale kształt
[elementów i zmian](#elementy-i-zmiany), które będą w niej wysyłane, jest już ustalony i sprawdzany przez `internal/protokol`.

| Żądanie | Kto | Odpowiedź |
|---|---|---|
| `GET /zdrowie` | każdy | 200, gdy serwer przyjmuje ruch i ma połączenie z bazą, w przeciwnym razie 503 |
| `POST /api/logowanie` | każdy | [logowanie](#logowanie-i-sesja) |
| `DELETE /api/logowanie` | zalogowany | 204, kończy bieżącą sesję i usuwa ciasteczko |
| `POST /api/konta` | kto ma ważne zaproszenie | [założenie konta](#zaproszenia-i-członkowie) |
| `POST /api/dolaczenie` | zalogowany | [wejście na tablicę z zaproszenia](#zaproszenia-i-członkowie) |
| `GET /api/tablice` | zalogowany | 200 i `{"nick", "tablice": [{"id", "nazwa", "rola", "utworzono"}]}`, od najnowszej. `utworzono` to czas UTC, np. `"2026-12-23T14:05:00Z"`. |
| `POST /api/tablice` | zalogowany | 200 i UUID nowej tablicy jako tekst JSON, np. `"6f1c…"`. Autor zostaje jej właścicielem, a nazwę nadaje serwer. Treść żądania jest pomijana. |
| `GET /api/tablice/{id}` | członek | 200 i `{"nazwa", "rola"}` |
| `/api/tablice/{id}/zaproszenia`, `/api/tablice/{id}/czlonkowie` | właściciel | [zapraszanie i usuwanie osób](#zaproszenia-i-członkowie) |
| `GET /api/…`, każdy inny adres | każdy | 404 |
| `GET` każdego innego adresu | każdy | plik strony. Gdy go nie ma: `index.html` dla adresu bez kropki w ostatniej części, a 404 dla adresu z kropką. |

`rola` to `"wlasciciel"` albo `"czlonek"` i dotyczy osoby, która pyta.

Adres dla zalogowanych bez ważnej sesji odpowiada 401. Adres dla członka odpowiada też 400, gdy `id` nie jest UUID-em,
a cudza i nieistniejąca tablica dają dokładnie to samo 404. Adres dla właściciela robi to samo, a zwykłemu członkowi
odpowiada 403.

Identyfikator to UUID z kreskami (36 znaków), wielkość liter nie ma znaczenia.
Błędy mają treść `text/plain` po polsku, a błąd po stronie serwera to 500. Wyjątkiem są odpowiedzi 404 i 405 na nieznany
adres lub metodę, których treść pochodzi z biblioteki Go, oraz 422 przy zakładaniu konta. Treść żądania to JSON, najwyżej 4 KB,
a inna daje 400.

## Logowanie i sesja

`POST /api/logowanie` przyjmuje `{"nick": "ola", "haslo": "…"}`. Wielkość liter w nicku nie ma znaczenia.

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

## Zaproszenia i członkowie

Właściciel tablicy tworzy zaproszenie i przekazuje link `/zaproszenie#KLUCZ`. Klucz to 256 losowych bitów. Przeglądarka nie
wysyła części adresu po `#`, więc klucz trafia do serwera tylko w treści żądania. Samo otwarcie linku niczego nie zużywa.

| Żądanie właściciela | Treść | Odpowiedź |
|---|---|---|
| `GET /api/tablice/{id}/zaproszenia` | | 200 i czynne zaproszenia od najnowszego: `[{"id", "miejsca", "wolne", "wygasa"}]`, bez kluczy. `wygasa` to czas UTC. |
| `POST /api/tablice/{id}/zaproszenia` | `{"osoby": 1}` | 200 i `{"id", "klucz"}`. Klucza nie da się później odczytać. Liczba spoza 1–10 daje 400. |
| `DELETE /api/tablice/{id}/zaproszenia/{zaproszenie}` | | 204, także gdy tego zaproszenia już nie ma |
| `GET /api/tablice/{id}/czlonkowie` | | 200 i `[{"id", "nick", "rola"}]`, najpierw właściciel |
| `DELETE /api/tablice/{id}/czlonkowie/{konto}` | | 204, także gdy tej osoby już nie ma na tablicy. Usunięcie właściciela daje 409. |

| Żądanie zaproszonego | Treść | Odpowiedź |
|---|---|---|
| `POST /api/konta` | `{"klucz", "nick", "haslo"}` | 200, UUID tablicy jako tekst JSON i ciasteczko sesji |
| `POST /api/dolaczenie` | `{"klucz"}` | 200 i UUID tablicy jako tekst JSON |

- Zaproszenie działa 24 godziny. Zużyte, wygasłe, cofnięte i zmyślone daje na obu adresach to samo 404.
- Miejsce zajmuje się w jednej transakcji z dopisaniem członka, a przy nowym koncie także z jego założeniem. Kto już jest
  na tablicy, nie zajmuje miejsca, więc dołączenie można bezpiecznie powtórzyć, dopóki zaproszenie nie wygaśnie.
- Zakładania konta nie da się tak powtórzyć. Sesja powstaje dopiero po zapisaniu konta i miejsca, więc po błędzie 500 albo
  zerwanym połączeniu konto może już istnieć. Ponowienie da wtedy 404 (nie ma wolnych miejsc) albo 422 (zajęty nick).
  Osoba jest już na tablicy i wystarczy, że się zaloguje.
- Gdy trzeba poprawić nick lub hasło, `POST /api/konta` odpowiada 422 i `{"pole", "powod"}`: `pole` to `"nick"` albo
  `"haslo"`, a `powod` to zdanie dla użytkownika. Zaproszenie jest sprawdzane wcześniej. Taka odpowiedź nie zajmuje miejsca.
- Konta z zaproszeń powstają po kolei, jedno naraz na całym serwerze. Rozłączenie w trakcie czekania kończy żądanie, ale gdy
  serwer liczy już skrót hasła, konto powstaje i zajmuje miejsce mimo rozłączenia.
- Usunięta osoba od razu dostaje 404, jakby tablicy nie było. Może wrócić tylko z zaproszeniem, więc jeśli zna czynny link,
  trzeba go cofnąć.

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

## Elementy i zmiany

Przeglądarka wysyła listę zmian jako JSON, najwyżej 64 KB:

```json
{
  "id": "0b0e7c5e-8f0a-4d0e-9a53-0d7f2f0c8a11",
  "zmiany": [
    {"operacja": "dodaj", "element": {
      "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427", "rodzaj": "kreska",
      "x": 1200, "y": -340, "przesuniecia": [[10, 0, 500], [-5, 7, 620]],
      "kolor": "#f76c00", "grubosc": 40, "krycie": 100}},
    {"operacja": "usun", "id": "7f1f3a52-3c0e-4b3f-8d57-52f5f0a3c9de"}
  ]
}
```

- Lista ma co najmniej jedną zmianę i zapisuje się w całości albo wcale.
- `id` listy i elementów to UUID nadany przez przeglądarkę. Zapisaną listę można wysłać ponownie z tym samym `id`:
  niczego to nie zmienia, a wynik jest ten sam. Nowa lista potrzebuje nowego `id`.
- `dodaj` i `zmien` mają cały element. `zmien` zastępuje poprzedni wygląd i położenie. `usun` ma tylko `id` elementu.
- Zmiana lub usunięcie elementu, którego na tej tablicy nie ma, oraz dodanie takiego, który już jest, odrzuca całą listę.
- Każda zapisana lista zwiększa wersję tablicy o 1.
- Lista może zmienić najwyżej 4096 wpisów elementów w [kawałkach](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/dane.md#kawałki-i-różnice).
  `dodaj` liczy kawałki, w których element będzie, `usun` te, w których był, a `zmien` jedne i drugie. Element
  w więcej niż 64 kawałkach liczy się jak w jednym, a zmieniany kilka razy liczy się za każdym razem. Większa lista jest
  odrzucana w całości, więc trzeba ją podzielić.

Autora, kolejność, wersję i obrys elementu ustala serwer. Element dodany później leży wyżej, a zmiana nie rusza
kolejności ani autora.

### Kreska

Wszystkie liczby są całkowite, a współrzędne i grubość podaje się w dziesiątych częściach jednostki.

| Pole | Znaczenie | Zakres |
|---|---|---|
| `x`, `y` | punkt początkowy | ±1 000 000 000, tak samo każdy następny punkt |
| `przesuniecia` | lista `[dx, dy]` albo `[dx, dy, nacisk]`, każde od poprzedniego punktu | do 5000, pusta oznacza kropkę |
| nacisk | siła nacisku pena, bez niego linia ma stałą grubość | 0–1000 |
| `kolor` | `#rrggbb` | |
| `grubosc` | największa grubość linii: nacisk może ją tylko zmniejszyć | 1–1000 |
| `krycie` | w procentach, 100 oznacza kreskę nieprzezroczystą | 1–100 |

Brak współrzędnej jest błędem i nie oznacza zera. Nieznane pola serwer pomija. Nieznany rodzaj, nieznana operacja
i wartość spoza zakresu odrzucają całą listę, a błąd po polsku mówi, która zmiana i co jest w niej nie tak.
