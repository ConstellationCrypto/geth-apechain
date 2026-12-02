package state

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"
)

// A reverted self-destruct of a yield delegate must leave the delegate's
// balance unchanged.
func TestRevertedSelfDestructOfDelegateKeepsBalance(t *testing.T) {
	db, err := New(types.EmptyRootHash, NewDatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	db.SetState(types.ArbosStateAddress, sharePriceSlot, common.BigToHash(big.NewInt(1112418342)))

	parent := common.HexToAddress("0x1000000000000000000000000000000000000001")
	child := common.HexToAddress("0x1000000000000000000000000000000000000002")
	funds := uint256.NewInt(5_000_000_000_000_000_000)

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

	if got := db.GetBalance(child); !got.IsZero() {
		t.Errorf("delegate balance after reverted self-destruct: got %v, want 0", got)
	}
	if got := db.GetBalance(parent); !got.Eq(funds) {
		t.Errorf("parent balance after reverted self-destruct: got %v, want %v", got, funds)
	}
	if got := db.GetBalanceValues(child).Debt; !got.Eq(funds) {
		t.Errorf("delegate debt after reverted self-destruct: got %v, want %v", got, funds)
	}
}
