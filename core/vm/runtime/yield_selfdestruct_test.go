package runtime

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/holiman/uint256"
)

// arbosSlot maps an offset in the root of the ArbOS state to its storage slot.
func arbosSlot(offset byte) common.Hash {
	var slot common.Hash
	copy(slot[:], crypto.Keccak256(make([]byte, common.HashLength-1)))
	slot[common.HashLength-1] = offset
	return slot
}

// The child's init code sends its balance to its creator and self-destructs.
var selfDestructToCaller = []byte{
	0x33, // CALLER
	0xff, // SELFDESTRUCT
}

// With empty calldata the parent calls itself with one byte of calldata, then
// creates the child. With calldata it creates the child and reverts.
var createInRevertedCallThenCreate = []byte{
	0x36,       // CALLDATASIZE
	0x60, 0x27, // PUSH1 inner
	0x57, // JUMPI

	0x60, 0x00, // PUSH1 0 (return size)
	0x60, 0x00, // PUSH1 0 (return offset)
	0x60, 0x01, // PUSH1 1 (argument size)
	0x60, 0x00, // PUSH1 0 (argument offset)
	0x60, 0x00, // PUSH1 0 (value)
	0x30, // ADDRESS
	0x5a, // GAS
	0xf1, // CALL
	0x50, // POP

	0x60, 0x33, 0x60, 0x00, 0x53, // MSTORE8(0, CALLER)
	0x60, 0xff, 0x60, 0x01, 0x53, // MSTORE8(1, SELFDESTRUCT)
	0x60, 0x00, // PUSH1 0 (salt)
	0x60, 0x02, // PUSH1 2 (size)
	0x60, 0x00, // PUSH1 0 (offset)
	0x60, 0x00, // PUSH1 0 (value)
	0xf5, // CREATE2
	0x50, // POP
	0x00, // STOP

	0x5b,                         // JUMPDEST inner
	0x60, 0x33, 0x60, 0x00, 0x53, // MSTORE8(0, CALLER)
	0x60, 0xff, 0x60, 0x01, 0x53, // MSTORE8(1, SELFDESTRUCT)
	0x60, 0x00, // PUSH1 0 (salt)
	0x60, 0x02, // PUSH1 2 (size)
	0x60, 0x00, // PUSH1 0 (offset)
	0x60, 0x00, // PUSH1 0 (value)
	0xf5,       // CREATE2
	0x50,       // POP
	0x60, 0x00, // PUSH1 0
	0x60, 0x00, // PUSH1 0
	0xfd, // REVERT
}

// runCreateInRevertedCall delegates the parent's yield to the address of its
// child, runs the parent, and returns the parent's and the child's balance.
func runCreateInRevertedCall(t *testing.T, activated bool, funds *uint256.Int) (*uint256.Int, *uint256.Int) {
	t.Helper()
	statedb, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	statedb.SetState(types.ArbosStateAddress, arbosSlot(50), common.BigToHash(big.NewInt(1112418342)))
	if activated {
		statedb.SetState(types.ArbosStateAddress, arbosSlot(55), common.BigToHash(big.NewInt(1)))
	}

	parent := common.HexToAddress("0x1000000000000000000000000000000000000001")
	child := crypto.CreateAddress2(parent, [32]byte{}, crypto.Keccak256(selfDestructToCaller))

	statedb.SetCode(parent, createInRevertedCallThenCreate, tracing.CodeChangeUnspecified)
	statedb.SetFlags(parent, types.YieldDisabled, nil)
	statedb.AddBalance(parent, funds, tracing.BalanceChangeUnspecified)
	statedb.SetFlags(parent, types.YieldDelegated, &child)

	if got := statedb.GetBalance(child); !got.IsZero() {
		t.Fatalf("child balance after delegation: got %v, want 0", got)
	}

	if _, _, err := Call(parent, nil, &Config{State: statedb, GasLimit: 10_000_000}); err != nil {
		t.Fatal(err)
	}
	return statedb.GetBalance(parent), statedb.GetBalance(child)
}

// A child created and self-destructed inside a reverted call must not leave
// the yield delegated to it as a balance.
func TestSelfDestructInRevertedCallKeepsSupply(t *testing.T) {
	funds := uint256.NewInt(5_000_000_000_000_000_000)
	parent, child := runCreateInRevertedCall(t, true, funds)
	if !parent.Eq(funds) {
		t.Errorf("parent balance: got %v, want %v", parent, funds)
	}
	if !child.IsZero() {
		t.Errorf("child balance: got %v, want 0", child)
	}
}

// Blocks before activation must replay to the result they had: the parent's
// balance doubles.
func TestSelfDestructInRevertedCallBeforeActivation(t *testing.T) {
	funds := uint256.NewInt(5_000_000_000_000_000_000)
	parent, child := runCreateInRevertedCall(t, false, funds)
	if want := new(uint256.Int).Add(funds, funds); !parent.Eq(want) {
		t.Errorf("parent balance: got %v, want %v", parent, want)
	}
	if !child.IsZero() {
		t.Errorf("child balance: got %v, want 0", child)
	}
}
