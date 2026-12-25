-- Usunięte elementy, które można jeszcze przywrócić. Sam element zostaje w tabeli "elementy" z dawnym wyglądem, autorem
-- i kolejnością, a z kawałków znika, więc odczyt go nie widzi.
CREATE TABLE usuniete (
    tablica TEXT NOT NULL REFERENCES tablice (id),
    element TEXT NOT NULL,
    kto INTEGER NOT NULL, -- numer konta, które usunęło element i tylko ono może go przywrócić
    kiedy INTEGER NOT NULL, -- sekundy od 1970 roku
    PRIMARY KEY (tablica, element)
) STRICT, WITHOUT ROWID;
CREATE INDEX usuniete_kiedy ON usuniete (kiedy);
