package account

import "gitlab.com/Khushii_260206/darkpool-backend/internal/domain"

func (b *Balances) Begin() {
	b.undo = make(map[balanceKey]*domain.Balance)
}

type Change struct {
	AccountID domain.AccountID
	Balance   domain.Balance
}

func (b *Balances) Changed() []Change {
	var changes []Change
	for key, previous := range b.undo {
		current := b.balances[key]
		if previous == nil || *previous != current {
			changes = append(changes, Change{AccountID: key.accountID, Balance: current})
		}
	}
	return changes
}

func (b *Balances) Commit() {
	b.undo = nil
}

func (b *Balances) Rollback() {
	for key, previous := range b.undo {
		if previous == nil {
			delete(b.balances, key)
			continue
		}
		b.balances[key] = *previous
	}
	b.undo = nil
}

func (b *Balances) put(key balanceKey, balance domain.Balance) {
	if b.undo != nil {
		if _, saved := b.undo[key]; !saved {
			var previous *domain.Balance
			if current, exists := b.balances[key]; exists {
				previous = &current
			}
			b.undo[key] = previous
		}
	}
	b.balances[key] = balance
}

func (b *Balances) Settle(owner domain.Account, asset domain.Asset, delta int64) error {
	if b == nil {
		return ErrNilBalances
	}
	if delta == 0 {
		return nil
	}
	units := delta
	if delta < 0 {
		units = -delta
	}
	amount, err := domain.NewAmount(asset, units)
	if err != nil {
		return err
	}
	key := balanceKey{owner.ID(), asset.Code()}
	balance, exists := b.balances[key]
	if !exists {
		if balance, err = domain.NewBalance(owner, asset); err != nil {
			return err
		}
	}
	if delta < 0 {
		balance, err = balance.DebitHeld(amount)
	} else {
		balance, err = balance.Credit(amount)
	}
	if err != nil {
		return err
	}
	b.put(key, balance)
	return nil
}
