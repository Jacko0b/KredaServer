# Protokół klient–serwer

Konta, tablice, zaproszenia i pliki obrazów obsługuje HTTP, a rysowanie [rozmowa na żywo](#rozmowa-na-żywo) przez WebSocket.

| Żądanie | Kto | Odpowiedź |
|---|---|---|
| `GET /zdrowie` | każdy | 200, gdy serwer przyjmuje ruch i ma połączenie z bazą, w przeciwnym razie 503 |
| `POST /api/logowanie` | każdy | [logowanie](#logowanie-i-sesja) |
| `DELETE /api/logowanie` | zalogowany | 204, kończy bieżącą sesję i usuwa ciasteczko |
| `POST /api/konta` | kto ma ważne zaproszenie | [założenie konta](#zaproszenia-i-członkowie) |
| `POST /api/dolaczenie` | zalogowany | [wejście na tablicę z zaproszenia](#zaproszenia-i-członkowie) |
| `GET /api/tablice` | zalogowany | 200 i `{"nick", "tablice": [{"id", "nazwa", "rola", "utworzono", "uzyto"}]}`, od ostatnio używanej przez pytającą osobę. `utworzono` to czas UTC, np. `"2026-12-23T14:05:00Z"`. `uzyto` mówi, kiedy ta osoba ostatnio [używała tablicy](#działanie-osoby-a-sesja). Gdy jeszcze na niej nie była, pola nie ma, a w kolejności liczy się `utworzono`. Przy remisie nowsza tablica jest pierwsza. |
| `POST /api/tablice` | zalogowany | 200 i UUID nowej tablicy jako tekst JSON, np. `"6f1c…"`. Autor zostaje jej właścicielem, a nazwę nadaje serwer. Treść żądania jest pomijana. |
| `GET /api/tablice/{id}` | członek | 200 i `{"nazwa", "rola", "nick", "ostatniWidok"}`. `nick` to pytająca osoba, zapisany tak samo jak w [`osoby`](#od-serwera), a `ostatniWidok` to [miejsce, w którym zostawiła tablicę](#ostatni-widok). |
| `PATCH /api/tablice/{id}` | członek | [zmiana nazwy](#nazwa-tablicy) |
| `GET /api/tablice/{id}/ws` | członek | [rozmowa na żywo](#rozmowa-na-żywo) przez WebSocket, a na zwykłe żądanie 426 |
| `POST /api/tablice/{id}/obrazy/{skrot}` | członek | [użycie obrazu, który ta osoba już ma](#obrazy) |
| `PUT`, `GET`, `HEAD /api/tablice/{id}/obrazy/{skrot}` | członek | [wysłanie i pobranie obrazu](#obrazy) |
| `/api/tablice/{id}/zaproszenia`, `/api/tablice/{id}/czlonkowie` | właściciel | [zapraszanie i usuwanie osób](#zaproszenia-i-członkowie) |
| `GET /api/…`, każdy inny adres | każdy | 404 |
| `GET` każdego innego adresu | każdy | plik strony. Gdy go nie ma: `index.html` dla adresu bez kropki w ostatniej części, a 404 dla adresu z kropką. |

`rola` to `"wlasciciel"` albo `"czlonek"` i dotyczy osoby, która pyta.

Adres dla zalogowanych bez ważnej sesji odpowiada 401. Adres dla członka odpowiada też 400, gdy `id` nie jest UUID-em,
a cudza i nieistniejąca tablica dają dokładnie to samo 404. Adres dla właściciela robi to samo, a zwykłemu członkowi
odpowiada 403.

Identyfikator to UUID z kreskami (36 znaków), wielkość liter nie ma znaczenia.
Błędy mają treść `text/plain` po polsku, a błąd po stronie serwera to 500. Wyjątkiem są odpowiedzi 404 i 405 na nieznany
adres lub metodę, których treść pochodzi z biblioteki Go, oraz 422 z JSON-em przy zakładaniu konta i zmianie nazwy tablicy.
Treść żądania to JSON, najwyżej 4 KB, a inna daje 400. Tylko [obraz](#obrazy) idzie jako same bajty pliku.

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
- O ważności sesji decyduje serwer: kończy się po 14 dniach bez użycia, po wylogowaniu i po zmianie hasła. Użyciem jest każde
  żądanie zalogowanej osoby, także wejście do rozmowy na żywo, i każde [działanie](#działanie-osoby-a-sesja) w tej rozmowie.
  Sama otwarta karta i odpowiedzi na ping nim nie są. Czas użycia serwer zapisuje z dokładnością do godziny.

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
- Usunięta osoba od razu traci połączenie i dostaje 404, jakby tablicy nie było. Może wrócić tylko z zaproszeniem, więc jeśli
  zna czynny link, trzeba go cofnąć.

## Nazwa tablicy

`PATCH /api/tablice/{id}` przyjmuje `{"nazwa": "Plan lekcji"}`. Nazwę może zmienić każdy członek.

| Odpowiedź | Kiedy |
|---|---|
| 200 i `{"nazwa"}` w zapisanej postaci | nazwa jest w bazie, a otwarte karty dostają [`nazwa`](#od-serwera) |
| 422 i `{"pole": "nazwa", "powod"}` | nazwę trzeba poprawić. `powod` to zdanie dla użytkownika. |

- Serwer obcina spacje z brzegów. Zostaje od 1 do 60 znaków Unicode (nie bajtów).
- Nazwa bez żadnego widocznego znaku liczy się jako pusta. Znaki sterujące, także nowa linia, są odrzucane.
- Prawo do zmiany rozstrzyga się w chwili zapisu. Kto w trakcie żądania przestał być członkiem, dostaje 404, a komu skończyła
  się sesja, 401.

## Obrazy

Plik obrazu idzie przez HTTP, a na tablicy pokazuje go [element „obraz”](#obraz). `skrot` w adresie to SHA-256 treści pliku:
64 cyfry szesnastkowe, małymi literami.

**`POST`** dodaje na tablicę plik, do którego osoba ma już dostęp, bo leży na którejś z jej tablic. Przeglądarka próbuje tego
przed każdym wysłaniem. Treść to `{"oryginal"}` albo `{}`.

| Odpowiedź | Kiedy |
|---|---|
| 200 i `{"skrot"}` | obraz o tym skrócie jest na tej tablicy, także wtedy, gdy był na niej wcześniej |
| 400 | treść nie jest JSON-em albo `oryginal` nie jest skrótem |
| 404 | osoba nie ma dostępu do takiego pliku i musi go wysłać. Odpowiedź jest taka sama, gdy plik leży na cudzej tablicy. To samo 404, z inną treścią, dostaje ktoś, kto nie jest członkiem. |

- `oryginal` to SHA-256 pliku sprzed zmniejszenia. Zmniejszanie daje w różnych przeglądarkach różne bajty,
  więc po samym `skrot` nie widać, że to samo zdjęcie już tu jest.
- Udana odpowiedź wiąże `oryginal` z plikiem, dlatego przeglądarka powtarza to żądanie po wysłaniu zmniejszonego zdjęcia.
- Gdy osoba nie ma pliku o podanym `skrot`, serwer szuka tego, który sama powiązała z tym oryginałem. Odpowiedź podaje wtedy
  jego skrót, inny niż w adresie, i to jego ma użyć element.
- Serwer nie widział oryginału, więc powiązanie służy tylko osobie, która je podała, i nie daje dostępu: gdy straci dostęp do
  pliku, dostanie 404. Jeden plik ma u jednej osoby jeden oryginał, ostatnio podany.

**`PUT`** wysyła plik, a jego treść to same bajty. Nagłówka `Content-Type` serwer nie czyta, bo typ rozpoznaje po zawartości.

| Odpowiedź | Kiedy |
|---|---|
| 204 | obraz jest na tej tablicy, także wtedy, gdy był na niej wcześniej |
| 400 | skrót nie zgadza się z treścią albo treść nie dotarła w całości |
| 404 | osoba nie jest członkiem albo straciła prawo, zanim obraz został dodany, także przez koniec sesji w trakcie wysyłania |
| 413 | plik ma ponad 10 MB (10 485 760 bajtów) |
| 415 | to nie jest PNG, JPEG, WebP ani GIF. SVG też nie jest przyjmowany. |
| 422 | obraz ma ponad 50 milionów pikseli albo plik zawiera dane o miejscu zrobienia zdjęcia |
| 429 | ta osoba wysyła już 4 obrazy naraz, licząc wszystkie tablice |
| 507 | obrazy na serwerze zajęłyby razem ponad 5 GB. Liczą się też te, które właśnie przychodzą. Plik mniejszy niż 4 KB liczy się jak 4 KB. Miejsce rezerwuje każde wysyłanie, także pliku, który już jest na serwerze. |

- Najpierw serwer sprawdza prawo, zapowiedziany rozmiar (`Content-Length`), liczbę wysyłań i miejsce, a dopiero potem odbiera
  treść. Bez `Content-Length` rezerwuje 10 MB. Po odmowie przed odebraniem treści zamyka połączenie, więc odpowiedź może nie
  dotrzeć. Dlatego przeglądarka sama sprawdza rozmiar przed wysłaniem.
- Na całe żądanie jest minuta. Potem serwer przerywa odbieranie i obraz nie zostaje dodany, więc 10 MB wymaga łącza, które
  wysyła co najmniej 1,4 Mb/s.
- Dane o miejscu to wskazanie na dane GPS w EXIF pliku JPEG, PNG lub WebP oraz `GPSLatitude` w nieskompresowanym XMP.
  Odrzucany jest cały plik, bo te dane ma usunąć przeglądarka, zanim policzy skrót.
- Liczba pikseli to szerokość razy wysokość. W GIF liczy się prostokąt, który mieści ekran z nagłówka i wszystkie klatki.
- Z obrazu serwer czyta tylko nagłówki i go nie rozpakowuje. Przyjęty plik może więc być dalej uszkodzony.
- Każda odmowa ma powód po polsku, a z odrzuconego lub przerwanego wysyłania nic nie zostaje.

**`GET`** oddaje te same bajty z właściwym `Content-Type`, a **`HEAD`** same nagłówki. Oba dotyczą obrazów tej tablicy: gdy obrazu
na niej nie ma, odpowiedź to 404, także wtedy, gdy plik jest na innej. Przeglądarka może obraz zapamiętać, ale
przed każdym użyciem pyta serwer (`Cache-Control: private, no-cache` i `ETag`) i dostaje 304, jeśli nadal ma prawo.

## Strona

- Pliki z `assets/` mają skrót treści w nazwie, więc przeglądarka trzyma je rok. O pozostałe, także `index.html`, pyta za
  każdym razem i dostaje 304, gdy się nie zmieniły.
- Przeglądarka, która przyjmuje gzip, dostaje pliki skompresowane.

## Ochrona

- Całe żądanie musi dotrzeć w ciągu minuty, a same nagłówki w 10 sekund. Potem serwer zamyka połączenie.
- Otwarcie WebSocketu i każde żądanie inne niż `GET`, `HEAD` i `OPTIONS` musi mieć nagłówek `Origin` z jednym z własnych
  adresów Kredy (`KREDA_ADRESY`). Z innym albo bez niego dostaje 403 i nie jest wykonywane. Przeglądarka wysyła ten nagłówek
  sama.
- Strona i API mają jeden adres, więc serwer nie wysyła nagłówków CORS.
- Każda odpowiedź ma `Content-Security-Policy` tylko z własnym źródłem i bez ramek, `X-Content-Type-Options: nosniff`
  i `Referrer-Policy: no-referrer`.

## Rozmowa na żywo

`GET /api/tablice/{id}/ws` otwiera WebSocket jednej tablicy. Każda karta przeglądarki ma własne połączenie. Wiadomości to
tekst JSON z polem `typ`, a nieznane pola serwer pomija. Kawałek to
[kwadrat 1024×1024 jednostki](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/dane.md#kawałki-i-różnice): `x` i `y`
w `kawalki` i `kawalek` to jego numer, a wszędzie indziej współrzędne w dziesiątych częściach jednostki.

### Od przeglądarki

**`kawalki`**: wszystko, na co karta teraz patrzy, razem z zapasem, od najważniejszych. Najwyżej 200, każdy raz.
`wersja` to ostatnia, którą karta zna dla tego kawałka, a 0 znaczy, że nie ma go wcale. Nowa prośba zastępuje poprzednią:
o zmianach w pominiętych kawałkach karta już się nie dowie.

```json
{"typ": "kawalki", "kawalki": [{"x": 0, "y": 0, "wersja": 41}, {"x": 1, "y": 0, "wersja": 0}]}
```

**`punkty`**: kolejna część kreski, która jest jeszcze rysowana. Ma pola [kreski](#kreska) bez `rodzaj`. `x` i `y` to punkt,
od którego liczą się te przesunięcia, a `id` jest takie, jakie dostanie gotowa kreska. Nie trafia do bazy.

```json
{"typ": "punkty", "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427", "x": 1200, "y": -340,
 "przesuniecia": [[10, 0, 500], [-5, 7, 620]], "kolor": "#f76c00", "grubosc": 40, "krycie": 100}
```

**`porzuc`**: autor zrezygnował z kreski, której części wysłał w `punkty`, na przykład przerwał ją drugim palcem.
Gotowa kreska o tym `id` już nie przyjdzie.

```json
{"typ": "porzuc", "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427"}
```

**`laser`**: kolejna część świecącego śladu. `x`, `y` i `przesuniecia` mają te same zakresy co w [kresce](#kreska). Kolor
nie jest częścią wiadomości: odbiorca bierze kolor autora z `osoby`. Część zaczyna się w ostatnim wysłanym punkcie, więc
odbiorca łączy ją z poprzednią tej karty tylko wtedy, gdy zaczyna się dokładnie tam, gdzie tamta się skończyła. Naciśnięcie to
osobna część z pustą listą `przesuniecia`: zawsze zaczyna nową linię, także w tym samym miejscu. Laser nie trafia do
bazy, a jak długo świeci, [decyduje przeglądarka](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/przegladarka.md).

```json
{"typ": "laser", "x": 1200, "y": -340, "przesuniecia": [[10, 0], [-5, 7]]}
```

**`zmiana`**: lista zmian do zapisania, opisana w [Elementy i zmiany](#elementy-i-zmiany).

```json
{"typ": "zmiana", "id": "0b0e7c5e-8f0a-4d0e-9a53-0d7f2f0c8a11",
 "zmiany": [{"operacja": "usun", "id": "7f1f3a52-3c0e-4b3f-8d57-52f5f0a3c9de"}]}
```

**`kursor`** i **`widok`**: gdzie jest kursor i jaki prostokąt tablicy widać na ekranie. Bok widoku ma od 1 do 1 000 000.
`przyblizenie` (1 to 100%) ma od 0.5 do 4. Widok bez niego nie jest [zapamiętywany](#ostatni-widok).
`temu` mówi, ile milisekund wcześniej osoba ostatnio coś zrobiła w tej karcie, czyli zmieniła widok albo tablicę: od 0 do
2 592 000 000 (30 dni), a brak pola znaczy 0. Po powrocie połączenia karta wysyła widok z prawdziwym `temu`, żeby sam
powrót nie wyglądał na działanie. `za` to numer konta osoby, za której widokiem ta karta [podąża](#podążanie). Brak pola albo
0 znaczy, że za nikim, a serwer przekazuje wtedy widok bez `za`. Karta wysyła `widok` także wtedy, gdy zaczyna albo kończy
podążać. Serwer pamięta kursor tylko do końca połączenia, a z widoku zostaje [ostatni](#ostatni-widok).

```json
{"typ": "kursor", "x": 512, "y": -80}
{"typ": "widok", "x": 0, "y": 0, "szerokosc": 19200, "wysokosc": 10800, "przyblizenie": 1, "temu": 0, "za": 4}
```

### Od serwera

**`osoby`**: kto jest na tablicy. Przychodzi zaraz po wejściu i po każdym wejściu lub wyjściu. Jeden wpis to jedna karta,
więc ta sama osoba może się powtarzać. `ty` to numer karty, która dostała wiadomość. `widok` jest tylko wtedy, gdy karta go podała,
a jego `temu` jest powiększone o czas, który minął od odebrania. Najmniejsze wskazuje kartę, w której osoba ostatnio coś zrobiła.
`konto` to numer konta, ten sam co `id` w [liście członków](#zaproszenia-i-członkowie). `kolor` to numer koloru osoby: przy wejściu
dostaje najmniejszy od 0, którego nie ma nikt obecny na tej tablicy, mają go wszystkie jej karty, a zwalnia go wyjście ostatniej.
Kto wyjdzie i wróci, może dostać inny. Barwy wybiera przeglądarka i ma ich 10, bo tyle osób Kreda przewiduje naraz; od
jedenastej się powtarzają.
Gdy karta znika z listy, znika też jej kursor i niedokończona kreska.

```json
{"typ": "osoby", "ty": 2, "osoby": [
  {"karta": 1, "konto": 1, "nick": "ola", "kolor": 0, "widok": {"x": 0, "y": 0, "szerokosc": 19200, "wysokosc": 10800, "temu": 5400}},
  {"karta": 2, "konto": 4, "nick": "kuba", "kolor": 1}]}
```

**`nazwa`**: jak nazywa się tablica. Przychodzi zaraz po pierwszym `osoby` i po każdej [zmianie nazwy](#nazwa-tablicy), do
wszystkich kart, także autora zmiany. Przy zmianach naraz ostatnia jest ta zapisana w bazie.

```json
{"typ": "nazwa", "nazwa": "Plan lekcji"}
```

**`kawalek`**: odpowiedź na jeden kawałek z prośby: cały kawałek albo różnice od wersji, którą karta podała. Przy `odNowa` trzeba
najpierw zapomnieć, co karta w nim miała. Potem trzeba usunąć `usuniete`, a na końcu wstawić `elementy`. `kolejnosc` mówi,
co leży wyżej. Element w kilku kawałkach przychodzi w każdym z nich.

Duży kawałek przychodzi w kilku porcjach, każda jako osobny `kawalek`. `dalej` znaczy, że będzie następna. `odNowa` ma tylko
pierwsza porcja całego kawałka. Może się jednak pojawić także w trakcie różnic, gdy serwer nie ma już ich pełnych: wtedy cały
kawałek przychodzi od początku.

```json
{"typ": "kawalek", "x": 0, "y": 0, "wersja": 42, "odNowa": false, "dalej": false,
 "elementy": [{"id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427", "rodzaj": "kreska", "kolejnosc": 17, "wersja": 42,
   "x": 1200, "y": -340, "przesuniecia": [[10, 0, 500]], "kolor": "#f76c00", "grubosc": 40, "krycie": 100}],
 "usuniete": ["7f1f3a52-3c0e-4b3f-8d57-52f5f0a3c9de"]}
```

**`zmiana`**: zapisana lista innej karty, a z niej tylko zmiany w kawałkach, na które patrzy odbiorca. Zmianę elementu dostają
patrzący na jego stare i nowe kawałki. Element [przesunięty](#przesuwanie) i taki, który zmienił [kolejność](#kolejność),
przychodzi jako `zmien`, w całości, bo kto patrzy tylko na nowe miejsce, jeszcze go nie zna. [Przywrócony](#przywracanie)
element przychodzi jako `dodaj`, w całości i z dawną `kolejnosc`, więc może leżeć pod innymi.

```json
{"typ": "zmiana", "wersja": 43, "zmiany": [
  {"operacja": "zmien", "element": {"id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427", "rodzaj": "kreska", "kolejnosc": 17,
    "wersja": 43, "x": 1300, "y": -340, "przesuniecia": [], "kolor": "#f76c00", "grubosc": 40, "krycie": 100}},
  {"operacja": "usun", "id": "7f1f3a52-3c0e-4b3f-8d57-52f5f0a3c9de"}]}
```

**`potwierdzenie`**: lista autora jest w bazie. Autor nie dostaje jej jako `zmiana`, oprócz strzałek, które serwer sam
[dopasował](#przypięte-końce), i przywróconych, które mają lub miały przypięcie: te przychodzą tuż przed potwierdzeniem,
a `wersja` tej wiadomości jest jeszcze poprzednia, bo reszta listy jest znana dopiero z potwierdzenia. `kolejnosc` podaje
miejsce elementów z listy, które po niej są na tablicy, więc po samym usuwaniu jest pusta. Przywracany element, którego w niej
nie ma, nie wrócił, przesuwanego nie ma już na tablicy, a [cofnięcie kolejności](#kolejność) nie miało czego cofnąć. Całego pola
brakuje tylko po ponownym wysłaniu tej samej listy.

```json
{"typ": "potwierdzenie", "id": "0b0e7c5e-8f0a-4d0e-9a53-0d7f2f0c8a11", "wersja": 43,
 "kolejnosc": {"1b4e28ba-2fa1-41d2-883f-0016d3cca427": 17}}
```

**`blad`**: wiadomość została odrzucona, a rozmowa trwa dalej. `powod` to zdanie po polsku. Przy liście zmian jest też jej `id`,
jeśli dało się go odczytać. Taka lista nie zapisze się także następnym razem, więc nie trzeba jej ponawiać.
`zaDuza` jest tylko wtedy, gdy lista przekroczyła [limit pracy](#elementy-i-zmiany), więc mniejsza część może się udać.

```json
{"typ": "blad", "id": "0b0e7c5e-8f0a-4d0e-9a53-0d7f2f0c8a11", "powod": "zmiana 1: element o tym identyfikatorze już jest"}
{"typ": "blad", "id": "5f0f5c0e-2b7a-4a53-9d55-9f6a2f6c1d22", "powod": "lista zmienia więcej niż…", "zaDuza": true}
```

**`punkty`**, **`laser`**, **`kursor`** i **`widok`**: ruch innej karty, z takimi samymi polami jak przysłane i jej numerem. Punkty
i laser dostają patrzący na te kawałki, kursor także ci, u których był poprzednio, a widok wszyscy.

```json
{"typ": "kursor", "karta": 1, "x": 512, "y": -80}
```

**`porzuc`**: inna karta zrezygnowała z kreski, więc trzeba usunąć to, co przyszło od niej w `punkty` z tym `id`.
Dostają to wszystkie pozostałe karty, także te, które tej kreski nie widziały.

```json
{"typ": "porzuc", "karta": 1, "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427"}
```

**`puls`**: połączenie działa. Przychodzi co 10 sekund, także gdy na tablicy nic się nie dzieje, bo pingów przeglądarka nie pokazuje
stronie. Karta na niego [nie odpowiada](#działanie-osoby-a-sesja).

```json
{"typ": "puls"}
```

### Kolejność przy wejściu

1. Karta łączy się i dostaje `osoby`, a zaraz po nich `nazwa`.
2. Wysyła `kawalki`. Serwer najpierw zapisuje ją na zmiany wszystkich tych kawałków, a dopiero potem je czyta, więc nic nie
   ginie.
3. Kawałki przychodzą pojedynczo, w kolejności z prośby. Następną porcję serwer czyta dopiero, gdy wyśle poprzednią. Między
   nimi mogą przyjść `zmiana` i ruch na żywo, także z kawałków, które dopiero przyjdą.

Każda porcja ma elementy w stanie z chwili jej odczytu, nigdy starszym niż to, co karta już dostała. O zmianach w porcjach, które
już przyszły, mówi `zmiana`. Ta sama zmiana może więc przyjść dwa razy, w `kawalek` i zaraz po nim w `zmiana`, zawsze z tą
samą wersją elementu. Dlatego `dodaj` elementu, który karta już ma, zastępuje go, a `usun` nieistniejącego niczego nie robi.

Którą wersję kawałka karta zna i może podać w następnej prośbie:

- Do ostatniej porcji tę, którą sama podała, a po `odNowa` żadną, czyli 0.
- Od ostatniej porcji jej `wersja`, a potem najwyższą, jaka przyszła później w `zmiana` lub `potwierdzenie`, dopóki karta ma ten
  kawałek w ostatniej prośbie. `wersja` jest we wszystkich porcjach ta sama, z chwili odczytu pierwszej. Wersja z innego
  `kawalek` się nie liczy, bo `zmiana` do niej może dopiero iść.
- Po nowej prośbie serwer zaczyna niedokończony kawałek od początku, ale porcja wysłana wcześniej może jeszcze przyjść. Karta,
  która podała wersję 0, pomija więc porcje tego kawałka aż do tej z `odNowa`.

### Podążanie

Karta może iść za widokiem innej osoby, dopóki jej osoba sama nie ruszy tablicy. Podążanie kończy się też, gdy tamta osoba
zniknie z `osoby` albo nie wiadomo, na co patrzy, więc także po utracie połączenia. Samo nie wraca.

Cel ustala przeglądarka. Nie jest nim zawsze widok wybranej osoby, bo ona też może za kimś podążać:

1. Karta bierze widok wybranej osoby z tej jej karty, w której osoba ostatnio coś zrobiła, czyli z najmniejszym `temu`.
2. Jeśli ten widok ma `za`, a wskazana osoba jest na tablicy i jej widok jest znany, karta przechodzi do niej i powtarza krok 1.
3. Celem jest widok, na którym ta droga się kończy.
4. Gdy droga wraca do osoby z tej karty albo do kogoś, kto już na niej był, celu nie ma i widok stoi.

Dwie osoby podążające za sobą nawzajem stoją więc w miejscu, a gdy jedna ruszy tablicę, druga idzie za nią. Tak samo jest przy
trzech i więcej. Bez tej reguły każdy ruch wracałby do osoby, która go zaczęła, a przy różnych ekranach widok coraz bardziej by się
oddalał.

### Działanie osoby a sesja

Podążająca karta wysyła `widok` i `kawalki`, choć nikt jej nie rusza. Zapomniana nie może tak przedłużać sesji, więc jej użyciem
jest tylko wiadomość, za którą stoi działanie osoby:

| Wiadomość | Czy przedłuża sesję |
|---|---|
| `zmiana`, `punkty`, `porzuc`, `laser`, `kursor` | tak |
| `widok` | tylko gdy `temu` jest mniejsze niż minuta. To zapas na czas, w którym wiadomość dociera. |
| `kawalki` | nie, bo każdemu ruchowi osoby towarzyszy `widok` |
| odrzucona z powodu błędnej treści | nie |

To samo działanie jest użyciem tablicy, według którego układa się lista z `GET /api/tablice`. Samo połączenie nim nie jest. Serwer
zapisuje pierwsze działanie po połączeniu od razu, a następne najwyżej co 20 sekund, więc te z ostatnich 20 sekund przed
rozłączeniem mogą przepaść.

Włączenie i wyłączenie podążania jest działaniem, więc zeruje `temu`. Nie jest nim zmiana widoku przez podążanie ani jego koniec
z powodu wyjścia tamtej osoby. Dzięki temu podążająca karta nie uchodzi też za tę, w której osoba ostatnio coś zrobiła.

Inne wiadomości karta wysyła tylko wtedy, gdy osoba coś robi albo połączenie wraca, a nigdy w stałych odstępach. Dlatego nie
odpowiada też na `puls`.

### Ostatni widok

Serwer pamięta dla każdej osoby i tablicy środek ostatniego widoku i przybliżenie. Dostaje je tylko ta osoba, w
`GET /api/tablice/{id}`:

```json
{"nazwa": "Plan lekcji", "rola": "czlonek", "nick": "ola", "ostatniWidok": {"x": 9600, "y": 5400, "przyblizenie": 1.5}}
```

- `x` i `y` to punkt na środku ekranu. Pola `ostatniWidok` nie ma, dopóki karta tej osoby nie przysłała widoku
  z przybliżeniem.
- Z kilku kart tej osoby liczy się ta, w której ostatnio coś zrobiła (`temu`), także gdy zamknie się wcześniej niż pozostałe.
- Widok otwartej karty jest w odpowiedzi od razu. Do bazy trafia co 20 sekund i po zamknięciu połączenia, więc nagłe
  zatrzymanie serwera może cofnąć go najwyżej o tyle.

### Limity

- Wiadomość od przeglądarki ma najwyżej 64 KB.
- Osoba wysyła najwyżej 100 wiadomości na sekundę i ma najwyżej 20 kart, razem na wszystkich tablicach. Rozłączenie i powrót nie
  zerują limitu wiadomości.
- Karta ponad limit kart dostaje kod 1013, a gdy naraz odrzuconych jest więcej niż 20 na całym serwerze, połączenie zrywa się
  bez kodu.
- Na odebranie czeka najwyżej 1 MB wiadomości jednej karty, 3 MB wszystkich kart jednej osoby i 8 MB na całym serwerze, razem
  z porcjami kawałków. Wiadomość liczy się przy każdej karcie osobno, do końca wysyłania.
- Gdy elementy przywrócone jedną listą zajmują ponad 1 MB, serwer rozłącza inne karty, które na nie patrzą. Po powrocie karta
  dostaje je w porcjach kawałków.
- Serwer zapisuje i rozsyła naraz najwyżej 2 listy, które robią coś więcej niż dodanie całych elementów, na wszystkich
  tablicach razem. Następne czekają na swoją kolej.
- Gdy na kartę czeka więcej niż 64 KB, przepadają jej `punkty`, `porzuc`, `laser`, `kursor`, `widok` i `puls`. Ponad 1 MB serwer ją rozłącza.
  Gdy limit przekracza osoba, traci tę swoją kartę, która najdłużej nie odebrała żadnej całej wiadomości. Gdy przekracza go serwer,
  taką kartę traci osoba, na którą czeka najwięcej bajtów. Kto wolno odbiera jedną porcję, nie traci więc przez ten limit
  połączenia, dopóki inni trzymają po dwie, także wtedy, gdy ich karty po rozłączeniu od razu wracają.
- Porcja kawałka ma około 512 KB. Może być większa najwyżej o jeden element. Naraz czekają na odebranie najwyżej 2 porcje jednej osoby,
  a jej następne karty czekają na swoją kolej. Po rozłączeniu karty porcja liczy się do końca wysyłania.
- Serwer czyta z bazy najwyżej 8 porcji naraz, na wszystkich tablicach razem. Ten limit nie obejmuje czekania na przeglądarkę,
  więc karty, które nie odbierają, nie zajmują w nim miejsca.
- Co 20 sekund serwer wysyła ping, na który przeglądarka odpowiada sama. Na odpowiedź czeka następne 20.

### Po utracie połączenia

Bez sieci przeglądarka nie zamyka otwartego WebSocketu, więc karta sama uznaje połączenie za zerwane:

- od razu, gdy przeglądarka zgłosi brak sieci (zdarzenie `offline`),
- po 30 sekundach bez żadnej wiadomości od serwera, licząc od ostatniej albo od początku łączenia. Dzięki `puls` tak długa cisza
  nie zdarza się na działającym łączu, chyba że jest zbyt wolne, by w tym czasie przenieść jedną porcję kawałka.

W obu przypadkach łączy się ponownie, tak jak po zamknięciu bez kodu.

| Kod zamknięcia | Powód | Co dalej |
|---|---|---|
| 1001 | serwer kończy pracę | połączyć się ponownie |
| 1008 | osoba straciła dostęp, wylogowała się albo wysyła za dużo wiadomości | nie ponawiać samemu. `GET /api/tablice/{id}` powie 401 lub 404, gdy nie ma dostępu. |
| 1009 | za duża wiadomość | połączyć się, ale nie wysyłać jej ponownie |
| 1011 | błąd serwera, także wtedy, gdy nie mógł sprawdzić, czy osoba ma nadal dostęp | połączyć się ponownie po chwili |
| 1013 | karta za wolno odbiera, nie odpowiada na ping albo jest ich za dużo | połączyć się ponownie po chwili |
| brak kodu | zerwane połączenie, także wtedy, gdy karta nie zdążyła odebrać powodu | połączyć się ponownie po chwili |

Po powrocie karta wysyła `kawalki` z wersjami, które zna, i dostaje różnice albo cały kawałek. Listy bez `potwierdzenie` wysyła
ponownie z tym samym `id`: jeśli były już zapisane, dostanie samo potwierdzenie. Lista, którą serwer odebrał, zapisuje się i dociera
do innych także wtedy, gdy autor rozłączył się przed potwierdzeniem. Wyjątkiem jest koniec pracy serwera: listy, na które
zabraknie czasu, zostają bez zapisu i bez potwierdzenia.

Usunięcie z tablicy i wylogowanie zamykają połączenia w ciągu sekundy. Zmiana hasła komendą i wygaśnięcie sesji zamykają je
najpóźniej po 20 sekundach.

## Elementy i zmiany

Przeglądarka wysyła listę zmian jako jedną [wiadomość](#rozmowa-na-żywo):

```json
{
  "typ": "zmiana",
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
- `dodaj` i `zmien` mają cały element. `zmien` zastępuje poprzedni wygląd i położenie. `usun` ma tylko `id` elementu,
  tak samo jak `dodaj`, które [przywraca](#przywracanie) usunięty. `przesun` ma `id` i [nowe miejsce](#przesuwanie),
  a [zmiany kolejności](#kolejność) samo `id` albo `id` i cofaną listę.
- Zmiana elementu, którego na tej tablicy nie ma, oraz dodanie całego elementu o `id`, które już jest albo zostało usunięte
  w ostatnich 7 dniach, odrzuca całą listę. Usunięcie,
  przesunięcie i zmiana kolejności elementu, którego nie ma, niczego nie robi i nie przeszkadza reszcie listy, bo ktoś mógł go
  właśnie usunąć.
- Każda zapisana lista zwiększa wersję tablicy o 1.
- Lista może zmienić najwyżej 4096 wpisów elementów w
  [kawałkach](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/dane.md#kawałki-i-różnice). `dodaj` liczy kawałki,
  w których element będzie, `usun` te, w których był, a `zmien`, `przesun` i zmiany kolejności stare i nowe,
  więc przy zmianie kolejności każdy kawałek dwa razy. Operacja, która nic nie robi, liczy się jak jeden. Element
  w więcej niż 64 kawałkach liczy się jak w jednym, a zmieniany kilka razy liczy się za każdym razem. Większa lista jest
  odrzucana w całości, więc trzeba ją podzielić.
- Do obu limitów liczą się też strzałki [przypięte](#przypięte-końce) do elementów z listy. Każde znalezione przypięcie to jeden wpis,
  sprawdzenie strzałki cztery, także gdy zostaje ona w miejscu albo jest usunięta, a dopasowanie jeszcze jej stare i nowe kawałki.
  Jeden kształt może więc mieć około 580 krótkich strzałek: z większą liczbą nie da się go przesunąć.
- Wygląd elementów, które jedna lista przesuwa lub którym zmienia kolejność, zajmuje razem najwyżej 512 KB, bo serwer czyta
  go z bazy i rozsyła. Element przestawiany kilka razy liczy się za każdym razem. Większa lista też jest odrzucana w całości.

Autora, kolejność, wersję i obrys elementu ustala serwer. Nowy element leży nad wszystkimi, a `zmien` nie rusza kolejności ani
autora. Obrys każdego elementu, razem z grubością linii, musi leżeć w zakresie współrzędnych, inaczej cała lista jest odrzucana.

### Przesuwanie

```json
{"operacja": "przesun", "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427", "x": 1300, "y": -340}
```

- `x` i `y` to nowe miejsce punktu początkowego elementu, a nie odcinek. Dlatego z dwóch przesunięć naraz
  [wygrywa późniejsze](https://github.com/Jacko0b/KredaEnvironment/blob/rozwoj/docs/decyzje.md), zamiast się sumować.
- Zmienia się tylko położenie. Wygląd, kolejność i autor zostają. Przypięte końce strzałek [zostają przy swoich celach](#przypięte-końce).
- Jedno przesunięcie zajmuje około 91 bajtów, więc w wiadomości mieści się ich około 700, choćby kreski były długie. Całych
  kresek w `zmien` mieści się od 80 do 190.

### Kolejność

```json
{"operacja": "naWierzch", "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427"}
{"operacja": "podSpod", "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427"}
{"operacja": "cofnijKolejnosc", "id": "1b4e28ba-2fa1-41d2-883f-0016d3cca427", "lista": "0b0e7c5e-8f0a-4d0e-9a53-0d7f2f0c8a11"}
```

- `naWierzch` kładzie element nad wszystkimi na tablicy, a `podSpod` pod wszystkimi. Miejsce wybiera serwer. Kilka
  elementów zachowa wzajemną kolejność, gdy `naWierzch` podaje je od najniższego, a `podSpod` od najwyższego.
- `cofnijKolejnosc` oddaje elementowi miejsce sprzed listy `lista`, w której ktokolwiek zmienił mu kolejność na tej tablicy.
  Sama też jest zmianą kolejności, więc ponowienie to cofnięcie listy z cofnięciem. Listę podaje się zamiast numeru miejsca,
  bo bez połączenia przeglądarka go jeszcze nie zna.
- Serwer pamięta dawne miejsca przez 7 dni. Potem, a także gdy podana lista nie ruszała kolejności tego elementu,
  `cofnijKolejnosc` nic nie robi i nie przeszkadza reszcie listy.
- Raz nadanego miejsca nie dostanie żaden inny element, więc `kolejnosc` nigdy się nie powtarza na jednej tablicy, także po
  cofnięciu. Pod spodem jest ujemna.
- Zmienia się tylko kolejność. Położenie, wygląd i autor zostają.
- W wiadomości mieści się około 900 operacji `naWierzch` albo `podSpod` i około 500 `cofnijKolejnosc`. Pozostałe limity są te
  same co przy [każdej liście](#elementy-i-zmiany).

### Przywracanie

`{"operacja": "dodaj", "id": …}`, bez `element`, przywraca usunięty element z dawnym wyglądem, autorem i kolejnością. Może to
zrobić tylko osoba, która go usunęła, przez 7 dni. Gdy nie ma czego przywrócić, operacja nic nie robi i nie przeszkadza
reszcie listy.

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

Punkty prowadzą krzywą, a nie łamaną:

- Każdy punkt poza pierwszym i ostatnim jest punktem sterującym krzywej kwadratowej. Biegnie ona od środka poprzedniego
  odcinka do środka następnego. Pierwsza zaczyna się w pierwszym punkcie, a ostatnia kończy w ostatnim.
- Dwa punkty dają prostą, a jeden kropkę.
- Grubość zmienia się wzdłuż krzywej tak samo jak `x` i `y`.
- Pierwsze przesunięcie `[0, 0, nacisk]` podaje nacisk punktu początkowego i nie jest osobnym punktem.

Krzywa nie wychodzi poza prostokąt punktów, więc obrys liczy się z samych punktów.

### Kształt

Prostokąt albo koło z obrysem, wypełnieniem albo oboma.

```json
{"id": "5c60f693-bef5-4e01-9d3b-a5e2f4c1b0d7", "rodzaj": "ksztalt", "figura": "prostokat",
 "x": 1200, "y": -340, "szerokosc": 640, "wysokosc": 480, "kolor": "#000000", "grubosc": 30, "krycie": 100}
```

| Pole | Znaczenie | Zakres |
|---|---|---|
| `figura` | `prostokat` albo `kolo`. Koło o różnych bokach to elipsa wpisana w ten prostokąt. | |
| `x`, `y` | lewy górny róg | jak w kresce |
| `szerokosc`, `wysokosc` | zero daje kształt płaski, widoczny jako linia | 0–2 000 000 000, a prawy dolny róg jak `x` i `y` |
| `kolor` | kolor obrysu. Bez tego pola kształt nie ma obrysu. | `#rrggbb` |
| `wypelnienie` | kolor wnętrza. Bez tego pola kształt jest pusty. Potrzebne jest ono albo `kolor`. | `#rrggbb` |
| `grubosc`, `krycie` | grubość obrysu, wszędzie taka sama, i krycie całego kształtu. `grubosc` jest wymagana także bez obrysu. | jak w kresce |

Położenie i rozmiar dotyczą środka linii, więc na zewnątrz wystaje połowa jej grubości. Kształt bez obrysu domyka linia
w kolorze wypełnienia, gruba na 10 (jedną jednostkę), a `grubosc` nie wpływa wtedy na wygląd. Gotowy kształt przychodzi do innych
dopiero w `zmiana`: `punkty` i `porzuc` są tylko dla kresek.

### Strzałka

Prosta linia z grotem na wybranych końcach. Linia bez grotów to ten sam rodzaj.

```json
{"id": "e0a4f0d2-6c1b-4f57-8a3e-2b9d7c5f1a60", "rodzaj": "strzalka", "x": 1200, "y": -340, "dx": 640, "dy": -480,
 "groty": "koniec", "kolor": "#000000", "grubosc": 30, "krycie": 100,
 "przypiecia": {"koniec": {"element": "5c60f693-bef5-4e01-9d3b-a5e2f4c1b0d7", "x": 0, "y": 0.5}}}
```

| Pole | Znaczenie | Zakres |
|---|---|---|
| `x`, `y` | początek, czyli miejsce, od którego strzałkę narysowano | jak w kresce |
| `dx`, `dy` | droga od początku do końca. Same zera dają kropkę. | koniec jak `x` i `y` |
| `groty` | `brak`, `poczatek`, `koniec` albo `oba` | |
| `kolor`, `grubosc`, `krycie` | wygląd linii i grotu | jak w kresce |
| `przypiecia` | [przypięte końce](#przypięte-końce): `poczatek`, `koniec` albo oba. Bez pola oba końce są wolne. | `x` i `y` od 0 do 1 |

- Grot to pełny trójkąt z czubkiem dokładnie w końcu linii. Jego długość i szerokość to 3 × `grubosc` + 60.
- Gdy grot byłby dłuższy niż 0,4 odległości końców, przeglądarka rysuje grot i linię w skali, w której ma dokładnie tyle.
- Obrys to prostokąt obu końców powiększony z każdej strony o połowę pełnego grotu, a bez grotów o połowę grubości. Nie zależy od
  długości ani kierunku.

Do innych strzałka przychodzi tak jak [kształt](#kształt), dopiero gotowa.

#### Przypięte końce

Przypięty koniec leży na obrysie kształtu i idzie za nim. `element` to ten kształt, a `x` i `y` to miejsce: część jego szerokości
i wysokości, liczona od lewego górnego rogu. Koniec leży dokładnie w punkcie `x` + zaokrąglone (`x` przypięcia × `szerokosc`),
i tak samo w pionie. Czy to miejsce jest na obrysie, serwer nie sprawdza.

- **Położenie liczy serwer**, po wszystkich zmianach listy, w tej samej transakcji. Kolejność zmian na liście nie ma więc znaczenia,
  a `x`, `y`, `dx` i `dy` przysłane razem z przypięciem ustępują miejscu na obrysie. Drugi, wolny koniec stoi.
- Dopasowana strzałka dostaje nową `wersja` i przychodzi jako `zmien` do wszystkich, którzy na nią patrzą, [także do autora
  listy](#od-serwera).
- **Przywrócona strzałka**, która ma przypięcie albo miała je przed usunięciem, przychodzi tak samo, także do autora listy i także
  wtedy, gdy się nie ruszyła. Gdy jej nie było, jej kształt mógł zniknąć albo wrócić, a autor nie dowiedział się, co to z nią zrobiło.
- `przesun` samej strzałki rusza tylko jej wolny koniec. Odpina dopiero `zmien` bez tego przypięcia.
- Przypiąć można tylko do kształtu z tej samej tablicy, także dodanego na tej samej liście. Inny `element` odrzuca całą listę.
- **Usunięcie kształtu** zostawia koniec w miejscu, a strzałka przychodzi już bez tego przypięcia. [Przywrócenie](#przywracanie)
  kształtu przypina ją z powrotem, jeśli końca nikt w tym czasie nie ruszył. Przypięcie do kształtu, który ktoś właśnie usunął, nie
  jest błędem: strzałka zapisuje się z wolnym końcem. „Ruszył” znaczy tu, że koniec nie leży w miejscu przypięcia. Strzałka usunięta
  przed przesunięciem i usunięciem kształtu, a przywrócona przed nim, też zostaje więc wolna.

### Obraz

```json
{"id": "9c5b94b1-35ad-49bb-b118-8e8fc24abf80", "rodzaj": "obraz",
 "skrot": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
 "x": 1200, "y": -340, "szerokosc": 6400, "wysokosc": 4800}
```

| Pole | Znaczenie | Zakres |
|---|---|---|
| `skrot` | plik do pokazania, ten sam co w [adresie obrazu](#obrazy) | |
| `x`, `y` | lewy górny róg | jak w kresce |
| `szerokosc`, `wysokosc` | rozmiar na tablicy w dziesiątych częściach jednostki, niezależny od liczby pikseli | 1–1 000 000 |

Plik trzeba najpierw [dodać](#obrazy) na tę samą tablicę. `dodaj` i `zmien` ze skrótem, którego na niej nie ma, odrzuca całą listę, nawet
gdy ten plik jest na innej tablicy tej osoby.

### Wspólne dla wszystkich rodzajów

Brak współrzędnej lub rozmiaru jest błędem i nie oznacza zera. Nieznane pola serwer pomija. Nieznany rodzaj, nieznana operacja
i wartość spoza zakresu odrzucają całą listę, a błąd po polsku mówi, która zmiana i co jest w niej nie tak.
