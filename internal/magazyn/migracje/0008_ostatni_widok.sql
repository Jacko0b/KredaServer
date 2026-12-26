-- Ostatni widok osoby na tablicy: środek w dziesiątych częściach jednostki, przybliżenie i chwila działania osoby w karcie,
-- z której widok pochodzi (milisekundy od 1970 roku). Po niej starsza karta nie zastępuje nowszej. Puste, dopóki go nie było.
ALTER TABLE odwiedziny ADD COLUMN widok_x INTEGER;
ALTER TABLE odwiedziny ADD COLUMN widok_y INTEGER;
ALTER TABLE odwiedziny ADD COLUMN widok_przyblizenie REAL;
ALTER TABLE odwiedziny ADD COLUMN widok_z INTEGER;
