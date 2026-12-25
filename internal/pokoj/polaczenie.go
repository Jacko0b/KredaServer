// Połączenie z przeglądarką, które da się zerwać w każdej chwili.

package pokoj

import (
	"bufio"
	"net"
	"net/http"

	"github.com/coder/websocket"
)

// Polaczenie pamięta też połączenie sieciowe. Sam websocket.Conn czeka przy zamykaniu do 5 sekund na odpowiedź
// przeglądarki i nie da się tego skrócić.
type Polaczenie struct {
	*websocket.Conn
	siec net.Conn
}

// Przyjmij zamienia żądanie w WebSocket. Po błędzie odpowiedź jest już wysłana.
// Origin musi sprawdzić wywołujący: biblioteka porównałaby go z nagłówkiem Host, który za proxy może być inny.
func Przyjmij(w http.ResponseWriter, r *http.Request) (Polaczenie, error) {
	przejete := &przejmowane{ResponseWriter: w}
	polaczenie, err := websocket.Accept(przejete, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	return Polaczenie{Conn: polaczenie, siec: przejete.siec}, err
}

// przejmowane podgląda, jakie połączenie sieciowe przejmuje biblioteka.
type przejmowane struct {
	http.ResponseWriter
	siec net.Conn
}

func (p *przejmowane) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	siec, bufor, err := http.NewResponseController(p.ResponseWriter).Hijack()
	p.siec = siec
	return siec, bufor, err
}
