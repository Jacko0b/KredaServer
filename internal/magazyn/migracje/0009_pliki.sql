-- Obrazy dodane na tablicach. Sam plik leży w folderze obrazy/ pod nazwą równą skrótowi, raz, choćby był na wielu tablicach.
-- Typ i rozmiar wynikają z treści, więc w każdym wierszu z tym samym skrótem są takie same.
CREATE TABLE pliki (
    skrot TEXT NOT NULL, -- SHA-256 treści, małymi literami szesnastkowo
    tablica TEXT NOT NULL REFERENCES tablice (id),
    typ TEXT NOT NULL, -- np. "image/png"
    bajty INTEGER NOT NULL,
    PRIMARY KEY (skrot, tablica)
) STRICT, WITHOUT ROWID;

-- Jeden wiersz: ile bajtów zajmują razem wszystkie obrazy. Zmienia się w tej samej transakcji co pliki, bo sumowanie całej
-- tabeli przy każdym wysyłaniu trwałoby tym dłużej, im więcej jest obrazów.
CREATE TABLE miejsce_plikow (bajty INTEGER NOT NULL) STRICT;
INSERT INTO miejsce_plikow (bajty) VALUES (0);
