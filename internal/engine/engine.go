package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/ledger"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/risk"
)

var (
	ErrInvalidSystemAccounts = errors.New("engine needs a valid fee account and world account")
	ErrDuplicateMarket       = errors.New("symbol already has a market")
	ErrUnknownMarket         = fmt.Errorf("%w: no market for symbol", matching.ErrOrderSymbolMismatch)
	ErrUnknownAccount        = fmt.Errorf("%w: account is not registered", domain.ErrInvalidOrderAccount)
	ErrFeeAboveReserve       = fmt.Errorf("%w: %w: above the reserved maximum", matching.ErrInvalidExecution, domain.ErrInvalidFeeRate)
	ErrFeeTotalOverflow      = errors.New("collected fees exceed the supported integer range")
)

type Config struct {
	FeeAccount   domain.Account
	WorldAccount domain.Account
	MaxFeeBPS    uint32
}

type market struct {
	book    *orderbook.OrderBook
	matcher *matching.Engine
}

type Engine struct {
	mu       sync.Mutex
	config   Config
	balances *account.Balances
	reserver *risk.Reserver
	accounts map[domain.AccountID]domain.Account
	markets  map[string]market
	fees     map[domain.Asset]int64
	assets   map[string]domain.Asset
	postings []ledger.Transaction

	events        []Event
	eventSequence int64
	lastSequence  int64
	lastTradeID   domain.TradeID
	current       Stamp
}

func New(config Config) (*Engine, error) {
	if !config.FeeAccount.IsValid() || config.FeeAccount.Type() != domain.AccountTypeFee ||
		!config.WorldAccount.IsValid() || config.WorldAccount.Type() != domain.AccountTypeWorld ||
		config.FeeAccount.ID() == config.WorldAccount.ID() {
		return nil, ErrInvalidSystemAccounts
	}
	balances := account.NewBalances()
	reserver, err := risk.NewReserver(balances, config.MaxFeeBPS)
	if err != nil {
		return nil, err
	}
	return &Engine{
		config:   config,
		balances: balances,
		reserver: reserver,
		accounts: make(map[domain.AccountID]domain.Account),
		markets:  make(map[string]market),
		fees:     make(map[domain.Asset]int64),
		assets:   make(map[string]domain.Asset),
	}, nil
}

func (e *Engine) AddMarket(symbol domain.Symbol, options ...matching.EngineOption) (err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	status, _ := symbol.Status().DBValue()
	defer func() {
		if err != nil {
			e.reject(Rejected{Command: CommandAddSymbol, Symbol: symbol.Code()}, err)
			return
		}
		e.emit(&Accepted{Command: CommandAddSymbol, Symbol: symbol.Code(), Status: status})
	}()
	if _, exists := e.markets[symbol.Code()]; exists {
		return ErrDuplicateMarket
	}
	for _, asset := range []domain.Asset{symbol.BaseAsset(), symbol.QuoteAsset()} {
		if known, exists := e.assets[asset.Code()]; exists && known != asset {
			return ErrAssetConflict
		}
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		return err
	}
	matcher, err := matching.NewEngine(book, options...)
	if err != nil {
		return err
	}
	e.markets[symbol.Code()] = market{book: book, matcher: matcher}
	e.assets[symbol.BaseAsset().Code()] = symbol.BaseAsset()
	e.assets[symbol.QuoteAsset().Code()] = symbol.QuoteAsset()
	return nil
}

func (e *Engine) SetAccount(owner domain.Account) (err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() {
		if err != nil {
			e.reject(Rejected{Command: CommandSetAccount, AccountID: owner.ID()}, err)
			return
		}
		e.emit(&Accepted{Command: CommandSetAccount, AccountID: owner.ID(), Status: string(owner.Status())})
	}()
	if !owner.IsValid() || owner.Type() != domain.AccountTypeUser ||
		owner.ID() == e.config.FeeAccount.ID() || owner.ID() == e.config.WorldAccount.ID() {
		return domain.ErrInvalidOrderAccount
	}
	e.accounts[owner.ID()] = owner
	return nil
}

