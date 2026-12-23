-- Elementy tablic, ich przynależność do kawałków i zapisane listy zmian.
-- Identyfikatory to UUID małymi literami, współrzędne są w dziesiątych częściach jednostki.

ALTER TABLE tablice ADD COLUMN wersja INTEGER NOT NULL DEFAULT 0;
-- Od tej wersji różnice są pełne. Ślady wcześniejszych odejść i usunięć mogły już zostać skasowane.
ALTER TABLE tablice ADD COLUMN slady_od INTEGER NOT NULL DEFAULT 0;

CREATE TABLE elementy (
    tablica TEXT NOT NULL REFERENCES tablice (id),
    id TEXT NOT NULL,
    rodzaj TEXT NOT NULL,
    x0 INTEGER NOT NULL,
    y0 INTEGER NOT NULL,
    x1 INTEGER NOT NULL CHECK (x1 >= x0),
    y1 INTEGER NOT NULL CHECK (y1 >= y0),
    kolejnosc INTEGER NOT NULL,
    autor TEXT NOT NULL,
    wersja INTEGER NOT NULL,
    wyglad TEXT NOT NULL, -- JSON, którego kształt zależy od rodzaju
    PRIMARY KEY (tablica, id)
) STRICT;
CREATE INDEX elementy_kolejnosc ON elementy (tablica, kolejnosc);

-- Wpis z pustym "odszedl" mówi, że element jest w kawałku. Wypełniony to ślad: element odszedł albo został usunięty.
CREATE TABLE kawalki (
    tablica TEXT NOT NULL REFERENCES tablice (id),
    kawalek TEXT NOT NULL, -- "x,y" albo "wszystkie" dla elementu, który ładuje się zawsze
    element TEXT NOT NULL,
    wersja INTEGER NOT NULL, -- wersja tablicy, w której element zmienił się w tym kawałku albo z niego odszedł
    odszedl INTEGER, -- sekundy od 1970 roku
    PRIMARY KEY (tablica, kawalek, element)
) STRICT, WITHOUT ROWID;
CREATE INDEX kawalki_elementu ON kawalki (tablica, element) WHERE odszedl IS NULL;
CREATE INDEX kawalki_slady ON kawalki (odszedl) WHERE odszedl IS NOT NULL;

-- Po identyfikatorze listy serwer poznaje, że przeglądarka wysłała ją ponownie.
CREATE TABLE listy (
    tablica TEXT NOT NULL REFERENCES tablice (id),
    id TEXT NOT NULL,
    wersja INTEGER NOT NULL,
    PRIMARY KEY (tablica, id)
) STRICT, WITHOUT ROWID;
