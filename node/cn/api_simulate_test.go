// Copyright 2026 The Kaia Authors
// SPDX-License-Identifier: LGPL-3.0-or-later

package cn

import (
	"math/big"
	"testing"

	"github.com/kaiachain/kaia/blockchain"
	"github.com/kaiachain/kaia/blockchain/state"
	"github.com/kaiachain/kaia/blockchain/types"
	"github.com/kaiachain/kaia/common"
	"github.com/kaiachain/kaia/crypto"
	"github.com/kaiachain/kaia/params"
	"github.com/stretchr/testify/require"
)

func newSimulationBackend(t *testing.T) (*CNAPIBackend, *blockchain.BlockChain, *state.StateDB) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	cn, chain := newStateAccessorTestCN(t, key)
	t.Cleanup(chain.Stop)
	cn.govModule = testGovModule(chain)
	st, err := chain.StateAt(chain.CurrentBlock().Root())
	require.NoError(t, err)
	return &CNAPIBackend{cn: cn}, chain, st
}

func TestPrepareSimulationDerivesNextHeader(t *testing.T) {
	backend, chain, st := newSimulationBackend(t)
	oneBlob := uint64(params.BlobTxBlobGasPerBlob)
	parent := types.CopyHeader(chain.CurrentBlock().Header())
	parent.BaseFee = big.NewInt(50 * params.Gkei)
	parent.GasUsed = 60_000_000 // Twice the gas target raises the base fee by 1/20.
	parent.ExcessBlobGas = &oneBlob
	parent.BlobGasUsed = &oneBlob

	header, err := backend.PrepareSimulation(parent, st)
	require.NoError(t, err)
	require.Equal(t, parent.Hash(), header.ParentHash)
	require.Equal(t, new(big.Int).Add(parent.Number, common.Big1), header.Number)
	require.Equal(t, new(big.Int).Add(parent.Time, common.Big1), header.Time)
	require.Equal(t, big.NewInt(52_500_000_000), header.BaseFee)
	require.Equal(t, oneBlob, *header.ExcessBlobGas, "one blob is the target, so the excess stays")
	require.Zero(t, *header.BlobGasUsed)
	require.Zero(t, header.GasUsed)
}

func TestPrepareSimulationAppliesPreTransactionState(t *testing.T) {
	backend, chain, st := newSimulationBackend(t)
	chain.Processor().(*blockchain.StateProcessor).RegisterBlockStateModule(creditingInitModule{})

	_, err := backend.PrepareSimulation(chain.CurrentBlock().Header(), st)
	require.NoError(t, err)
	require.Equal(t, common.Big1, st.GetBalance(creditedAddress))
}

func TestPrepareSimulationReportsInitializationFailure(t *testing.T) {
	backend, chain, st := newSimulationBackend(t)
	chain.Processor().(*blockchain.StateProcessor).RegisterBlockStateModule(failingInitModule{})

	_, err := backend.PrepareSimulation(chain.CurrentBlock().Header(), st)
	require.ErrorContains(t, err, "initialize state failed")
}

var creditedAddress = common.HexToAddress("0xc4ed17")

// creditingInitModule changes the state before the first transaction, as the validator transitions do.
type creditingInitModule struct{ failingInitModule }

func (creditingInitModule) InitializeState(_ *types.Header, st *state.StateDB) error {
	st.AddBalance(creditedAddress, common.Big1)
	return nil
}
