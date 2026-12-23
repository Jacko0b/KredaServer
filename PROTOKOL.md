# Protokół klient–serwer

Na razie serwer ma tylko HTTP. Rozmowy przez WebSocket (rysowanie na żywo) jeszcze nie obsługuje, ale kształt
[elementów i zmian](#elementy-i-zmiany), które będą w niej wysyłane, jest już ustalony i sprawdzany przez `internal/protokol`.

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
