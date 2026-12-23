// Testy API i migracji na prawdziwym Postgresie. Każdy test ma własny schemat, więc mogą działać obok siebie.

package serwer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const zrodloKlienta = "http://klient.test"

// adresTestowy zakłada osobny schemat, więc test nie dotyka danych aplikacji i sprząta po sobie.
func adresTestowy(t *testing.T) string {
	t.Helper()
	adres := os.Getenv("DATABASE_URL")
	if adres == "" {
		t.Fatal("brak zmiennej środowiska DATABASE_URL")
	}
	polaczenie, err := pgx.Connect(t.Context(), adres)
	if err != nil {
		t.Fatal(err)
	}
	schemat := "test_" + strings.ReplaceAll(uuid.NewV4().String(), "-", "")
	if _, err := polaczenie.Exec(t.Context(), "CREATE SCHEMA "+schemat); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := polaczenie.Exec(ctx, "DROP SCHEMA "+schemat+" CASCADE"); err != nil {
			t.Error(err)
		}
		if err := polaczenie.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	u, err := url.Parse(adres)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schemat)
	u.RawQuery = q.Encode()
	return u.String()
}

func otworz(t *testing.T, adres string) *pgxpool.Pool {
	t.Helper()
	baza, err := OtworzBaze(t.Context(), adres)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(baza.Close)
	return baza
}

func zapytaj(t *testing.T, h http.Handler, metoda, sciezka string, naglowki map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), metoda, sciezka, nil)
	for k, v := range naglowki {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func utworz(t *testing.T, h http.Handler) string {
	t.Helper()
	w := zapytaj(t, h, "POST", "/whiteboards", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var id string
	if err := json.Unmarshal(w.Body.Bytes(), &id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTablice(t *testing.T) {
	h := Nowy(otworz(t, adresTestowy(t)), nil)
	id := utworz(t, h)

	for sciezka, chce := range map[string]int{
		id:                                  http.StatusOK,
		strings.ToUpper(id):                 http.StatusOK,
		uuid.NewV4().String():               http.StatusNotFound,
		"abc":                               http.StatusBadRequest,
		id + "0":                            http.StatusBadRequest,
		strings.ReplaceAll(id, "-", ""):     http.StatusBadRequest,
		"{" + id + "}":                      http.StatusBadRequest,
		"urn:uuid:" + id:                    http.StatusBadRequest,
		strings.Replace(id, id[:1], "g", 1): http.StatusBadRequest,
	} {
		if w := zapytaj(t, h, "GET", "/whiteboards/"+sciezka, nil); w.Code != chce {
			t.Errorf("%s: status %d, a miał być %d", sciezka, w.Code, chce)
		}
	}
}

func TestMigracjeRownolegleIPonownie(t *testing.T) {
	adres := adresTestowy(t)
	var grupa sync.WaitGroup
	for range 4 {
		grupa.Go(func() {
			baza, err := OtworzBaze(t.Context(), adres)
			if err != nil {
				t.Error(err)
				return
			}
			baza.Close()
		})
	}
	grupa.Wait()

	id := utworz(t, Nowy(otworz(t, adres), nil))
	poRestarcie := Nowy(otworz(t, adres), nil)
	if w := zapytaj(t, poRestarcie, "GET", "/whiteboards/"+id, nil); w.Code != http.StatusOK {
		t.Errorf("tablica po restarcie: status %d", w.Code)
	}
}

func TestZdrowieBezBazy(t *testing.T) {
	baza := otworz(t, adresTestowy(t))
	h := Nowy(baza, nil)
	if w := zapytaj(t, h, "GET", "/zdrowie", nil); w.Code != http.StatusOK {
		t.Errorf("z bazą: status %d", w.Code)
	}
	baza.Close()
	if w := zapytaj(t, h, "GET", "/zdrowie", nil); w.Code != http.StatusServiceUnavailable {
		t.Errorf("bez bazy: status %d", w.Code)
	}
}

func TestZrodla(t *testing.T) {
	baza := otworz(t, adresTestowy(t))
	h := Nowy(baza, []string{"http://inny.test", " " + zrodloKlienta + "/ ", ""})

	for _, zrodlo := range []string{"http://obcy.test", "null", zrodloKlienta + ".obcy.test"} {
		w := zapytaj(t, h, "POST", "/whiteboards", map[string]string{"Origin": zrodlo})
		if w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: status %d, nagłówki %v", zrodlo, w.Code, w.Header())
		}
	}
	var ile int
	if err := baza.QueryRow(t.Context(), "SELECT count(*) FROM whiteboards").Scan(&ile); err != nil {
		t.Fatal(err)
	}
	if ile != 0 {
		t.Errorf("obce strony utworzyły tablice: %d", ile)
	}

	w := zapytaj(t, h, "POST", "/whiteboards", map[string]string{"Origin": zrodloKlienta})
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != zrodloKlienta {
		t.Errorf("klient: status %d, nagłówki %v", w.Code, w.Header())
	}
	w = zapytaj(t, h, "OPTIONS", "/whiteboards", map[string]string{
		"Origin": zrodloKlienta, "Access-Control-Request-Method": "POST",
	})
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("preflight: status %d, nagłówki %v", w.Code, w.Header())
	}
}
