-- Autor elementu to numer konta, a nie UUID. Rysunków nikt jeszcze nie zapisywał, więc tabela elementów jest pusta.
-- Bez klucza obcego, bo usunięcie konta musiałoby przeglądać wszystkie elementy.
ALTER TABLE elementy DROP COLUMN autor;
ALTER TABLE elementy ADD COLUMN autor INTEGER NOT NULL;
