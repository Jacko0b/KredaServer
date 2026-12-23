-- Tablice: na razie tylko identyfikator (UUID małymi literami) i czas utworzenia w sekundach od 1970 roku.
CREATE TABLE tablice (
    id TEXT PRIMARY KEY,
    utworzono INTEGER NOT NULL DEFAULT (unixepoch())
) STRICT;
