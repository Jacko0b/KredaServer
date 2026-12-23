// Podawanie zbudowanego klienta: pliki strony wczytane do pamięci, ich kompresja i czas pamiętania w przeglądarce.

package serwer

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

const plikStartowy = "index.html"

// strona to wszystkie pliki klienta pod ścieżkami względem jego folderu. Adres jest tylko kluczem w mapie,
// więc nie da się nim sięgnąć poza folder strony.
type strona map[string]plikStrony

type plikStrony struct {
	typ       string
	zwykly    postac
	spakowany postac // gzip, pusta treść, gdy pakowanie nic nie daje
}

// postac to treść w jednym kodowaniu i znacznik, po którym przeglądarka poznaje, że się nie zmieniła.
type postac struct {
	tresc []byte
	etag  string
}

func wczytajStrone(folder fs.FS) (strona, error) {
	s := strona{}
	err := fs.WalkDir(folder, ".", func(sciezka string, wpis fs.DirEntry, err error) error {
		if err != nil || wpis.IsDir() {
			return err
		}
		tresc, err := fs.ReadFile(folder, sciezka)
		if err != nil {
			return err
		}
		s[sciezka], err = nowyPlik(sciezka, tresc)
		return err
	})
	if err != nil {
		return nil, err
	}
	if _, jest := s[plikStartowy]; !jest {
		return nil, fmt.Errorf("brakuje pliku %s", plikStartowy)
	}
	return s, nil
}

func nowyPlik(sciezka string, tresc []byte) (plikStrony, error) {
	typ := mime.TypeByExtension(path.Ext(sciezka))
	if typ == "" {
		typ = http.DetectContentType(tresc)
	}
	p := plikStrony{typ: typ, zwykly: nowaPostac(tresc)}

	mniejsza, err := spakuj(tresc)
	if err != nil {
		return plikStrony{}, err
	}
	if len(mniejsza) < len(tresc) {
		p.spakowany = nowaPostac(mniejsza)
	}
	return p, nil
}

func nowaPostac(tresc []byte) postac {
	return postac{tresc: tresc, etag: fmt.Sprintf(`"%x"`, sha256.Sum256(tresc))}
}

func spakuj(tresc []byte) ([]byte, error) {
	var bufor bytes.Buffer
	gz, err := gzip.NewWriterLevel(&bufor, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gz.Write(tresc); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return bufor.Bytes(), nil
}

// ServeHTTP oddaje plik strony. Nieznany adres bez kropki to trasa Reacta, więc dostaje plik startowy.
func (s strona) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sciezka := strings.TrimPrefix(r.URL.Path, "/")
	if _, jest := s[sciezka]; !jest {
		if _, nazwa := path.Split(sciezka); strings.Contains(nazwa, ".") {
			http.NotFound(w, r)
			return
		}
		sciezka = plikStartowy
	}
	plik := s[sciezka]

	w.Header().Set("Content-Type", plik.typ)
	w.Header().Set("Cache-Control", czasPamietania(sciezka))
	w.Header().Set("Vary", "Accept-Encoding")
	wybrana := plik.zwykly
	if len(plik.spakowany.tresc) > 0 && przyjmujeGzip(r.Header.Get("Accept-Encoding")) {
		wybrana = plik.spakowany
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("ETag", wybrana.etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(wybrana.tresc))
}

// czasPamietania pozwala trzymać rok to, co Vite zapisał w assets/: skrót w nazwie zmienia się razem z treścią.
// O resztę przeglądarka pyta za każdym razem, a dzięki ETag nie pobiera jej ponownie bez potrzeby.
func czasPamietania(sciezka string) string {
	if strings.HasPrefix(sciezka, "assets/") {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache"
}

// przyjmujeGzip czyta nagłówek Accept-Encoding, np. "br, gzip;q=0.5". Waga 0 znaczy odmowę.
func przyjmujeGzip(naglowek string) bool {
	for wpis := range strings.SplitSeq(naglowek, ",") {
		nazwa, waga, _ := strings.Cut(wpis, ";")
		if strings.EqualFold(strings.TrimSpace(nazwa), "gzip") {
			q, err := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(waga), "q="), 64)
			return err != nil || q > 0
		}
	}
	return false
}
