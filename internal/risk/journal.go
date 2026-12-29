package risk

import "gitlab.com/Khushii_260206/darkpool-backend/internal/domain"

func (r *Reserver) MaxFeeBPS() uint32 {
	return r.maxFeeBPS
}

func (r *Reserver) Begin() {
	r.undo = make(map[domain.OrderID]*Reservation)
	r.undoTradeID = r.lastTradeID
}

func (r *Reserver) Commit() {
	r.undo = nil
}

func (r *Reserver) Rollback() {
	if r.undo == nil {
		return
	}
	for id, previous := range r.undo {
		if previous == nil {
			delete(r.reservations, id)
			continue
		}
		r.reservations[id] = *previous
	}
	r.lastTradeID = r.undoTradeID
	r.undo = nil
}

func (r *Reserver) remember(id domain.OrderID) {
	if r.undo == nil {
		return
	}
	if _, saved := r.undo[id]; saved {
		return
	}
	var previous *Reservation
	if current, exists := r.reservations[id]; exists {
		previous = &current
	}
	r.undo[id] = previous
}

func (r *Reserver) put(reservation Reservation) {
	r.remember(reservation.OrderID)
	r.reservations[reservation.OrderID] = reservation
}

func (r *Reserver) remove(id domain.OrderID) {
	r.remember(id)
	delete(r.reservations, id)
}
