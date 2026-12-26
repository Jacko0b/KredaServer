-- Kiedy dana osoba ostatnio używała tablicy. Wpis powstaje przy pierwszej wizycie i znika razem z członkostwem.
CREATE TABLE odwiedziny (
    tablica TEXT NOT NULL,
    konto INTEGER NOT NULL,
    uzyto INTEGER NOT NULL, -- milisekundy od 1970 roku, żeby dwie tablice otwarte w tej samej sekundzie miały kolejność
    PRIMARY KEY (tablica, konto),
    FOREIGN KEY (tablica, konto) REFERENCES czlonkowie (tablica, konto) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
