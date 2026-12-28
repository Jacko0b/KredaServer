// Testy adresów obrazów na złożonej aplikacji: prawo sprawdzane także na końcu wysyłania i przy obrazie z pamięci
// przeglądarki.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

func TestPrawoDoObrazuLiczySieWChwiliZapisuIOdczytu(t *testing.T) {
	t.Parallel()
	folder := nowyFolder(t)
	dane, h := otworz(t, folder)
	const haslo = "Czerwona-kreda-4826"
	for _, nick := range []string{"ola", "kuba"} {
		if err := konta.Nowe(dane).ZalozKonto(t.Context(), nick, haslo); err != nil {
			t.Fatal(err)
		}
	}
	ola, kuba := zaloguj(t, h, "ola", haslo), zaloguj(t, h, "kuba", haslo)
	tablica := "/api/tablice/" + utworz(t, h, ola)
	zaprosKube := func() {
		_, reszta, _ := strings.Cut(zadanie(t, h, "POST", tablica+"/zaproszenia", `{"osoby":1}`, ola).Body.String(), `"klucz":"`)
		klucz, _, _ := strings.Cut(reszta, `"`)
		if w := zadanie(t, h, "POST", "/api/dolaczenie", `{"klucz":"`+klucz+`"}`, kuba); w.Code != http.StatusOK {
			t.Fatalf("dołączenie: status %d: %s", w.Code, w.Body)
		}
	}
	usunKube := func() {
		konto, err := dane.ZnajdzKonto(t.Context(), "kuba")
		if err != nil {
			t.Fatal(err)
		}
		if w := zadanie(t, h, "DELETE", tablica+"/czlonkowie/"+strconv.FormatInt(konto.ID, 10), "", ola); w.Code != http.StatusNoContent {
			t.Fatalf("usunięcie: status %d: %s", w.Code, w.Body)
		}
	}
	var plik bytes.Buffer
	if err := png.Encode(&plik, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	skrot := sha256.Sum256(plik.Bytes())
	adres := tablica + "/obrazy/" + hex.EncodeToString(skrot[:])

	zaprosKube()
	wPolowie := io.MultiReader(bytes.NewReader(plik.Bytes()[:10]), gdyCzytany(usunKube), bytes.NewReader(plik.Bytes()[10:]))
	if w := zadanieZTrescia(t, h, "PUT", adres, wPolowie, kuba); w.Code != http.StatusNotFound {
		t.Errorf("wysłanie przez osobę usuniętą w trakcie: status %d, a miał być 404", w.Code)
	}
	if pliki, err := filepath.Glob(filepath.Join(folder, "obrazy", "*")); err != nil || len(pliki) != 0 {
		t.Errorf("w folderze zostało %q (błąd %v)", pliki, err)
	}

	// Kuba ma ten obraz u siebie, więc użyłby go na tablicy Oli bez wysyłania, gdyby nadal miał do niej prawo.
	nazwa := hex.EncodeToString(skrot[:])
	uKuby := "/api/tablice/" + utworz(t, h, kuba) + "/obrazy/" + nazwa
	if w := zadanieZTrescia(t, h, "PUT", uKuby, bytes.NewReader(plik.Bytes()), kuba); w.Code != http.StatusNoContent {
		t.Fatalf("wysłanie na własną tablicę: status %d: %s", w.Code, w.Body)
	}
	zaprosKube()
	usunPoPytaniu := io.MultiReader(strings.NewReader(`{"skrot":"`), gdyCzytany(usunKube), strings.NewReader(nazwa+`"}`))
	if w := zadanieZTrescia(t, h, "POST", tablica+"/obrazy", usunPoPytaniu, kuba); w.Code != http.StatusNotFound {
		t.Errorf("ponowne użycie przez osobę usuniętą w trakcie: status %d, a miał być 404", w.Code)
	}
	if w := zadanie(t, h, "GET", adres, "", ola); w.Code != http.StatusNotFound {
		t.Errorf("obraz osoby usuniętej w trakcie jest na tablicy: status %d, a miał być 404", w.Code)
	}

	zaprosKube()
	if w := zadanieZTrescia(t, h, "PUT", adres, bytes.NewReader(plik.Bytes()), kuba); w.Code != http.StatusNoContent {
		t.Fatalf("wysłanie: status %d: %s", w.Code, w.Body)
	}
	ponownie := func() *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), "GET", adres, nil)
		r.Header.Set("If-None-Match", `"`+hex.EncodeToString(skrot[:])+`"`)
		r.AddCookie(kuba)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := ponownie(); w.Code != http.StatusNotModified || w.Header().Get("Cache-Control") != "private, no-cache" {
		t.Errorf("znany obraz: status %d, Cache-Control %q", w.Code, w.Header().Get("Cache-Control"))
	}
	usunKube()
	if w := ponownie(); w.Code != http.StatusNotFound {
		t.Errorf("znany obraz po usunięciu z tablicy: status %d, a miał być 404", w.Code)
	}
}

// gdyCzytany jest pustą częścią treści, która przy odczycie coś robi.
type gdyCzytany func()

func (zrob gdyCzytany) Read([]byte) (int, error) {
	zrob()
	return 0, io.EOF
}
