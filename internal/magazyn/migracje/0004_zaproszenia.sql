-- Zaproszenia na tablice. Zużyte i wygasłe zostają, dopóki nie skasuje ich tworzenie następnych.
CREATE TABLE zaproszenia (
    id INTEGER PRIMARY KEY AUTOINCREMENT, -- bez powtórek, żeby spóźnione cofnięcie nie trafiło w nowsze zaproszenie
    skrot BLOB NOT NULL UNIQUE,           -- SHA-256 klucza z linku
    tablica TEXT NOT NULL REFERENCES tablice (id) ON DELETE CASCADE,
    miejsca INTEGER NOT NULL CHECK (miejsca BETWEEN 1 AND 10),
    wolne INTEGER NOT NULL CHECK (wolne BETWEEN 0 AND miejsca),
    wygasa INTEGER NOT NULL               -- sekundy od 1970 roku
) STRICT;
CREATE INDEX zaproszenia_tablicy ON zaproszenia (tablica);
CREATE INDEX zaproszenia_wygasniecia ON zaproszenia (wygasa);
