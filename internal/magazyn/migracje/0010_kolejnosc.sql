-- Zmiana kolejności elementów. Miejsca wydaje się od środka na zewnątrz i nigdy drugi raz, więc dwa elementy nie mają tego
-- samego, także gdy jeden zszedł pod spód, a potem cofnięcie oddało mu dawne miejsce.
ALTER TABLE tablice ADD COLUMN najwyzsza INTEGER NOT NULL DEFAULT 0; -- ostatnie miejsce wydane nad wszystkimi
ALTER TABLE tablice ADD COLUMN najnizsza INTEGER NOT NULL DEFAULT 0; -- ostatnie miejsce wydane pod wszystkimi
UPDATE tablice SET najwyzsza = coalesce((SELECT max(kolejnosc) FROM elementy WHERE tablica = tablice.id), 0);
DROP INDEX elementy_kolejnosc; -- służył tylko do szukania najwyższego

-- Miejsce elementu sprzed listy, która zmieniła jego kolejność. Dzięki niemu można cofnąć także listę, o której miejscach
-- przeglądarka jeszcze nie wie, bo nie dostała potwierdzenia.
CREATE TABLE dawne_kolejnosci (
    tablica TEXT NOT NULL REFERENCES tablice (id),
    lista TEXT NOT NULL,
    element TEXT NOT NULL,
    kolejnosc INTEGER NOT NULL,
    kiedy INTEGER NOT NULL, -- sekundy od 1970 roku
    PRIMARY KEY (tablica, lista, element)
) STRICT, WITHOUT ROWID;
CREATE INDEX dawne_kolejnosci_kiedy ON dawne_kolejnosci (kiedy);
