-- Tablice: na razie tylko identyfikator i czas utworzenia, bez zawartości.
CREATE TABLE whiteboards (
    id UUID PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
