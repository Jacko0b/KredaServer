-- Obrazy dodane na tablicach. Sam plik leży w folderze obrazy/ pod nazwą równą skrótowi, raz, choćby był na wielu tablicach.
-- Typ i rozmiar wynikają z treści, więc w każdym wierszu z tym samym skrótem są takie same.
CREATE TABLE pliki (
    skrot TEXT NOT NULL, -- SHA-256 treści, małymi literami szesnastkowo
    tablica TEXT NOT NULL REFERENCES tablice (id),
    typ TEXT NOT NULL, -- np. "image/png"
    bajty INTEGER NOT NULL,
    PRIMARY KEY (skrot, tablica)
) STRICT, WITHOUT ROWID;
