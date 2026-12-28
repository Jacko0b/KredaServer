-- Z jakiego oryginału powstał plik, który osoba już dodała. Mówi to tylko jej przeglądarka, więc wpis służy tylko tej
-- osobie i sam nie daje dostępu do pliku.
CREATE TABLE oryginaly (
    konto INTEGER NOT NULL REFERENCES konta (id) ON DELETE CASCADE,
    oryginal TEXT NOT NULL, -- SHA-256 wybranego pliku, którego serwer nie widział
    skrot TEXT NOT NULL,    -- plik z tabeli "pliki"
    PRIMARY KEY (konto, oryginal),
    UNIQUE (konto, skrot)   -- bez tego jedna osoba mogłaby dopisywać wiersze bez końca
) STRICT, WITHOUT ROWID;