func (e *Engine) SetStatus(code string, status domain.SymbolStatus) (err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	value, _ := status.DBValue()
	defer func() {
		if err != nil {
			e.reject(Rejected{Command: CommandSetSymbolStatus, Symbol: code}, err)
			return
		}
		e.emit(&Accepted{Command: CommandSetSymbolStatus, Symbol: code, Status: value})
	}()
	target, exists := e.markets[code]
	if !exists {
		return ErrUnknownMarket
	}
	return target.matcher.SetStatus(status)
}

func (e *Engine) Deposit(ref string, id domain.AccountID, amount domain.Amount, sequence int64, at time.Time) (account.TransferResult, error) {
	return e.transfer(CommandDeposit, ledger.PostDeposit, e.balances.Deposit, ref, id, amount, sequence, at)
}

func (e *Engine) Withdraw(ref string, id domain.AccountID, amount domain.Amount, sequence int64, at time.Time) (account.TransferResult, error) {
	return e.transfer(CommandWithdraw, ledger.PostWithdrawal, e.balances.Withdraw, ref, id, amount, sequence, at)
}

func (e *Engine) transfer(
	command CommandType,
	post func(account.Transfer, domain.Account, int64, time.Time) (ledger.Transaction, error),
	apply func(account.Transfer) (account.TransferResult, error),
	ref string,
	id domain.AccountID,
	amount domain.Amount,
	sequence int64,
	at time.Time,
) (result account.TransferResult, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() {
		if err != nil {
			e.reject(Rejected{Command: command, AccountID: id, ExternalRef: ref}, err)
			return
		}
		e.emit(&Accepted{
			Command: command, AccountID: id, ExternalRef: ref,
			Asset: amount.Asset().Code(), Units: amount.Units(), Duplicate: result.Duplicate,
		})
		if !result.Duplicate {
			balance, _ := e.balances.Balance(id, amount.Asset())
			e.emit(balanceEvent(id, amount.Asset(), balance))
		}
	}()
	owner, exists := e.accounts[id]
	if !exists {
		return account.TransferResult{}, ErrUnknownAccount
	}
	request := account.Transfer{ExternalRef: ref, Account: owner, Amount: amount}
	posting, err := post(request, e.config.WorldAccount, sequence, at)
	if err != nil {
		return account.TransferResult{}, err
	}
	result, err = apply(request)
	if err != nil {
		return account.TransferResult{}, err
	}
	if !result.Duplicate {
		e.postings = append(e.postings, posting)
	}
	return result, nil
}

func (e *Engine) Balance(id domain.AccountID, asset domain.Asset) (domain.Balance, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.balances.Balance(id, asset)
}

func (e *Engine) CollectedFees(asset domain.Asset) int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fees[asset]
}

func (e *Engine) TakeTransactions() []ledger.Transaction {
	e.mu.Lock()
	defer e.mu.Unlock()
	taken := e.postings
	e.postings = nil
	return taken
}

func (e *Engine) Order(code string, id domain.OrderID) (orderbook.OrderSnapshot, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	target, exists := e.markets[code]
	if !exists {
		return orderbook.OrderSnapshot{}, false
	}
	return target.book.GetOrderSnapshot(id)
}

func (e *Engine) Depth(code string, limit int) (orderbook.Depth, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	target, exists := e.markets[code]
	if !exists {
		return orderbook.Depth{}, ErrUnknownMarket
	}
	return target.book.Depth(limit)
}

func (e *Engine) SubmitDetailed(
	ctx context.Context,
	incoming *domain.Order,
	execution matching.ExecutionMetadata,
) (result matching.ProcessResult, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rejected := Rejected{Command: CommandPlaceOrder}
	if incoming != nil {
		rejected.OrderID, rejected.AccountID, rejected.Symbol = incoming.ID(), incoming.AccountID(), incoming.Symbol().Code()
	}
	defer func() {
		if err != nil && !errors.Is(err, matching.ErrSelfTrade) {
			e.reject(rejected, err)
		}
	}()
	if err := e.admit(ctx, execution); err != nil {
		return matching.ProcessResult{}, err
	}
	if incoming == nil {
		return matching.ProcessResult{}, matching.ErrNilOrder
	}
	target, exists := e.markets[incoming.Symbol().Code()]
	if !exists {
		return matching.ProcessResult{}, ErrUnknownMarket
	}
	owner, exists := e.accounts[incoming.AccountID()]
	if !exists {
		return matching.ProcessResult{}, ErrUnknownAccount
	}

	err = e.atomically(orderAccepted(CommandPlaceOrder, *incoming), func(pending *pending) error {
		reserve := e.reserver.ReserveBuy
		if incoming.Side() == domain.OrderSideSell {
			reserve = e.reserver.ReserveSell
		}
		if _, err := reserve(owner, incoming); err != nil {
			return err
		}
		var err error
		result, err = target.matcher.ProcessSettled(incoming, execution, e.settle(pending, incoming.Quantity().Units()))
		return err
	})
	return result, err
}

