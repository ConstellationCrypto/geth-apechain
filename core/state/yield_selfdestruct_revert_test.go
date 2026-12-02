package state

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// revertedSelfDestructOfDelegate delegates the parent's yield to a child, then
// creates, self-destructs and reverts the child. It returns the child's
// balance and debt.
func revertedSelfDestructOfDelegate(t *testing.T, arbosVersion uint64, funds *uint256.Int) (*uint256.Int, *uint256.Int) {
	t.Helper()
	db, err := New(types.EmptyRootHash, NewDatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	db.SetState(types.ArbosStateAddress, arbosVersionSlot, common.BigToHash(new(big.Int).SetUint64(arbosVersion)))
	db.SetState(types.ArbosStateAddress, sharePriceSlot, common.BigToHash(big.NewInt(1112418342)))

	parent := common.HexToAddress("0x1000000000000000000000000000000000000001")
	child := common.HexToAddress("0x1000000000000000000000000000000000000002")

	db.SetFlags(parent, types.YieldDisabled, nil)
	db.AddBalance(parent, funds, tracing.BalanceChangeUnspecified)
	db.SetFlags(parent, types.YieldDelegated, &child)

	if got := db.GetBalance(child); !got.IsZero() {
		t.Fatalf("delegate balance after delegation: got %v, want 0", got)
	}

	// Same order as evm.create followed by opSelfdestruct6780.
	snap := db.Snapshot()
	db.CreateContract(child)
	db.SetFlags(child, types.YieldDisabled, nil)
	bal := db.GetBalance(child)
	db.AddBalance(parent, bal, tracing.BalanceIncreaseSelfdestruct)
	db.SubBalance(child, bal, tracing.BalanceDecreaseSelfdestruct)
	db.SelfDestruct(child)
	db.RevertToSnapshot(snap)

	if got := db.GetBalance(parent); !got.Eq(funds) {
		t.Errorf("parent balance after reverted self-destruct: got %v, want %v", got, funds)
	}
	return db.GetBalance(child), db.GetBalanceValues(child).Debt
}

// A reverted self-destruct of a yield delegate must leave the delegate's
// balance unchanged.
func TestRevertedSelfDestructOfDelegateKeepsBalance(t *testing.T) {
	funds := uint256.NewInt(5_000_000_000_000_000_000)
	balance, debt := revertedSelfDestructOfDelegate(t, params.ArbosVersion_YieldSelfDestructJournal, funds)
	if !balance.IsZero() {
		t.Errorf("delegate balance: got %v, want 0", balance)
	}
	if !debt.Eq(funds) {
		t.Errorf("delegate debt: got %v, want %v", debt, funds)
	}
}

// Blocks before the fix must replay to the result they had.
func TestRevertedSelfDestructOfDelegateBeforeFix(t *testing.T) {
	funds := uint256.NewInt(5_000_000_000_000_000_000)
	balance, debt := revertedSelfDestructOfDelegate(t, params.ArbosVersion_YieldSelfDestructJournal-1, funds)
	if !balance.Eq(funds) {
		t.Errorf("delegate balance: got %v, want %v", balance, funds)
	}
	if !debt.IsZero() {
		t.Errorf("delegate debt: got %v, want 0", debt)
	}
}
