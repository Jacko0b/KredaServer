// Ograniczenie kosztownej pracy: ile rzeczy może dziać się naraz, a reszta czeka.

package konta

import "context"

// miejsca to kanał o pojemności równej liczbie miejsc.
type miejsca chan struct{}

// zajmij czeka na wolne miejsce, dopóki żądanie trwa.
func (m miejsca) zajmij(ctx context.Context) error {
	select {
	case m <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m miejsca) zwolnij() {
	<-m
}
