-- Końce strzałek przypięte do obrysu innego elementu tej samej tablicy. To jedyne miejsce, w którym są zapisane: w kolumnie
-- "wyglad" strzałki ich nie ma, żeby nie było dwóch wersji prawdy.
CREATE TABLE przypiecia (
    tablica TEXT NOT NULL REFERENCES tablice (id),
    strzalka TEXT NOT NULL,
    koniec TEXT NOT NULL CHECK (koniec IN ('poczatek', 'koniec')),
    cel TEXT NOT NULL, -- po usunięciu celu wpis zostaje, żeby przywrócenie przypięło strzałkę z powrotem
    x REAL NOT NULL, -- część szerokości celu, od 0 do 1
    y REAL NOT NULL, -- część wysokości celu, od 0 do 1
    PRIMARY KEY (tablica, strzalka, koniec)
) STRICT;
CREATE INDEX przypiecia_celu ON przypiecia (tablica, cel);
