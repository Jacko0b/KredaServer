-- Konta, sesje i członkowie tablic. Tablice sprzed kont nie mają członków, więc nikt ich nie otworzy.
CREATE TABLE konta (
    id INTEGER PRIMARY KEY,
    nick TEXT NOT NULL,
    nick_maly TEXT NOT NULL UNIQUE, -- małymi literami, żeby "Ola" i "ola" były tą samą osobą
    haslo BLOB NOT NULL             -- skrót bcrypt
) STRICT;

CREATE TABLE sesje (
    skrot BLOB PRIMARY KEY, -- SHA-256 klucza z ciasteczka
    konto INTEGER NOT NULL REFERENCES konta (id) ON DELETE CASCADE,
    uzyto INTEGER NOT NULL  -- sekundy od 1970 roku
) STRICT;
CREATE INDEX sesje_konta ON sesje (konto);

ALTER TABLE tablice ADD COLUMN nazwa TEXT NOT NULL DEFAULT 'Tablica bez nazwy';

CREATE TABLE czlonkowie (
    tablica TEXT NOT NULL REFERENCES tablice (id) ON DELETE CASCADE,
    konto INTEGER NOT NULL REFERENCES konta (id) ON DELETE CASCADE,
    rola TEXT NOT NULL CHECK (rola IN ('wlasciciel', 'czlonek')),
    PRIMARY KEY (tablica, konto)
) STRICT;
CREATE INDEX czlonkowie_konta ON czlonkowie (konto);