func (e *Engine) Cancel(
	ctx context.Context,
	id domain.OrderID,
	accountID domain.AccountID,
) (canceled orderbook.OrderSnapshot, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() {
		if err != nil {
			e.reject(Rejected{Command: CommandCancel, OrderID: id, AccountID: accountID}, err)
		}
	}()
	if err := ctx.Err(); err != nil {
		return orderbook.OrderSnapshot{}, err
	}
	target, current, err := e.resting(id, accountID)
	if err != nil {
		return orderbook.OrderSnapshot{}, err
	}
	accepted := Accepted{Command: CommandCancel, OrderID: id, AccountID: accountID, Symbol: current.Symbol.Code()}
	err = e.atomically(accepted, func(staged *pending) error {
		staged.events = append(staged.events, canceledEvent(current, current.RemainingQuantity, 0))
		current.Status = domain.OrderStatusCancelled
		if _, err := e.reserver.Release(current); err != nil {
			return err
		}
		var err error
		canceled, err = target.matcher.Cancel(id, accountID)
		return err
	})
	return canceled, err
}

func (e *Engine) Amend(
	ctx context.Context,
	amendment matching.Amendment,
	execution matching.ExecutionMetadata,
) (result matching.AmendResult, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() {
		if err != nil && !errors.Is(err, matching.ErrSelfTrade) {
			e.reject(Rejected{Command: CommandAmend, OrderID: amendment.OrderID, AccountID: amendment.AccountID}, err)
		}
	}()
	if err := e.admit(ctx, execution); err != nil {
		return matching.AmendResult{}, err
	}
	target, _, err := e.resting(amendment.OrderID, amendment.AccountID)
	if err != nil {
		return matching.AmendResult{}, err
	}
	current, exists := target.book.Order(amendment.OrderID)
	if !exists {
		return matching.AmendResult{}, matching.ErrOrderNotOpen
	}
	replacement, err := current.Replaced(amendment.Price, amendment.Quantity)
	if err != nil {
		return matching.AmendResult{}, fmt.Errorf("amend order: %w", err)
	}

	err = e.atomically(orderAccepted(CommandAmend, replacement), func(pending *pending) error {
		owner := e.accounts[amendment.AccountID]
		if err := e.reserver.Resize(owner, orderbook.SnapshotOf(replacement)); err != nil {
			return err
		}
		var err error
		result, err = target.matcher.AmendSettled(amendment, execution, e.settle(pending, amendment.Quantity.Units()))
		return err
	})
	if err != nil && !errors.Is(err, matching.ErrSelfTrade) {
		return matching.AmendResult{}, err
	}
	return result, err
}

func (e *Engine) admit(ctx context.Context, execution matching.ExecutionMetadata) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	highest := int64(e.reserver.MaxFeeBPS())
	if execution.TakerFeeBPS > highest || execution.MakerFeeBPS > highest {
		return ErrFeeAboveReserve
	}
	return nil
}

func (e *Engine) resting(id domain.OrderID, accountID domain.AccountID) (market, orderbook.OrderSnapshot, error) {
	reservation, exists := e.reserver.Reservation(id)
	if !exists || reservation.AccountID != accountID {
		return market{}, orderbook.OrderSnapshot{}, matching.ErrOrderNotOpen
	}
	target, exists := e.markets[reservation.Symbol.Code()]
	if !exists {
		return market{}, orderbook.OrderSnapshot{}, ErrUnknownMarket
	}
	snapshot, exists := target.book.GetOrderSnapshot(id)
	if !exists {
		return market{}, orderbook.OrderSnapshot{}, matching.ErrOrderNotOpen
	}
	return target, snapshot, nil
}
