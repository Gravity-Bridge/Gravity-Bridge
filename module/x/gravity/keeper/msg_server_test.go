package keeper

import (
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"unicode"

	"cosmossdk.io/math"

	sdkmath "cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	"github.com/Gravity-Bridge/Gravity-Bridge/module/x/gravity/types"
	typesv2 "github.com/Gravity-Bridge/Gravity-Bridge/module/x/gravity/types/v2"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testInitStruct struct {
	privKey    *ecdsa.PrivateKey
	ethAddress string
}

const driftedMetaName = "Drifted Name"

func TestConfirmHandlerCommon(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	privKey, err := crypto.GenerateKey()
	require.NoError(t, err)

	ethAddress, err := types.NewEthAddress(crypto.PubkeyToAddress(privKey.PublicKey).String())
	require.NoError(t, err)

	input.GravityKeeper.SetEthAddressForValidator(ctx, ValAddrs[0], *ethAddress)
	input.GravityKeeper.SetOrchestratorValidator(ctx, ValAddrs[0], AccAddrs[0])

	batch := types.OutgoingTxBatch{
		BatchNonce:         0,
		BatchTimeout:       420,
		Transactions:       []types.OutgoingTransferTx{},
		TokenContract:      "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7",
		CosmosBlockCreated: 0,
	}

	checkpoint := batch.GetCheckpoint(input.GravityKeeper.GetGravityID(ctx))

	ethSignature, err := types.NewEthereumSignature(checkpoint, privKey)
	require.NoError(t, err)

	sv := msgServer{input.GravityKeeper}
	err = sv.confirmHandlerCommon(input.Context, ethAddress.GetAddress().Hex(), AccAddrs[0], hex.EncodeToString(ethSignature), checkpoint)
	assert.Nil(t, err)
}
func confirmHandlerCommonWithAddress(t *testing.T, address string, testVar testInitStruct) error {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	privKey := testVar.privKey

	ethAddress, err := types.NewEthAddress(testVar.ethAddress)
	require.NoError(t, err)

	input.GravityKeeper.SetEthAddressForValidator(ctx, ValAddrs[0], *ethAddress)
	input.GravityKeeper.SetOrchestratorValidator(ctx, ValAddrs[0], AccAddrs[0])

	batch := types.OutgoingTxBatch{
		BatchNonce:         0,
		BatchTimeout:       420,
		Transactions:       []types.OutgoingTransferTx{},
		TokenContract:      "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7",
		CosmosBlockCreated: 0,
	}

	checkpoint := batch.GetCheckpoint(input.GravityKeeper.GetGravityID(ctx))

	ethSignature, err := types.NewEthereumSignature(checkpoint, privKey)
	require.NoError(t, err)

	sv := msgServer{input.GravityKeeper}

	err = sv.confirmHandlerCommon(input.Context, address, AccAddrs[0], hex.EncodeToString(ethSignature), checkpoint)

	return err
}
func TestConfirmHandlerCommonWithLowercaseAddress(t *testing.T) {
	privKey, err := crypto.GenerateKey()
	require.NoError(t, err)

	ethAddress := crypto.PubkeyToAddress(privKey.PublicKey).String()
	require.NoError(t, err)

	initVar := testInitStruct{privKey: privKey, ethAddress: ethAddress}

	ret_err := confirmHandlerCommonWithAddress(t, strings.ToLower(ethAddress), initVar)
	assert.Nil(t, ret_err)

}
func TestConfirmHandlerCommonWithUppercaseAddress(t *testing.T) {
	privKey, err := crypto.GenerateKey()
	require.NoError(t, err)

	ethAddress := crypto.PubkeyToAddress(privKey.PublicKey).String()

	initVar := testInitStruct{privKey: privKey, ethAddress: ethAddress}

	ret_err := confirmHandlerCommonWithAddress(t, strings.ToUpper(ethAddress), initVar)
	assert.Nil(t, ret_err)
}
func TestConfirmHandlerCommonWithMixedCaseAddress(t *testing.T) {
	privKey, err := crypto.GenerateKey()
	require.NoError(t, err)

	ethString := crypto.PubkeyToAddress(privKey.PublicKey).String()

	initVar := testInitStruct{privKey: privKey, ethAddress: ethString}

	ethAddress, err := types.NewEthAddress(ethString)
	require.NoError(t, err)

	mixedCase := []rune(ethAddress.GetAddress().Hex())
	for i := range mixedCase {
		if rand.Float64() > 0.5 {
			mixedCase[i] = unicode.ToLower(mixedCase[i])
		} else {
			mixedCase[i] = unicode.ToUpper(mixedCase[i])
		}
	}

	ret_err := confirmHandlerCommonWithAddress(t, string(mixedCase), initVar)
	assert.Nil(t, ret_err)
}

func TestSendToEth_BadDenom(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	msgSrv := NewMsgServerImpl(input.GravityKeeper)

	msg := &types.MsgSendToEth{
		Sender:    sdk.AccAddress([]byte{1, 2, 3}).String(),
		EthDest:   "0xb462864E395d88d6bc7C5dd5F3F5eb4cc2599255",
		Amount:    sdk.NewCoin("ibc/gravity0xbad", math.NewInt(100)),
		BridgeFee: sdk.NewCoin("ibc/gravity0xbad", math.NewInt(1)),
		ChainFee:  sdk.NewCoin("ibc/gravity0xbad", math.NewInt(1)),
	}

	_, err := msgSrv.SendToEth(ctx, msg)
	require.Error(t, err)
	require.ErrorIs(t, err, types.ErrInvalidDenom)
}

func TestRequestBatch_BadDenom(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	msgSrv := NewMsgServerImpl(input.GravityKeeper)

	msg := &types.MsgRequestBatch{
		Sender: sdk.AccAddress([]byte{1, 2, 3}).String(),
		Denom:  "ibc/gravity0xbad",
	}

	_, err := msgSrv.RequestBatch(ctx, msg)
	require.Error(t, err)
	require.ErrorIs(t, err, types.ErrInvalidDenom)
}

func TestERC20DeployedClaim_BadDenom(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	msgSrv := NewMsgServerImpl(input.GravityKeeper)

	//nolint: exhaustruct
	msg := &types.MsgERC20DeployedClaim{
		Orchestrator:  sdk.AccAddress([]byte{1, 2, 3}).String(),
		CosmosDenom:   "ibc/gravity0xbad",
		TokenContract: "0xb462864E395d88d6bc7C5dd5F3F5eb4cc2599255",
		EventNonce:    1,
	}

	_, err := msgSrv.ERC20DeployedClaim(ctx, msg)
	require.Error(t, err)
	require.ErrorIs(t, err, types.ErrInvalidDenom)
}

// TestSendToEthCosmosBridgeableTokensAllowlist verifies that SendToEth enforces the
// CosmosBridgeableTokens allowlist for Cosmos-originated assets, while Ethereum-originated
// (gravity-prefixed) assets are always permitted.
// nolint: exhaustruct
func TestSendToEthCosmosBridgeableTokensAllowlist(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper

	sender := AccAddrs[0]
	//nolint: goconst
	ethDest := "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7"

	// ── Ethereum-originated token ────────────────────────────────────────────────
	// gravity0x... denoms are always permitted regardless of the allowlist.
	//nolint: goconst
	ethTokenContract := "0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5"
	ethTokenContractAddr, err := types.NewEthAddress(ethTokenContract)
	require.NoError(t, err)
	ethVoucherToken, err := types.NewInternalERC20Token(sdkmath.NewInt(10000), ethTokenContract)
	require.NoError(t, err)
	ethVouchers := sdk.NewCoins(NewGravityCoin(ctx, gk, *ethVoucherToken))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, ethVouchers))
	input.AccountKeeper.NewAccountWithAddress(ctx, sender)
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, sender, ethVouchers))

	// Allowlist is empty but Ethereum-originated token should still be accepted
	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewCoin(NewGravityCoin(ctx, gk, *ethVoucherToken).Denom, sdkmath.NewInt(100)),
		BridgeFee: sdk.NewCoin(NewGravityCoin(ctx, gk, *ethVoucherToken).Denom, sdkmath.NewInt(1)),
		ChainFee:  sdk.NewCoin(NewGravityCoin(ctx, gk, *ethVoucherToken).Denom, sdkmath.ZeroInt()),
	})
	require.NoError(t, err, "ethereum-originated token must be allowed even when allowlist is empty")

	// ── Cosmos-originated token, NOT on allowlist ────────────────────────────────
	cosmosTokenDenom := "uatom"
	//nolint: goconst
	cosmosTokenContract := "0x0bc529c00c6401aef6d220be8c6ea1667f6ad93e"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	// Register the cosmos-originated denom <-> ERC20 mapping
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))
	// Mint cosmos tokens to the sender
	cosmosVouchers := sdk.NewCoins(sdk.NewInt64Coin(cosmosTokenDenom, 10000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, cosmosVouchers))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, sender, cosmosVouchers))

	// Ensure the allowlist is empty (default from TestingGravityParams)
	require.Empty(t, gk.GetAllCosmosBridgeableTokens(ctx))

	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(cosmosTokenDenom, 100),
		BridgeFee: sdk.NewInt64Coin(cosmosTokenDenom, 1),
		ChainFee:  sdk.NewCoin(cosmosTokenDenom, sdkmath.ZeroInt()),
	})
	require.Error(t, err, "cosmos-originated token not on allowlist must be rejected")
	require.Contains(t, err.Error(), "CosmosBridgeableTokens whitelist")
	atomMeta := minMeta(cosmosTokenDenom)
	gk.SetCosmosBridgeableToken(ctx, atomMeta)
	input.BankKeeper.SetDenomMetaData(ctx, atomMeta)

	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(cosmosTokenDenom, 100),
		BridgeFee: sdk.NewInt64Coin(cosmosTokenDenom, 1),
		ChainFee:  sdk.NewCoin(cosmosTokenDenom, sdkmath.ZeroInt()),
	})
	require.NoError(t, err, "cosmos-originated token on allowlist must be permitted")

	// ── Second cosmos token, allowlist has first but not second ──────────────────
	cosmosToken2Denom := "uosmo"
	cosmosToken2Contract := "0x1f9840a85d5af5bf1d1762f925bdaddc4201f984"
	cosmosToken2ContractAddr, err := types.NewEthAddress(cosmosToken2Contract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosToken2Denom, *cosmosToken2ContractAddr))
	cosmos2Vouchers := sdk.NewCoins(sdk.NewInt64Coin(cosmosToken2Denom, 10000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, cosmos2Vouchers))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, sender, cosmos2Vouchers))

	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(cosmosToken2Denom, 100),
		BridgeFee: sdk.NewInt64Coin(cosmosToken2Denom, 1),
		ChainFee:  sdk.NewCoin(cosmosToken2Denom, sdkmath.ZeroInt()),
	})
	require.Error(t, err, "cosmos-originated token not on allowlist must be rejected even when other tokens are allowed")
	require.Contains(t, err.Error(), "CosmosBridgeableTokens whitelist")

	// Mappings are set directly above without governance approval; approve them so the deferred
	// invariant assertion sees consistent state.
	allowlistDenom(ctx, input, cosmosToken2Denom)

	// Suppress unused variable warning
	_ = ethTokenContractAddr
}

// TestSendToEthMetadataDriftRejected verifies that SendToEth rejects a cosmos-originated
// denom whose bank module metadata has drifted from the governance-approved
// CosmosBridgeableTokens entry (the "SECURITY VIOLATION" branch in assertMetadataWhitelisted).
// nolint: exhaustruct
func TestSendToEthMetadataDriftRejected(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper

	sender := AccAddrs[0]
	//nolint: goconst
	ethDest := "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7"

	cosmosTokenDenom := "udrift"
	//nolint: goconst
	cosmosTokenContract := "0x0bc529c00c6401aef6d220be8c6ea1667f6ad93e"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))

	cosmosVouchers := sdk.NewCoins(sdk.NewInt64Coin(cosmosTokenDenom, 10000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, cosmosVouchers))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, sender, cosmosVouchers))

	// Whitelist the denom with metadata that (for now) matches what's stored in the bank module
	originalMeta := minMeta(cosmosTokenDenom)
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
	gk.SetCosmosBridgeableToken(ctx, originalMeta)

	// Sanity check: SendToEth succeeds while the bank metadata still matches the allowlist entry
	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(cosmosTokenDenom, 100),
		BridgeFee: sdk.NewInt64Coin(cosmosTokenDenom, 1),
		ChainFee:  sdk.NewCoin(cosmosTokenDenom, sdkmath.ZeroInt()),
	})
	require.NoError(t, err)

	// Now mutate the bank module's metadata for the denom out from under the allowlist entry,
	// simulating drift between the two sources of truth.
	driftedMeta := originalMeta
	driftedMeta.Name = driftedMetaName
	input.BankKeeper.SetDenomMetaData(ctx, driftedMeta)

	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(cosmosTokenDenom, 100),
		BridgeFee: sdk.NewInt64Coin(cosmosTokenDenom, 1),
		ChainFee:  sdk.NewCoin(cosmosTokenDenom, sdkmath.ZeroInt()),
	})
	require.Error(t, err, "SendToEth must reject a denom whose bank metadata has drifted from the allowlist entry")
	require.Contains(t, err.Error(), "SECURITY VIOLATION")

	// Restore bank metadata so the deferred invariant assertion does not fail
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
}

// TestSendToEthMetadataMissingRejected verifies that SendToEth rejects a cosmos-originated
// denom that has a governance-approved CosmosBridgeableTokens entry but no corresponding
// metadata in the bank module (the "bank metadata ... not found" branch in
// assertMetadataWhitelisted).
// The deferred invariant assertion is intentionally skipped: a missing bank metadata entry
// for an allowlisted denom is itself flagged by the CosmosBridgeableTokens invariant, which
// this test deliberately triggers in order to exercise assertMetadataWhitelisted directly.
// nolint: exhaustruct
func TestSendToEthMetadataMissingRejected(t *testing.T) {
	input, ctx := SetupFiveValChain(t)

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper

	sender := AccAddrs[0]
	//nolint: goconst
	ethDest := "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7"

	cosmosTokenDenom := "umissing"
	cosmosTokenContract := "0x1234567890abcdef1234567890abcdef12345678"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))

	// Whitelist the denom in CosmosBridgeableTokens, but never set matching metadata in the
	// bank module, simulating a bank metadata entry that has gone missing out from under the
	// allowlist entry.
	missingMeta := minMeta(cosmosTokenDenom)
	gk.SetCosmosBridgeableToken(ctx, missingMeta)

	_, found := input.BankKeeper.GetDenomMetaData(ctx, cosmosTokenDenom)
	require.False(t, found, "test setup requires no bank metadata to exist for the denom")

	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(cosmosTokenDenom, 100),
		BridgeFee: sdk.NewInt64Coin(cosmosTokenDenom, 1),
		ChainFee:  sdk.NewCoin(cosmosTokenDenom, sdkmath.ZeroInt()),
	})
	require.Error(t, err, "SendToEth must reject a denom whose bank metadata is missing despite an existing allowlist entry")
	require.Contains(t, err.Error(), "SECURITY VIOLATION")
	require.Contains(t, err.Error(), "bank metadata")
	require.Contains(t, err.Error(), "not found")
}

// TestRequestBatchMetadataDriftRejected verifies that RequestBatch rejects a cosmos-originated
// denom whose bank module metadata has drifted from the governance-approved
// CosmosBridgeableTokens entry (the "SECURITY VIOLATION" branch in assertMetadataWhitelisted).
// nolint: exhaustruct
func TestRequestBatchMetadataDriftRejected(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper
	sender := AccAddrs[0]

	cosmosTokenDenom := "udriftbatch"
	//nolint: goconst
	cosmosTokenContract := "0x0bc529c00c6401aef6d220be8c6ea1667f6ad93e"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))

	// Whitelist the denom with metadata that (for now) matches what's stored in the bank module
	originalMeta := minMeta(cosmosTokenDenom)
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
	gk.SetCosmosBridgeableToken(ctx, originalMeta)

	// Sanity check: RequestBatch passes the allowlist gate while the bank metadata still matches
	// (it may still fail later with "no txs in pool", which is fine — we're only testing the gate)
	_, err = sv.RequestBatch(ctx, &types.MsgRequestBatch{
		Sender: sender.String(),
		Denom:  cosmosTokenDenom,
	})
	if err != nil {
		require.NotContains(t, err.Error(), "SECURITY VIOLATION")
	}

	// Now mutate the bank module's metadata for the denom out from under the allowlist entry,
	// simulating drift between the two sources of truth.
	driftedMeta := originalMeta
	driftedMeta.Name = driftedMetaName
	input.BankKeeper.SetDenomMetaData(ctx, driftedMeta)

	_, err = sv.RequestBatch(ctx, &types.MsgRequestBatch{
		Sender: sender.String(),
		Denom:  cosmosTokenDenom,
	})
	require.Error(t, err, "RequestBatch must reject a denom whose bank metadata has drifted from the allowlist entry")
	require.Contains(t, err.Error(), "SECURITY VIOLATION")

	// Restore bank metadata so the deferred invariant assertion does not fail
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
}

// TestRequestBatchMetadataMissingRejected verifies that RequestBatch rejects a cosmos-originated
// denom that has a governance-approved CosmosBridgeableTokens entry but no corresponding
// metadata in the bank module (the "bank metadata ... not found" branch in
// assertMetadataWhitelisted).
// The deferred invariant assertion is intentionally skipped: a missing bank metadata entry
// for an allowlisted denom is itself flagged by the CosmosBridgeableTokens invariant, which
// this test deliberately triggers in order to exercise assertMetadataWhitelisted directly.
// nolint: exhaustruct
func TestRequestBatchMetadataMissingRejected(t *testing.T) {
	input, ctx := SetupFiveValChain(t)

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper
	sender := AccAddrs[0]

	cosmosTokenDenom := "umissingbatch"
	cosmosTokenContract := "0xabcdef1234567890abcdef1234567890abcdef12"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))

	// Whitelist the denom in CosmosBridgeableTokens, but never set matching metadata in the
	// bank module, simulating a bank metadata entry that has gone missing out from under the
	// allowlist entry.
	missingMeta := minMeta(cosmosTokenDenom)
	gk.SetCosmosBridgeableToken(ctx, missingMeta)

	_, found := input.BankKeeper.GetDenomMetaData(ctx, cosmosTokenDenom)
	require.False(t, found, "test setup requires no bank metadata to exist for the denom")

	_, err = sv.RequestBatch(ctx, &types.MsgRequestBatch{
		Sender: sender.String(),
		Denom:  cosmosTokenDenom,
	})
	require.Error(t, err, "RequestBatch must reject a denom whose bank metadata is missing despite an existing allowlist entry")
	require.Contains(t, err.Error(), "SECURITY VIOLATION")
	require.Contains(t, err.Error(), "bank metadata")
	require.Contains(t, err.Error(), "not found")
}

// TestConfirmBatchMetadataDriftRejected verifies that ConfirmBatch rejects a cosmos-originated
// denom whose bank module metadata has drifted from the governance-approved
// CosmosBridgeableTokens entry (the "SECURITY VIOLATION" branch in assertMetadataWhitelisted).
// nolint: exhaustruct
func TestConfirmBatchMetadataDriftRejected(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper

	cosmosTokenDenom := "udriftconfirm"
	//nolint: goconst
	cosmosTokenContract := "0x0bc529c00c6401aef6d220be8c6ea1667f6ad93e"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))

	// Whitelist the denom with metadata that (for now) matches what's stored in the bank module
	originalMeta := minMeta(cosmosTokenDenom)
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
	gk.SetCosmosBridgeableToken(ctx, originalMeta)

	msg := &types.MsgConfirmBatch{
		Nonce:         0,
		TokenContract: cosmosTokenContract,
		EthSigner:     "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7",
		Orchestrator:  OrchAddrs[0].String(),
		Signature:     "00",
	}

	// Sanity check: ConfirmBatch passes the allowlist gate while the bank metadata still matches
	// While there msg still fails, we ensure it's not for the SECURITY VIOLATION error and
	// later assert that error is actually detected.
	_, err = sv.ConfirmBatch(ctx, msg)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "SECURITY VIOLATION")
	require.Contains(t, err.Error(), "couldn't find batch")

	// Now mutate the bank module's metadata for the denom out from under the allowlist entry,
	// simulating drift between the two sources of truth.
	driftedMeta := originalMeta
	driftedMeta.Name = driftedMetaName
	input.BankKeeper.SetDenomMetaData(ctx, driftedMeta)

	_, err = sv.ConfirmBatch(ctx, msg)
	require.Error(t, err, "ConfirmBatch must reject a denom whose bank metadata has drifted from the allowlist entry")
	require.Contains(t, err.Error(), "SECURITY VIOLATION")

	// Restore bank metadata so the deferred invariant assertion does not fail
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
}

// TestConfirmBatchMetadataMissingRejected verifies that ConfirmBatch rejects a cosmos-originated
// denom that has a governance-approved CosmosBridgeableTokens entry but no corresponding
// metadata in the bank module (the "bank metadata ... not found" branch in
// assertMetadataWhitelisted).
// The deferred invariant assertion is intentionally skipped: a missing bank metadata entry
// for an allowlisted denom is itself flagged by the CosmosBridgeableTokens invariant, which
// this test deliberately triggers in order to exercise assertMetadataWhitelisted directly.
// nolint: exhaustruct
func TestConfirmBatchMetadataMissingRejected(t *testing.T) {
	input, ctx := SetupFiveValChain(t)

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper

	cosmosTokenDenom := "umissingconfirm"
	cosmosTokenContract := "0x1122334455667788990011223344556677889900"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	require.NoError(t, gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr))

	// Whitelist the denom in CosmosBridgeableTokens, but never set matching metadata in the
	// bank module, simulating a bank metadata entry that has gone missing out from under the
	// allowlist entry.
	missingMeta := minMeta(cosmosTokenDenom)
	gk.SetCosmosBridgeableToken(ctx, missingMeta)

	_, found := input.BankKeeper.GetDenomMetaData(ctx, cosmosTokenDenom)
	require.False(t, found, "test setup requires no bank metadata to exist for the denom")

	_, err = sv.ConfirmBatch(ctx, &types.MsgConfirmBatch{
		Nonce:         0,
		TokenContract: cosmosTokenContract,
		EthSigner:     "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7",
		Orchestrator:  OrchAddrs[0].String(),
		Signature:     "00",
	})
	require.Error(t, err, "ConfirmBatch must reject a denom whose bank metadata is missing despite an existing allowlist entry")
	require.Contains(t, err.Error(), "SECURITY VIOLATION")
	require.Contains(t, err.Error(), "bank metadata")
	require.Contains(t, err.Error(), "not found")
}

func TestOracleClaimsRejectStateFailures(t *testing.T) {
	const deposit = "deposit"
	const healthy = "healthy"
	const drift = "drift"
	const unapproved = "unapproved"
	const brokenMapping = "broken mapping"
	for _, kind := range []string{deposit, "batch"} {
		for _, state := range []string{healthy, drift, "missing metadata", unapproved, brokenMapping} {
			t.Run(kind+"/"+state, func(t *testing.T) {
				input, ctx := SetupFiveValChain(t)
				keeper := input.GravityKeeper
				server := msgServer{keeper}
				metadata := minMeta("uobserved")
				contract, err := types.NewEthAddress("0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48")
				require.NoError(t, err)
				require.NoError(t, keeper.setCosmosOriginatedMapping(ctx, metadata.Base, *contract))
				input.BankKeeper.SetDenomMetaData(ctx, metadata)
				keeper.SetCosmosBridgeableToken(ctx, metadata)
				require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, sdk.NewCoins(sdk.NewInt64Coin(metadata.Base, 1000))))
				switch state {
				case drift:
					metadata.Name = driftedMetaName
					input.BankKeeper.SetDenomMetaData(ctx, metadata)
				case "missing metadata":
					deleteBankMetadata(ctx, input.BankStoreKey, metadata.Base)
				case unapproved:
					keeper.DeleteCosmosBridgeableToken(ctx, metadata.Base)
				case brokenMapping:
					ctx.KVStore(keeper.storeKey).Delete(types.GetDenomToERC20Key(metadata.Base))
				}
				depositClaim := types.MsgSendToCosmosClaim{
					EventNonce: 1, EthBlockHeight: 1, TokenContract: contract.GetAddress().Hex(),
					Amount: sdkmath.NewInt(1), EthereumSender: EthAddrs[0].String(),
					CosmosReceiver: AccAddrs[0].String(), Orchestrator: OrchAddrs[0].String(),
				}
				batchClaim := types.MsgBatchSendToEthClaim{
					EventNonce: 1, EthBlockHeight: 1, BatchNonce: 1,
					TokenContract: contract.GetAddress().Hex(), Orchestrator: OrchAddrs[0].String(),
				}
				var claim types.EthereumClaim = &depositClaim
				if kind != deposit {
					claim = &batchClaim
					keeper.StoreBatch(ctx, types.InternalOutgoingTxBatch{
						BatchNonce: 1, BatchTimeout: 100, TokenContract: *contract,
						Transactions: []*types.InternalOutgoingTransferTx{}, CosmosBlockCreated: uint64(ctx.BlockHeight()),
					})
				}
				for validator, orchestrator := range OrchAddrs {
					if kind == deposit {
						depositClaim.Orchestrator = orchestrator.String()
						_, err = server.SendToCosmosClaim(ctx, &depositClaim)
					} else {
						batchClaim.Orchestrator = orchestrator.String()
						_, err = server.BatchSendToEthClaim(ctx, &batchClaim)
					}
					if state == healthy {
						require.NoError(t, err)
						require.Equal(t, claim.GetEventNonce(), keeper.GetLastEventNonceByValidator(ctx, ValAddrs[validator]))
					} else {
						require.Error(t, err)
						require.Zero(t, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[validator]))
					}
				}
				hash, err := claim.ClaimHash()
				require.NoError(t, err)
				attestation := keeper.GetAttestation(ctx, claim.GetEventNonce(), hash)
				if state == healthy {
					require.NotNil(t, attestation)
					keeper.TryAttestation(ctx, attestation)
					require.True(t, keeper.GetAttestation(ctx, claim.GetEventNonce(), hash).Observed)
					require.Equal(t, claim.GetEventNonce(), keeper.GetLastObservedEventNonce(ctx))
				} else {
					require.Nil(t, attestation)
					require.Empty(t, keeper.GetMostRecentAttestations(ctx, 10))
					require.Zero(t, keeper.GetLastObservedEventNonce(ctx))
				}
				require.NoError(t, keeper.RequireBridgeActive(ctx))
				expectedReceiver, expectedModule := int64(0), int64(1000)
				if kind == deposit && state == healthy {
					expectedModule--
					expectedReceiver = 1
				}
				pool, err := input.DistKeeper.FeePool.Get(ctx)
				require.NoError(t, err)
				require.True(t, pool.CommunityPool.AmountOf(metadata.Base).IsZero())
				require.Equal(t, sdk.NewInt64Coin(metadata.Base, expectedReceiver), input.BankKeeper.GetBalance(ctx, AccAddrs[0], metadata.Base))
				require.Equal(t, sdk.NewInt64Coin(metadata.Base, expectedModule), input.BankKeeper.GetBalance(ctx, input.AccountKeeper.GetModuleAddress(types.ModuleName), metadata.Base))
				require.Equal(t, sdk.NewInt64Coin(metadata.Base, 1000), input.BankKeeper.GetSupply(ctx, metadata.Base))
				if kind != deposit {
					if state != healthy {
						require.NotNil(t, keeper.GetOutgoingTXBatch(ctx, *contract, batchClaim.BatchNonce))
					} else {
						require.Nil(t, keeper.GetOutgoingTXBatch(ctx, *contract, batchClaim.BatchNonce))
					}
				}
			})
		}
	}
}

// requireDeployRejectedAtExecution checks that a stateful-invalid ERC20 deployment cannot stop the
// oracle: every validator can vote on it, it is observed, the handler rejects it with wantError and
// the cosmos-originated mappings are left untouched.
func requireDeployRejectedAtExecution(t *testing.T, input TestInput, ctx sdk.Context, claim types.MsgERC20DeployedClaim, wantError string) {
	t.Helper()
	keeper := input.GravityKeeper
	server := msgServer{keeper}
	contract, err := types.NewEthAddress(claim.TokenContract)
	require.NoError(t, err)
	existingContract, hadContract := keeper.getCosmosOriginatedERC20ForDenom(ctx, claim.CosmosDenom)
	existingDenom, hadDenom := keeper.getCosmosOriginatedDenomForERC20(ctx, *contract)

	executionCtx, _ := ctx.CacheContext()
	var emptyAttestation types.Attestation
	require.ErrorContains(t, keeper.AttestationHandler.Handle(executionCtx, emptyAttestation, &claim), wantError)

	for validator, orchestrator := range OrchAddrs {
		claim.Orchestrator = orchestrator.String()
		_, err = server.ERC20DeployedClaim(ctx, &claim)
		require.NoError(t, err)
		require.Equal(t, claim.EventNonce, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[validator]))
	}
	hash, err := claim.ClaimHash()
	require.NoError(t, err)
	keeper.TryAttestation(ctx, keeper.GetAttestation(ctx, claim.EventNonce, hash))
	require.True(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Observed)
	require.Equal(t, claim.EventNonce, keeper.GetLastObservedEventNonce(ctx))

	mappedContract, hasContract := keeper.getCosmosOriginatedERC20ForDenom(ctx, claim.CosmosDenom)
	mappedDenom, hasDenom := keeper.getCosmosOriginatedDenomForERC20(ctx, *contract)
	require.Equal(t, hadContract, hasContract)
	require.Equal(t, existingContract, mappedContract)
	require.Equal(t, hadDenom, hasDenom)
	require.Equal(t, existingDenom, mappedDenom)
	require.NoError(t, keeper.RequireBridgeActive(ctx))
}

// TestERC20DeployedClaimMetadataDrift verifies that a deployment for a cosmos-originated denom
// whose bank module metadata has drifted from the governance-approved CosmosBridgeableTokens
// entry is rejected at execution (the "SECURITY VIOLATION" branch in assertMetadataWhitelisted)
// without halting the oracle.
// nolint: exhaustruct
func TestERC20DeployedClaimMetadataDrift(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	cosmosTokenDenom := "udrifterc20"
	originalMeta := minMeta(cosmosTokenDenom)
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
	input.GravityKeeper.SetCosmosBridgeableToken(ctx, originalMeta)

	driftedMeta := originalMeta
	driftedMeta.Name = driftedMetaName
	input.BankKeeper.SetDenomMetaData(ctx, driftedMeta)

	requireDeployRejectedAtExecution(t, input, ctx, types.MsgERC20DeployedClaim{
		EventNonce:     1,
		EthBlockHeight: 1,
		CosmosDenom:    cosmosTokenDenom,
		TokenContract:  "0xD3d86991c6218b36c1d19D4a2e9Eb0cE3606eB55",
		Name:           cosmosTokenDenom,
		Symbol:         cosmosTokenDenom,
		Decimals:       0,
	}, "SECURITY VIOLATION")

	// Restore bank metadata so the deferred invariant assertion does not fail
	input.BankKeeper.SetDenomMetaData(ctx, originalMeta)
}

// TestERC20DeployedClaimMetadataMissing verifies that a deployment for a cosmos-originated denom
// that has a CosmosBridgeableTokens entry but no bank module metadata is rejected at execution
// without halting the oracle.
// The invariant assertion is intentionally skipped: a missing bank metadata entry for an
// allowlisted denom is itself flagged by the CosmosBridgeableTokens invariant.
// nolint: exhaustruct
func TestERC20DeployedClaimMetadataMissing(t *testing.T) {
	input, ctx := SetupFiveValChain(t)

	cosmosTokenDenom := "umissingerc20"
	input.GravityKeeper.SetCosmosBridgeableToken(ctx, minMeta(cosmosTokenDenom))
	_, found := input.BankKeeper.GetDenomMetaData(ctx, cosmosTokenDenom)
	require.False(t, found, "test setup requires no bank metadata to exist for the denom")

	requireDeployRejectedAtExecution(t, input, ctx, types.MsgERC20DeployedClaim{
		EventNonce:     1,
		EthBlockHeight: 1,
		CosmosDenom:    cosmosTokenDenom,
		TokenContract:  "0xE4e86991c6218b36c1d19D4a2e9Eb0cE3606eB44",
		Name:           cosmosTokenDenom,
		Symbol:         cosmosTokenDenom,
		Decimals:       0,
	}, "bank metadata")
}

func TestERC20DeployedClaimLateVote(t *testing.T) {
	for _, test := range []struct {
		name  string
		prune bool
	}{
		{"retained", false},
		{"pruned", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			input, ctx := SetupFiveValChain(t)
			defer input.AssertInvariants()
			keeper := input.GravityKeeper
			server := msgServer{keeper}
			metadata := minMeta("ucatchup")
			keeper.SetLastEventNonceByValidator(ctx, ValAddrs[4], 0)
			input.BankKeeper.SetDenomMetaData(ctx, metadata)
			keeper.SetCosmosBridgeableToken(ctx, metadata)
			contract, err := types.NewEthAddress("0x1234567890123456789012345678901234567890")
			require.NoError(t, err)
			claim := types.MsgERC20DeployedClaim{
				EventNonce: 1, EthBlockHeight: 1, CosmosDenom: metadata.Base,
				TokenContract: contract.GetAddress().Hex(), Name: metadata.Name,
				Symbol: metadata.Symbol, Decimals: 0, Orchestrator: OrchAddrs[0].String(),
			}
			hash, err := claim.ClaimHash()
			require.NoError(t, err)

			for _, orchestrator := range OrchAddrs[:4] {
				claim.Orchestrator = orchestrator.String()
				_, err = server.ERC20DeployedClaim(ctx, &claim)
				require.NoError(t, err)
			}
			attestation := keeper.GetAttestation(ctx, claim.EventNonce, hash)
			require.NotNil(t, attestation)
			require.False(t, attestation.Observed)
			keeper.TryAttestation(ctx, attestation)
			require.True(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Observed)
			denom, exists := keeper.getCosmosOriginatedDenomForERC20(ctx, *contract)
			require.True(t, exists)
			require.Equal(t, metadata.Base, denom)

			claim.Orchestrator = OrchAddrs[4].String()
			newDeployment := claim
			newDeployment.EventNonce = 2
			newDeployment.Orchestrator = OrchAddrs[0].String()
			_, err = server.ERC20DeployedClaim(ctx, &newDeployment)
			require.NoError(t, err)
			require.Equal(t, newDeployment.EventNonce, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[0]))
			executionCtx, _ := ctx.CacheContext()
			require.ErrorContains(t, keeper.AttestationHandler.Handle(executionCtx, *attestation, &newDeployment), "already exists for denom")
			require.Len(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Votes, 4)

			metadata.Name = "Updated token"
			input.BankKeeper.SetDenomMetaData(ctx, metadata)
			keeper.SetCosmosBridgeableToken(ctx, metadata)
			lastObservedNonce := claim.EventNonce
			if test.prune {
				lastObservedNonce = 1002
				keeper.setLastObservedEventNonce(ctx, lastObservedNonce)
				keeper.DeleteAttestation(ctx, *attestation)
				require.Nil(t, keeper.GetAttestation(ctx, claim.EventNonce, hash))
			}

			_, err = server.ERC20DeployedClaim(ctx, &claim)
			require.NoError(t, err)
			require.Equal(t, claim.EventNonce, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[4]))
			attestation = keeper.GetAttestation(ctx, claim.EventNonce, hash)
			require.NotNil(t, attestation)
			if test.prune {
				require.False(t, attestation.Observed)
				require.Equal(t, []string{ValAddrs[4].String()}, attestation.Votes)
			} else {
				require.True(t, attestation.Observed)
				require.Len(t, attestation.Votes, len(OrchAddrs))
				require.Contains(t, attestation.Votes, ValAddrs[4].String())
			}
			_, err = server.ERC20DeployedClaim(ctx, &claim)
			require.ErrorContains(t, err, "non contiguous event nonce")
			require.Equal(t, attestation, keeper.GetAttestation(ctx, claim.EventNonce, hash))

			_, err = server.BatchSendToEthClaim(ctx, &types.MsgBatchSendToEthClaim{
				EventNonce: 2, EthBlockHeight: 2, BatchNonce: 1,
				TokenContract: claim.TokenContract, Orchestrator: claim.Orchestrator,
			})
			require.NoError(t, err)
			require.Equal(t, uint64(2), keeper.GetLastEventNonceByValidator(ctx, ValAddrs[4]))
			require.Equal(t, lastObservedNonce, keeper.GetLastObservedEventNonce(ctx))
			mappedContract, exists := keeper.getCosmosOriginatedERC20ForDenom(ctx, metadata.Base)
			require.True(t, exists)
			require.Equal(t, contract, mappedContract)
			denom, exists = keeper.getCosmosOriginatedDenomForERC20(ctx, *contract)
			require.True(t, exists)
			require.Equal(t, metadata.Base, denom)
		})
	}
}

func TestERC20DeployedClaimProposedMappingValidation(t *testing.T) {
	for _, test := range []struct {
		name      string
		wantError string
	}{
		{"approved", ""},
		{"unapproved", "CosmosBridgeableTokens whitelist"},
		{"gravity denom", "collides with an eth-originated gravity denom"},
		{"gravity2 denom", "collides with an eth-originated gravity2 denom"},
		{"embedded address", "contains an embedded Ethereum address"},
		{"remapped", "remapped eth-originated set"},
		{"duplicate denom", "already exists for denom"},
		{"duplicate ERC20", "already mapped to denom"},
		{"name mismatch", "does not match denom name"},
		{"symbol mismatch", "does not match denom symbol"},
		{"decimals mismatch", "does not match denom decimals"},
		{"decimals overflow", "does not match denom decimals"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input, ctx := SetupFiveValChain(t)
			keeper := input.GravityKeeper
			server := msgServer{keeper}
			metadata := minMeta("uproposed")
			input.BankKeeper.SetDenomMetaData(ctx, metadata)
			keeper.SetCosmosBridgeableToken(ctx, metadata)
			contract, err := types.NewEthAddress("0xD3d86991c6218b36c1d19D4a2e9Eb0cE3606eB55")
			require.NoError(t, err)
			claim := types.MsgERC20DeployedClaim{
				EventNonce: 1, EthBlockHeight: 1, CosmosDenom: metadata.Base,
				TokenContract: contract.GetAddress().Hex(), Name: metadata.Name,
				Symbol: metadata.Symbol, Decimals: 0, Orchestrator: OrchAddrs[0].String(),
			}

			switch test.name {
			case "unapproved":
				keeper.DeleteCosmosBridgeableToken(ctx, metadata.Base)
			case "gravity denom":
				claim.CosmosDenom = types.GravityDenom(*contract)
			case "gravity2 denom":
				claim.CosmosDenom = types.Gravity2Denom(*contract)
			case "embedded address":
				claim.CosmosDenom = "foo" + contract.GetAddress().Hex()
			case "remapped":
				keeper.SetRemappedERC20(ctx, *contract)
			case "duplicate denom":
				otherContract, err := types.NewEthAddress("0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5")
				require.NoError(t, err)
				require.NoError(t, keeper.setCosmosOriginatedMapping(ctx, metadata.Base, *otherContract))
			case "duplicate ERC20":
				otherMetadata := minMeta("uother")
				input.BankKeeper.SetDenomMetaData(ctx, otherMetadata)
				keeper.SetCosmosBridgeableToken(ctx, otherMetadata)
				require.NoError(t, keeper.setCosmosOriginatedMapping(ctx, otherMetadata.Base, *contract))
			case "name mismatch":
				claim.Name += "different"
			case "symbol mismatch":
				claim.Symbol += "different"
			case "decimals mismatch":
				claim.Decimals = 1
			case "decimals overflow":
				claim.Decimals = 1 << 32
			}

			require.NoError(t, claim.ValidateBasic())
			if test.wantError != "" {
				requireDeployRejectedAtExecution(t, input, ctx, claim, test.wantError)
				return
			}

			hash, err := claim.ClaimHash()
			require.NoError(t, err)
			for validator, orchestrator := range OrchAddrs[:4] {
				claim.Orchestrator = orchestrator.String()
				_, err = server.ERC20DeployedClaim(ctx, &claim)
				require.NoError(t, err)
				require.Equal(t, claim.EventNonce, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[validator]))
			}
			attestation := keeper.GetAttestation(ctx, claim.EventNonce, hash)
			require.NotNil(t, attestation)
			require.False(t, attestation.Observed)
			keeper.TryAttestation(ctx, attestation)
			require.True(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Observed)
			require.Equal(t, claim.EventNonce, keeper.GetLastObservedEventNonce(ctx))
			mappedContract, hasContract := keeper.getCosmosOriginatedERC20ForDenom(ctx, claim.CosmosDenom)
			mappedDenom, hasDenom := keeper.getCosmosOriginatedDenomForERC20(ctx, *contract)
			require.True(t, hasContract)
			require.Equal(t, contract, mappedContract)
			require.True(t, hasDenom)
			require.Equal(t, metadata.Base, mappedDenom)
			require.NoError(t, keeper.RequireBridgeActive(ctx))
		})
	}
}

func TestERC20DeployedNoopProgressesOracle(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer input.AssertInvariants()
	keeper := input.GravityKeeper
	server := msgServer{keeper}
	contract, err := types.NewEthAddress(testTokenContract)
	require.NoError(t, err)
	claim := types.MsgERC20DeployedClaim{
		EventNonce: 1, EthBlockHeight: 1, CosmosDenom: types.GravityDenom(*contract),
		TokenContract: contract.GetAddress().Hex(), Name: "", Symbol: "", Decimals: 0,
		Orchestrator: OrchAddrs[0].String(),
	}
	require.NoError(t, claim.ValidateBasic())
	require.NoError(t, types.ValidateClaimFieldLengths(&claim))
	var emptyAttestation types.Attestation
	executionCtx, _ := ctx.CacheContext()
	require.NoError(t, keeper.AttestationHandler.Handle(executionCtx, emptyAttestation, &claim))
	require.Empty(t, executionCtx.EventManager().Events())
	_, hasMapping := keeper.getCosmosOriginatedDenomForERC20(executionCtx, *contract)
	require.False(t, hasMapping)
	_, hasMapping = keeper.getCosmosOriginatedERC20ForDenom(executionCtx, claim.CosmosDenom)
	require.False(t, hasMapping)

	for _, orchestrator := range OrchAddrs[:4] {
		claim.Orchestrator = orchestrator.String()
		_, err = server.ERC20DeployedClaim(ctx, &claim)
		require.NoError(t, err)
	}
	hash, err := claim.ClaimHash()
	require.NoError(t, err)
	attestation := keeper.GetAttestation(ctx, claim.EventNonce, hash)
	require.NotNil(t, attestation)
	require.False(t, attestation.Observed)
	keeper.TryAttestation(ctx, attestation)
	require.True(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Observed)
	require.Equal(t, claim.EventNonce, keeper.GetLastObservedEventNonce(ctx))
	_, hasMapping = keeper.getCosmosOriginatedDenomForERC20(ctx, *contract)
	require.False(t, hasMapping)
	_, hasMapping = keeper.getCosmosOriginatedERC20ForDenom(ctx, claim.CosmosDenom)
	require.False(t, hasMapping)
	require.True(t, input.BankKeeper.GetSupply(ctx, claim.CosmosDenom).IsZero())
	_, hasMetadata := input.BankKeeper.GetDenomMetaData(ctx, claim.CosmosDenom)
	require.False(t, hasMetadata)

	claim.Orchestrator = OrchAddrs[4].String()
	_, err = server.ERC20DeployedClaim(ctx, &claim)
	require.NoError(t, err)
	require.Len(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Votes, len(OrchAddrs))
	_, err = server.ERC20DeployedClaim(ctx, &claim)
	require.ErrorContains(t, err, "non contiguous event nonce")

	deposit := types.MsgSendToCosmosClaim{
		EventNonce: 2, EthBlockHeight: 2, TokenContract: claim.TokenContract,
		Amount: sdkmath.NewInt(7), EthereumSender: EthAddrs[0].String(),
		CosmosReceiver: AccAddrs[0].String(), Orchestrator: OrchAddrs[0].String(),
	}
	for validator, orchestrator := range OrchAddrs {
		deposit.Orchestrator = orchestrator.String()
		_, err = server.SendToCosmosClaim(ctx, &deposit)
		require.NoError(t, err)
		require.Equal(t, deposit.EventNonce, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[validator]))
	}
	depositHash, err := deposit.ClaimHash()
	require.NoError(t, err)
	keeper.TryAttestation(ctx, keeper.GetAttestation(ctx, deposit.EventNonce, depositHash))
	require.Equal(t, deposit.EventNonce, keeper.GetLastObservedEventNonce(ctx))
	require.Equal(t, sdk.NewCoin(claim.CosmosDenom, deposit.Amount), input.BankKeeper.GetBalance(ctx, AccAddrs[0], claim.CosmosDenom))
	require.NoError(t, keeper.RequireBridgeActive(ctx))
}

func TestERC20DeployedNoopPreservesExistingAsset(t *testing.T) {
	for _, remapped := range []bool{false, true} {
		t.Run(fmt.Sprintf("remapped=%t", remapped), func(t *testing.T) {
			input, ctx := SetupFiveValChain(t)
			defer input.AssertInvariants()
			keeper := input.GravityKeeper
			server := msgServer{keeper}
			contract, err := types.NewEthAddress(testTokenContract)
			require.NoError(t, err)
			denom := "unoop"
			if remapped {
				keeper.SetRemappedERC20(ctx, *contract)
				denom = types.Gravity2Denom(*contract)
			} else {
				metadata := minMeta(denom)
				input.BankKeeper.SetDenomMetaData(ctx, metadata)
				keeper.SetCosmosBridgeableToken(ctx, metadata)
				require.NoError(t, keeper.setCosmosOriginatedMapping(ctx, denom, *contract))
			}
			balance := sdk.NewInt64Coin(denom, 17)
			require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, sdk.NewCoins(balance)))
			require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, AccAddrs[0], sdk.NewCoins(balance)))
			originBefore, err := keeper.ClassifyERC20(ctx, *contract)
			require.NoError(t, err)
			metadataBefore, hadMetadata := input.BankKeeper.GetDenomMetaData(ctx, denom)
			claim := types.MsgERC20DeployedClaim{
				EventNonce: 1, EthBlockHeight: 1, CosmosDenom: types.GravityDenom(*contract),
				TokenContract: contract.GetAddress().Hex(), Name: "", Symbol: "", Decimals: 0,
				Orchestrator: OrchAddrs[0].String(),
			}
			for _, orchestrator := range OrchAddrs {
				claim.Orchestrator = orchestrator.String()
				_, err = server.ERC20DeployedClaim(ctx, &claim)
				require.NoError(t, err)
			}
			hash, err := claim.ClaimHash()
			require.NoError(t, err)
			keeper.TryAttestation(ctx, keeper.GetAttestation(ctx, claim.EventNonce, hash))
			require.True(t, keeper.GetAttestation(ctx, claim.EventNonce, hash).Observed)
			originAfter, err := keeper.ClassifyERC20(ctx, *contract)
			require.NoError(t, err)
			require.Equal(t, originBefore, originAfter)
			metadataAfter, hasMetadata := input.BankKeeper.GetDenomMetaData(ctx, denom)
			require.Equal(t, hadMetadata, hasMetadata)
			require.Equal(t, metadataBefore, metadataAfter)
			require.Equal(t, balance, input.BankKeeper.GetBalance(ctx, AccAddrs[0], denom))
			require.Equal(t, balance, input.BankKeeper.GetSupply(ctx, denom))
			require.Empty(t, input.BankKeeper.GetAllBalances(ctx, input.AccountKeeper.GetModuleAddress(types.ModuleName)))
			require.NoError(t, keeper.RequireBridgeActive(ctx))
		})
	}
}

func TestERC20DeployedNoopNearMissesRejected(t *testing.T) {
	for _, field := range []string{
		"name", "symbol", "decimals", "denom", "other contract denom", "gravity2 denom",
		"lowercase denom", "lowercase contract", "invalid contract", "separator", "oversized name",
	} {
		t.Run(field, func(t *testing.T) {
			input, ctx := SetupFiveValChain(t)
			defer input.AssertInvariants()
			keeper := input.GravityKeeper
			server := msgServer{keeper}
			contract, err := types.NewEthAddress(testTokenContract)
			require.NoError(t, err)
			claim := types.MsgERC20DeployedClaim{
				EventNonce: 1, EthBlockHeight: 1, CosmosDenom: types.GravityDenom(*contract),
				TokenContract: contract.GetAddress().Hex(), Name: "", Symbol: "", Decimals: 0,
				Orchestrator: OrchAddrs[0].String(),
			}
			switch field {
			case "name":
				claim.Name = "Token"
			case "symbol":
				claim.Symbol = "TOKEN"
			case "decimals":
				claim.Decimals = 1
			case "denom":
				claim.CosmosDenom = ""
			case "other contract denom":
				claim.CosmosDenom = "gravity" + EthAddrs[0].Hex()
			case "gravity2 denom":
				claim.CosmosDenom = types.Gravity2Denom(*contract)
			case "lowercase denom":
				claim.CosmosDenom = strings.ToLower(claim.CosmosDenom)
			case "lowercase contract":
				claim.TokenContract = strings.ToLower(claim.TokenContract)
			case "invalid contract":
				claim.TokenContract = "invalid"
			case "separator":
				claim.Name = types.AttestationSeparator
			case "oversized name":
				claim.Name = strings.Repeat("x", types.MaxTokenNameLength+1)
			}
			// Near misses that are well formed can only be rejected against chain state, which must
			// happen at execution so that a permissionless deployERC20 cannot halt the oracle.
			if wantError, ok := map[string]string{
				"name":                 "collides with an eth-originated gravity denom",
				"symbol":               "collides with an eth-originated gravity denom",
				"decimals":             "collides with an eth-originated gravity denom",
				"other contract denom": "collides with an eth-originated gravity denom",
				"gravity2 denom":       "collides with an eth-originated gravity2 denom",
				"lowercase contract":   "collides with an eth-originated gravity denom",
			}[field]; ok {
				requireDeployRejectedAtExecution(t, input, ctx, claim, wantError)
				return
			}
			_, err = server.ERC20DeployedClaim(ctx, &claim)
			require.Error(t, err)
			var attestation types.Attestation
			require.Error(t, keeper.AttestationHandler.Handle(ctx, attestation, &claim))
			require.Empty(t, keeper.GetMostRecentAttestations(ctx, 10))
			require.Zero(t, keeper.GetLastEventNonceByValidator(ctx, ValAddrs[0]))
			require.Zero(t, keeper.GetLastObservedEventNonce(ctx))
		})
	}
}

func TestERC20DeployedNoopAdmissionGates(t *testing.T) {
	for _, state := range []string{"paused", "unauthorized", "noncontiguous", "unapproved", "drift", "broken mapping", "voucher metadata"} {
		t.Run(state, func(t *testing.T) {
			input, ctx := SetupFiveValChain(t)
			keeper := input.GravityKeeper
			server := msgServer{keeper}
			contract, err := types.NewEthAddress(testTokenContract)
			require.NoError(t, err)
			claim := types.MsgERC20DeployedClaim{
				EventNonce: 1, EthBlockHeight: 1, CosmosDenom: types.GravityDenom(*contract),
				TokenContract: contract.GetAddress().Hex(), Name: "", Symbol: "", Decimals: 0,
				Orchestrator: OrchAddrs[0].String(),
			}
			metadata := minMeta("unoop")
			switch state {
			case "paused":
				keeper.PauseBridge(ctx, "test")
			case "unauthorized":
				claim.Orchestrator = AccAddrs[0].String()
			case "noncontiguous":
				claim.EventNonce = 2
			case "unapproved", "drift", "broken mapping":
				require.NoError(t, keeper.setCosmosOriginatedMapping(ctx, metadata.Base, *contract))
				input.BankKeeper.SetDenomMetaData(ctx, metadata)
				keeper.SetCosmosBridgeableToken(ctx, metadata)
				switch state {
				case "unapproved":
					keeper.DeleteCosmosBridgeableToken(ctx, metadata.Base)
				case "drift":
					metadata.Name = driftedMetaName
					input.BankKeeper.SetDenomMetaData(ctx, metadata)
				default:
					ctx.KVStore(keeper.storeKey).Delete(types.GetDenomToERC20Key(metadata.Base))
				}
			case "voucher metadata":
				input.BankKeeper.SetDenomMetaData(ctx, minMeta(claim.CosmosDenom))
			}
			require.True(t, isERC20DeployedNoop(claim, *contract))
			_, err = server.ERC20DeployedClaim(ctx, &claim)
			require.Error(t, err)
			require.Empty(t, keeper.GetMostRecentAttestations(ctx, 10))
			for _, validator := range ValAddrs {
				require.Zero(t, keeper.GetLastEventNonceByValidator(ctx, validator))
			}
			require.Zero(t, keeper.GetLastObservedEventNonce(ctx))
		})
	}
}

func TestERC20DeployedClaimForgedFirstVoteNotObserved(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer input.AssertInvariants()
	keeper := input.GravityKeeper
	server := msgServer{keeper}
	metadata := minMeta("uquorum")
	input.BankKeeper.SetDenomMetaData(ctx, metadata)
	keeper.SetCosmosBridgeableToken(ctx, metadata)
	deployedContract, err := types.NewEthAddress("0xD3d86991c6218b36c1d19D4a2e9Eb0cE3606eB55")
	require.NoError(t, err)
	nativeContract, err := types.NewEthAddress("0x1234567890123456789012345678901234567890")
	require.NoError(t, err)
	nativeCoin := sdk.NewInt64Coin(types.GravityDenom(*nativeContract), 100)
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, sdk.NewCoins(nativeCoin)))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, AccAddrs[0], sdk.NewCoins(nativeCoin)))
	honest := types.MsgERC20DeployedClaim{
		EventNonce: 1, EthBlockHeight: 1, CosmosDenom: metadata.Base,
		TokenContract: deployedContract.GetAddress().Hex(), Name: metadata.Name,
		Symbol: metadata.Symbol, Decimals: 0, Orchestrator: OrchAddrs[1].String(),
	}
	forged := honest
	forged.Orchestrator = OrchAddrs[0].String()
	forged.CosmosDenom = "uforged"
	forged.TokenContract = nativeContract.GetAddress().Hex()
	require.NoError(t, honest.ValidateBasic())
	require.NoError(t, forged.ValidateBasic())
	honestHash, err := honest.ClaimHash()
	require.NoError(t, err)
	forgedHash, err := forged.ClaimHash()
	require.NoError(t, err)
	require.NotEqual(t, honestHash, forgedHash)
	// A forged deployment is not rejected at submission, it simply records a lone vote on its own
	// attestation that can never reach quorum against the honest validators.
	_, err = server.ERC20DeployedClaim(ctx, &forged)
	require.NoError(t, err)
	require.Len(t, keeper.GetAttestation(ctx, forged.EventNonce, forgedHash).Votes, 1)

	for _, orchestrator := range OrchAddrs[1:] {
		honest.Orchestrator = orchestrator.String()
		_, err = server.ERC20DeployedClaim(ctx, &honest)
		require.NoError(t, err)
	}
	for _, attestation := range keeper.GetMostRecentAttestations(ctx, 10) {
		keeper.TryAttestation(ctx, &attestation)
	}
	require.False(t, keeper.GetAttestation(ctx, forged.EventNonce, forgedHash).Observed)
	honestAttestation := keeper.GetAttestation(ctx, honest.EventNonce, honestHash)
	require.Len(t, honestAttestation.Votes, len(OrchAddrs)-1)
	require.True(t, honestAttestation.Observed)
	mappedContract, exists := keeper.getCosmosOriginatedERC20ForDenom(ctx, metadata.Base)
	require.True(t, exists)
	require.Equal(t, deployedContract, mappedContract)
	_, exists = keeper.getCosmosOriginatedERC20ForDenom(ctx, forged.CosmosDenom)
	require.False(t, exists)
	_, exists = keeper.getCosmosOriginatedDenomForERC20(ctx, *nativeContract)
	require.False(t, exists)
	require.Equal(t, nativeCoin, input.BankKeeper.GetBalance(ctx, AccAddrs[0], nativeCoin.Denom))

	deposit := types.MsgSendToCosmosClaim{
		EventNonce: 2, EthBlockHeight: 2, TokenContract: nativeContract.GetAddress().Hex(),
		Amount: sdkmath.NewInt(7), EthereumSender: EthAddrs[0].String(),
		CosmosReceiver: AccAddrs[0].String(), Orchestrator: OrchAddrs[0].String(),
	}
	for _, orchestrator := range OrchAddrs {
		deposit.Orchestrator = orchestrator.String()
		_, err = server.SendToCosmosClaim(ctx, &deposit)
		require.NoError(t, err)
	}
	depositHash, err := deposit.ClaimHash()
	require.NoError(t, err)
	keeper.TryAttestation(ctx, keeper.GetAttestation(ctx, deposit.EventNonce, depositHash))
	require.Equal(t, deposit.EventNonce, keeper.GetLastObservedEventNonce(ctx))
	require.Equal(t, nativeCoin.AddAmount(deposit.Amount), input.BankKeeper.GetBalance(ctx, AccAddrs[0], nativeCoin.Denom))
	require.NoError(t, keeper.RequireBridgeActive(ctx))
}

// TestRequestBatchCosmosBridgeableTokensAllowlist verifies that RequestBatch enforces the
// CosmosBridgeableTokens allowlist for Cosmos-originated assets.
// nolint: exhaustruct
func TestRequestBatchCosmosBridgeableTokensAllowlist(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper
	sender := AccAddrs[0]

	// Register a cosmos-originated denom <-> ERC20 mapping
	cosmosTokenDenom := "uatom"
	//nolint: goconst
	cosmosTokenContract := "0x0bc529c00c6401aef6d220be8c6ea1667f6ad93e"
	cosmosTokenContractAddr, err := types.NewEthAddress(cosmosTokenContract)
	require.NoError(t, err)
	err = gk.setCosmosOriginatedMapping(ctx, cosmosTokenDenom, *cosmosTokenContractAddr)
	require.NoError(t, err)

	// Ensure the allowlist is empty
	require.Empty(t, gk.GetAllCosmosBridgeableTokens(ctx))

	// RequestBatch for a cosmos-originated token not on the allowlist must be rejected
	_, err = sv.RequestBatch(ctx, &types.MsgRequestBatch{
		Sender: sender.String(),
		Denom:  cosmosTokenDenom,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "CosmosBridgeableTokens whitelist")

	// Add to allowlist — now it should pass the allowlist check
	// (will fail later due to no txs in pool, but that's fine — we're testing the gate)
	atomMeta := minMeta(cosmosTokenDenom)
	gk.SetCosmosBridgeableToken(ctx, atomMeta)
	input.BankKeeper.SetDenomMetaData(ctx, atomMeta)

	_, err = sv.RequestBatch(ctx, &types.MsgRequestBatch{
		Sender: sender.String(),
		Denom:  cosmosTokenDenom,
	})
	// Should no longer fail with allowlist error (may fail with "no txs in pool" or similar)
	if err != nil {
		require.NotContains(t, err.Error(), "CosmosBridgeableTokens whitelist")
	}
}

// TestSetCosmosBridgeableTokensProposal verifies that MsgSetCosmosBridgeableTokensProposal
// correctly sets, validates, and rejects invalid CosmosBridgeableTokens entries.
// nolint: exhaustruct
func TestSetCosmosBridgeableTokensProposal(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	// ── Valid SET: add two new entries ─────────────────────────────────────────────
	setEntries := []banktypes.Metadata{minMeta("uatom"), minMeta("uosmo")}

	// mint supply for SetCosmosBridgeableTokensProposal
	supplyCoins := sdk.NewCoins(sdk.NewInt64Coin("uatom", 1000), sdk.NewInt64Coin("uosmo", 1000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, supplyCoins))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, AccAddrs[0], supplyCoins))

	_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Add uatom and uosmo",
			Description: "test",
			Metadatas:   setEntries,
		},
	})
	require.NoError(t, err)

	require.ElementsMatch(t, setEntries, input.GravityKeeper.GetAllCosmosBridgeableTokens(ctx))

	// SET must also have overwritten the bank keeper's metadata for each denom
	for _, m := range setEntries {
		bankMeta, found := input.BankKeeper.GetDenomMetaData(ctx, m.Base)
		require.True(t, found)
		require.True(t, metadataEqual(m, bankMeta))
	}

	// ── Invalid SET: gravity-prefixed denom ───────────────────────────────────────
	badEntries := []banktypes.Metadata{minMeta("gravity0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5")}
	_, err = sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Invalid",
			Description: "test",
			Metadatas:   badEntries,
		},
	})
	require.Error(t, err, "gravity-prefixed denom must be rejected")

	// ── Invalid SET: duplicate base denoms ────────────────────────────────────────
	dupEntries := []banktypes.Metadata{minMeta("uperson"), minMeta("uperson")}
	_, err = sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Invalid",
			Description: "test",
			Metadatas:   dupEntries,
		},
	})
	require.Error(t, err, "duplicate base denoms must be rejected")

	// ── Invalid: wrong authority ───────────────────────────────────────────────────
	_, err = sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: AccAddrs[0].String(),
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Invalid authority",
			Description: "test",
			Metadatas:   setEntries,
		},
	})
	require.Error(t, err, "non-gov authority must be rejected")
}

// TestDeleteCosmosBridgeableTokensProposal verifies that
// MsgDeleteCosmosBridgeableTokensProposal correctly removes, validates, and rejects invalid
// CosmosBridgeableTokens entries.
// nolint: exhaustruct
func TestDeleteCosmosBridgeableTokensProposal(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	// ── Setup: add two entries so we have something to remove ────────────────────
	setEntries := []banktypes.Metadata{minMeta("uatom"), minMeta("uosmo")}

	supplyCoins := sdk.NewCoins(sdk.NewInt64Coin("uatom", 1000), sdk.NewInt64Coin("uosmo", 1000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, supplyCoins))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, AccAddrs[0], supplyCoins))

	_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Add uatom and uosmo",
			Description: "test",
			Metadatas:   setEntries,
		},
	})
	require.NoError(t, err)

	// ── Valid DELETE: remove one entry ────────────────────────────────────────────
	_, err = sv.DeleteCosmosBridgeableTokensProposal(ctx, &typesv2.MsgDeleteCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.DeleteCosmosBridgeableTokensProposal{
			Title:       "Remove uatom",
			Description: "test",
			Metadatas:   []banktypes.Metadata{minMeta("uatom")},
		},
	})
	require.NoError(t, err)

	require.Equal(t, []banktypes.Metadata{minMeta("uosmo")}, input.GravityKeeper.GetAllCosmosBridgeableTokens(ctx))

	// ── Invalid DELETE: denom not present ─────────────────────────────────────────
	_, err = sv.DeleteCosmosBridgeableTokensProposal(ctx, &typesv2.MsgDeleteCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.DeleteCosmosBridgeableTokensProposal{
			Title:       "Remove uatom again",
			Description: "test",
			Metadatas:   []banktypes.Metadata{minMeta("uatom")},
		},
	})
	require.Error(t, err, "removing a denom not on the allowlist must be rejected")

	// ── Invalid: wrong authority ───────────────────────────────────────────────────
	_, err = sv.DeleteCosmosBridgeableTokensProposal(ctx, &typesv2.MsgDeleteCosmosBridgeableTokensProposal{
		Authority: AccAddrs[0].String(),
		Proposal: &types.DeleteCosmosBridgeableTokensProposal{
			Title:       "Invalid authority",
			Description: "test",
			Metadatas:   []banktypes.Metadata{minMeta("uosmo")},
		},
	})
	require.Error(t, err, "non-gov authority must be rejected")
}

// TestSetCosmosBridgeableTokensProposal_BadDenom verifies that ValidateStrictDenom is enforced
// for SetCosmosBridgeableTokensProposal.
// nolint: exhaustruct
func TestSetCosmosBridgeableTokensProposal_BadDenom(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	badDenoms := []string{
		"",                       // empty
		strings.Repeat("a", 300), // oversized
		"bad" + types.AttestationSeparator + "denom",      // forbidden separator
		"ibc/notarealhash",                                // malformed ibc denom (wrong length)
		"ibc/" + strings.ToLower(strings.Repeat("a", 64)), // malformed ibc denom (lowercase hash)
	}

	for _, denom := range badDenoms {
		meta := minMeta(denom)
		_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
			Authority: govAddr,
			Proposal: &types.SetCosmosBridgeableTokensProposal{
				Title:       "Invalid",
				Description: "test",
				Metadatas:   []banktypes.Metadata{meta},
			},
		})
		require.Errorf(t, err, "SET of malformed denom %q must be rejected", denom)
	}
}

// TestDeleteCosmosBridgeableTokensProposal_MalformedDenom verifies that
// DeleteCosmosBridgeableTokensProposal does NOT enforce ValidateStrictDenom, so a
// malformed-looking entry that is somehow already on the allowlist can still be removed.
// nolint: exhaustruct
func TestDeleteCosmosBridgeableTokensProposal_MalformedDenom(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	malformedButListed := minMeta("bad" + types.AttestationSeparator + "denom")
	input.GravityKeeper.SetCosmosBridgeableToken(ctx, malformedButListed)

	_, err := sv.DeleteCosmosBridgeableTokensProposal(ctx, &typesv2.MsgDeleteCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.DeleteCosmosBridgeableTokensProposal{
			Title:       "Remove malformed entry",
			Description: "test",
			Metadatas:   []banktypes.Metadata{malformedButListed},
		},
	})
	require.NoError(t, err, "DELETE of a malformed-denom entry must succeed regardless of ValidateStrictDenom")
}

// TestSetCosmosBridgeableTokensProposal_Immutability verifies that once a Cosmos-originated
// ERC20 mapping exists for a denom, SET is rejected outright for that denom, even if the
// proposed metadata is byte-for-byte identical to what is already stored, mirroring the old
// IBCMetadataProposal's immutability rule.
// nolint: exhaustruct
func TestSetCosmosBridgeableTokensProposal_Immutability(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	// Invariant assertion is skipped: this test deliberately fakes a cosmos-originated ERC20
	// mapping via setCosmosOriginatedMappingUnchecked, which is not a fully consistent bridge
	// state and would trip unrelated invariants.

	sv := msgServer{input.GravityKeeper}
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	denom := "uatomlike"
	// Minted supply is transferred out of the gravity module account immediately so that
	// ModuleBalanceInvariant does not try to classify this plain Cosmos-side denom.
	supplyCoins := sdk.NewCoins(sdk.NewInt64Coin(denom, 1000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, supplyCoins))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, AccAddrs[0], supplyCoins))

	meta := minMeta(denom)

	// ── First-time SET of a brand-new denom succeeds ──────────────────────────────
	_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Add denom",
			Description: "test",
			Metadatas:   []banktypes.Metadata{meta},
		},
	})
	require.NoError(t, err)

	// ── Simulate an ERC20 deploy existing for this denom ─────────────────────────
	setCosmosOriginatedMappingUnchecked(ctx, input.GravityKeeper, denom, *badErc20)

	// ── SET with identical metadata must now be rejected: once an ERC20 mapping
	// ── exists, the denom is immutable, even for a no-op resubmission ────────────
	_, err = sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Re-set identical",
			Description: "test",
			Metadatas:   []banktypes.Metadata{meta},
		},
	})
	require.Error(t, err, "SET must be rejected for an already-bridged denom, even with identical metadata")

	// ── SET with different metadata must also fail once an ERC20 mapping exists ──
	changedMeta := meta
	changedMeta.Name = "Changed Name"
	changedMeta.Symbol = "CHANGED"
	_, err = sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Change metadata",
			Description: "test",
			Metadatas:   []banktypes.Metadata{changedMeta},
		},
	})
	require.Error(t, err, "changing metadata for a denom with an existing ERC20 mapping must be rejected")
}

// TestSetCosmosBridgeableTokensProposal_ZeroSupply verifies that SET requires non-zero on-chain
// supply for the denom (the handler's authoritative, non-bypassable check)
// nolint: exhaustruct
func TestSetCosmosBridgeableTokensProposal_ZeroSupply(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName).String()

	denom := "unosupply"
	meta := minMeta(denom)

	// ── SET of a denom with zero on-chain supply must fail ────────────────────────
	_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &typesv2.MsgSetCosmosBridgeableTokensProposal{
		Authority: govAddr,
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "Add zero-supply denom",
			Description: "test",
			Metadatas:   []banktypes.Metadata{meta},
		},
	})
	require.Error(t, err, "SET of a denom with zero on-chain supply must be rejected")
}

// TestMsgSetCosmosBridgeableTokensProposal_BadAuthority fuzzes the authority check for
// MsgSetCosmosBridgeableTokensProposal with a large number of random non-gov addresses,
// mirroring the historical TestMsgIBCMetadataProposal fuzz coverage (10,000 iterations).
// nolint: exhaustruct
func TestMsgSetCosmosBridgeableTokensProposal_BadAuthority(t *testing.T) {
	numFalseAuthorities := 10000

	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := input.GravityKeeper.GetAuthority()

	// Minted supply is transferred out of the gravity module account immediately so that
	// ModuleBalanceInvariant does not try to classify this plain Cosmos-side denom.
	supplyCoins := sdk.NewCoins(sdk.NewInt64Coin("ufuzz", 1000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, supplyCoins))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, AccAddrs[0], supplyCoins))

	msgProposal := typesv2.MsgSetCosmosBridgeableTokensProposal{
		Proposal: &types.SetCosmosBridgeableTokensProposal{
			Title:       "test",
			Description: "test",
			Metadatas:   []banktypes.Metadata{minMeta("ufuzz")},
		},
	}

	for range numFalseAuthorities {
		privKey := secp256k1.GenPrivKey()
		address := sdk.AccAddress(privKey.PubKey().Address())
		authority := address.String()
		if authority == govAddr {
			continue
		}

		msgProposal.Authority = authority
		_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &msgProposal)
		require.Contains(t, err.Error(), "invalid authority")
	}

	// Finally, perform a good test with the proper authority
	msgProposal.Authority = govAddr
	_, err := sv.SetCosmosBridgeableTokensProposal(ctx, &msgProposal)
	require.NoError(t, err)
}

// TestMsgDeleteCosmosBridgeableTokensProposal_BadAuthority fuzzes the authority check for
// MsgDeleteCosmosBridgeableTokensProposal with a large number of random non-gov addresses,
// mirroring the historical TestMsgIBCMetadataProposal fuzz coverage (10,000 iterations).
// nolint: exhaustruct
func TestMsgDeleteCosmosBridgeableTokensProposal_BadAuthority(t *testing.T) {
	numFalseAuthorities := 10000

	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	sv := msgServer{input.GravityKeeper}
	govAddr := input.GravityKeeper.GetAuthority()

	// Seed an entry so the eventual valid-authority DELETE at the end of this test succeeds.
	input.GravityKeeper.SetCosmosBridgeableToken(ctx, minMeta("ufuzz"))

	msgProposal := typesv2.MsgDeleteCosmosBridgeableTokensProposal{
		Proposal: &types.DeleteCosmosBridgeableTokensProposal{
			Title:       "test",
			Description: "test",
			Metadatas:   []banktypes.Metadata{minMeta("ufuzz")},
		},
	}

	for range numFalseAuthorities {
		privKey := secp256k1.GenPrivKey()
		address := sdk.AccAddress(privKey.PubKey().Address())
		authority := address.String()
		if authority == govAddr {
			continue
		}

		msgProposal.Authority = authority
		_, err := sv.DeleteCosmosBridgeableTokensProposal(ctx, &msgProposal)
		require.Contains(t, err.Error(), "invalid authority")
	}

	// Finally, perform a good test with the proper authority
	msgProposal.Authority = govAddr
	_, err := sv.DeleteCosmosBridgeableTokensProposal(ctx, &msgProposal)
	require.NoError(t, err)
}

// TestCosmosBridgeableTokensConsistencyCheck directly unit-tests the internal
// assertCosmosBridgeableTokensConsistent helper used by HandleCosmosBridgeableTokensProposal's
// post-execution verification (duplicate / ethereum-originated denom detection).
func TestCosmosBridgeableTokensConsistencyCheck(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	// Invariant assertion is intentionally skipped: this test seeds an invalid gravity-prefixed
	// CosmosBridgeableTokens entry directly into the store, bypassing the handler's own pre-write
	// checks, purely to exercise the standalone consistency helper.

	gk := input.GravityKeeper

	// A clean allowlist must pass.
	require.NoError(t, gk.assertCosmosBridgeableTokensConsistent(ctx))

	gk.SetCosmosBridgeableToken(ctx, minMeta("uatom"))
	require.NoError(t, gk.assertCosmosBridgeableTokensConsistent(ctx))

	// Directly seed a gravity-prefixed (ethereum-originated) denom, bypassing the handler.
	gk.SetCosmosBridgeableToken(ctx, minMeta("gravity0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5"))
	err := gk.assertCosmosBridgeableTokensConsistent(ctx)
	require.Error(t, err, "consistency check must reject a gravity-prefixed denom in the allowlist")
}

// TestRemappedTokenRoundTrip verifies the behavior of a remapped ERC20:
//
//  1. An Ethereum-originated token's gravity0x denom is usable for SendToEth
//
//  2. After SetRemappedERC20, ERC20ToDenomLookup returns the gravity2 denom.
//
//  3. DenomToERC20Lookup for the old gravity0x denom returns an error.
//
//  4. DenomToERC20Lookup for the new gravity20x denom succeeds.
//
//  5. EnsureCosmosBridgeable passes for both gravity0x and gravity20x (both are Ethereum-originated).
//
//  6. SendToEth with the old gravity0x denom fails (remapped error).
//
//  7. SendToEth with the new gravity20x denom succeeds.
//
//     This is primarily useful for upgrade logic testing since that is theo nly time tokens should be remapped
//     but it also touches the behavior for remapped tokens and verifies it.
//
// nolint: exhaustruct
func TestRemappedTokenRoundTrip(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	// We skip the deferred invariant assertion because the remap intentionally creates a state
	// where old gravity0x tokens remain in user wallets but are no longer bridgeable — the module
	// balance invariant would flag the discrepancy between denom lookup (now gravity2) and what's
	// physically held (gravity0x). The real recovery handler calls CancelAllOutgoingTxsForContract
	// before remapping; here we test the lookup/send logic in isolation.

	sv := msgServer{input.GravityKeeper}
	gk := input.GravityKeeper
	sender := AccAddrs[0]
	//nolint: goconst
	ethDest := "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7"

	// The ERC20 contract on Ethereum we'll remap
	//nolint: goconst
	tokenContract := "0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5"
	tokenAddr, err := types.NewEthAddress(tokenContract)
	require.NoError(t, err)

	oldDenom := types.GravityDenom(*tokenAddr)  // gravity0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5
	newDenom := types.Gravity2Denom(*tokenAddr) // gravity20x429881672B9AE42b8EbA0E26cD9C73711b891Ca5

	// ── Pre-remap: mint and fund user with old-style gravity0x voucher ──────────
	oldVouchers := sdk.NewCoins(sdk.NewInt64Coin(oldDenom, 10000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, oldVouchers))
	input.AccountKeeper.NewAccountWithAddress(ctx, sender)
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, sender, oldVouchers))

	// ── Pre-remap: ERC20ToDenomLookup returns gravity0x ──────────────────────────
	erc20Origin, err := gk.ClassifyERC20(ctx, *tokenAddr)
	require.NoError(t, err)
	require.Equal(t, types.AssetOriginEthereum, erc20Origin.Origin)
	require.Equal(t, oldDenom, erc20Origin.Denom)

	// ── Pre-remap: DenomToERC20Lookup for gravity0x works ────────────────────────
	denomOrigin, err := gk.ClassifyDenom(ctx, oldDenom)
	require.NoError(t, err)
	require.Equal(t, types.AssetOriginEthereum, denomOrigin.Origin)
	require.Equal(t, tokenAddr, denomOrigin.ERC20)

	// ── Pre-remap: SendToEth with gravity0x succeeds ─────────────────────────────
	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(oldDenom, 100),
		BridgeFee: sdk.NewInt64Coin(oldDenom, 1),
		ChainFee:  sdk.NewCoin(oldDenom, sdkmath.ZeroInt()),
	})
	require.NoError(t, err, "pre-remap SendToEth with gravity0x must succeed")

	// ── Cancel the outgoing tx before remapping (like recovery handler) ──────────
	// recovery.CancelAllOutgoingTxsForContract can't be imported here (it depends on this
	// keeper package, which would create an import cycle), so replicate its logic directly
	// against the public Keeper API instead.
	var batchNonces []uint64
	gk.IterateOutgoingTxBatches(ctx, func(_ []byte, batch types.InternalOutgoingTxBatch) bool {
		if batch.TokenContract.GetAddress() == tokenAddr.GetAddress() {
			batchNonces = append(batchNonces, batch.BatchNonce)
		}
		return false
	})
	for _, nonce := range batchNonces {
		require.NoError(t, gk.CancelOutgoingTXBatch(ctx, *tokenAddr, nonce))
	}
	gk.IterateUnbatchedTransactionsByContract(ctx, *tokenAddr, func(_ []byte, tx *types.InternalOutgoingTransferTx) bool {
		require.NoError(t, gk.RemoveFromOutgoingPoolAndRefund(ctx, tx.Id, tx.Sender))
		return false
	})

	// ══════════════════════════════════════════════════════════════════════════════
	// REMAP the token
	// ══════════════════════════════════════════════════════════════════════════════
	gk.SetRemappedERC20(ctx, *tokenAddr)

	// ── Post-remap: ERC20ToDenomLookup returns gravity2 denom ────────────────────
	erc20Origin, err = gk.ClassifyERC20(ctx, *tokenAddr)
	require.NoError(t, err)
	require.Equal(t, types.AssetOriginEthereum, erc20Origin.Origin)
	require.Equal(t, newDenom, erc20Origin.Denom, "after remap, ERC20ToDenomLookup must return gravity2 denom")

	// ── Post-remap: ClassifyDenom for the old gravity0x denom errors ────────────
	_, err = gk.ClassifyDenom(ctx, oldDenom)
	require.ErrorIs(t, err, types.ErrInvalid, "ClassifyDenom must error for the old gravity0x denom of a remapped ERC20")
	require.ErrorContains(t, err,
		fmt.Sprintf("ERC20 %s was remapped; new deposits use %s", tokenAddr.GetAddress().Hex(), newDenom))

	// ── Post-remap: DenomToERC20Lookup for new gravity20x succeeds ───────────────
	denomOrigin, err = gk.ClassifyDenom(ctx, newDenom)
	require.NoError(t, err)
	require.Equal(t, types.AssetOriginEthereum, denomOrigin.Origin)
	require.Equal(t, tokenAddr, denomOrigin.ERC20)

	// ── Post-remap: SendToEth with old gravity0x errors ──────────────────────────
	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(oldDenom, 100),
		BridgeFee: sdk.NewInt64Coin(oldDenom, 1),
		ChainFee:  sdk.NewCoin(oldDenom, sdkmath.ZeroInt()),
	})
	require.ErrorIs(t, err, types.ErrInvalid, "SendToEth must error for the old gravity0x denom of a remapped ERC20")
	require.ErrorContains(t, err,
		fmt.Sprintf("ERC20 %s was remapped; new deposits use %s", tokenAddr.GetAddress().Hex(), newDenom))

	// ── Post-remap: SendToEth with new gravity20x succeeds ───────────────────────
	// Fund the user with gravity2 vouchers (simulating a new deposit after remap)
	newVouchers := sdk.NewCoins(sdk.NewInt64Coin(newDenom, 10000))
	require.NoError(t, input.BankKeeper.MintCoins(ctx, types.ModuleName, newVouchers))
	require.NoError(t, input.BankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, sender, newVouchers))

	_, err = sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    sender.String(),
		EthDest:   ethDest,
		Amount:    sdk.NewInt64Coin(newDenom, 100),
		BridgeFee: sdk.NewInt64Coin(newDenom, 1),
		ChainFee:  sdk.NewCoin(newDenom, sdkmath.ZeroInt()),
	})
	require.NoError(t, err, "post-remap SendToEth with new gravity20x must succeed")

	// ── Post-remap: IsRemappedERC20 is queryable ─────────────────────────────────
	require.True(t, gk.IsRemappedERC20(ctx, *tokenAddr))

	// ── A different non-remapped token is unaffected ─────────────────────────────
	otherContract := "0xdAC17F958D2ee523a2206206994597C13D831ec7"
	otherAddr, err := types.NewEthAddress(otherContract)
	require.NoError(t, err)
	require.False(t, gk.IsRemappedERC20(ctx, *otherAddr))

	otherOrigin, err := gk.ClassifyERC20(ctx, *otherAddr)
	require.NoError(t, err)
	require.Equal(t, types.AssetOriginEthereum, otherOrigin.Origin)
	require.Equal(t, types.GravityDenom(*otherAddr), otherOrigin.Denom, "non-remapped token should still use gravity0x")
}

// TestDenomToERC20Lookup_Gravity2NotRemapped verifies that a gravity2 denom for a token
// that has NOT been remapped is rejected with a clear panic.
// nolint: exhaustruct
func TestDenomToERC20Lookup_Gravity2NotRemapped(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	gk := input.GravityKeeper

	// Token NOT marked as remapped
	//nolint: goconst
	tokenContract := "0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5"
	tokenAddr, err := types.NewEthAddress(tokenContract)
	require.NoError(t, err)
	require.False(t, gk.IsRemappedERC20(ctx, *tokenAddr))

	// Trying to use gravity2 denom for a non-remapped token must error
	gravity2Denom := types.Gravity2Denom(*tokenAddr)
	_, err = gk.ClassifyDenom(ctx, gravity2Denom)
	require.ErrorIs(t, err, types.ErrInvalid, "ClassifyDenom must error for a gravity2 denom of a non-remapped ERC20")
	require.ErrorContains(t, err,
		fmt.Sprintf("ClassifyDenom: gravity2 denom %s does not correspond to a remapped ERC20", gravity2Denom))
}

// setBridgePaused is a test helper which flips the BridgeActive param to false.
func setBridgePaused(t *testing.T, ctx sdk.Context, gk Keeper) {
	params, err := gk.GetParams(ctx)
	require.NoError(t, err)
	params.BridgeActive = false
	require.NoError(t, gk.SetParams(ctx, params))
}

// requireBridgePausedError asserts that err is non-nil and reflects the "bridge paused"
// rejection raised by Keeper.RequireBridgeActive.
func requireBridgePausedError(t *testing.T, err error) {
	require.Error(t, err)
	require.ErrorIs(t, err, types.ErrInvalid)
	require.Contains(t, err.Error(), "bridge paused")
}

// TestValsetConfirmAllowedWhenBridgePaused verifies that msgServer.ValsetConfirm does not
// reject the message while the bridge is paused.
// nolint: exhaustruct
func TestValsetConfirmAllowedWhenBridgePaused(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	setBridgePaused(t, ctx, input.GravityKeeper)

	// Set up a validator
	privKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	ethAddress, err := types.NewEthAddress(crypto.PubkeyToAddress(privKey.PublicKey).String())
	require.NoError(t, err)
	input.GravityKeeper.SetEthAddressForValidator(ctx, ValAddrs[0], *ethAddress)

	// Store a valset request with nonce 0
	valset, err := input.GravityKeeper.GetCurrentValset(ctx)
	require.NoError(t, err)
	valset.Nonce = 0
	input.GravityKeeper.StoreValset(ctx, valset)

	// Sign the valset checkpoint
	gravityID := input.GravityKeeper.GetGravityID(ctx)
	checkpoint := valset.GetCheckpoint(gravityID)
	sig, err := types.NewEthereumSignature(checkpoint, privKey)
	require.NoError(t, err)

	sv := msgServer{input.GravityKeeper}
	_, err = sv.ValsetConfirm(ctx, &types.MsgValsetConfirm{
		Nonce:        0,
		Orchestrator: OrchAddrs[0].String(),
		EthAddress:   ethAddress.GetAddress().Hex(),
		Signature:    hex.EncodeToString(sig),
	})
	require.NoError(t, err)
}

// TestSendToEthRejectedWhenBridgePaused verifies that msgServer.SendToEth calls
// RequireBridgeActive and rejects the message while the bridge is paused.
// nolint: exhaustruct
func TestSendToEthRejectedWhenBridgePaused(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	setBridgePaused(t, ctx, input.GravityKeeper)

	sv := msgServer{input.GravityKeeper}
	_, err := sv.SendToEth(ctx, &types.MsgSendToEth{
		Sender:    AccAddrs[0].String(),
		EthDest:   "0xb462864E395d88d6bc7C5dd5F3F5eb4cc2599255",
		Amount:    sdk.NewInt64Coin("ugraviton", 100),
		BridgeFee: sdk.NewInt64Coin("ugraviton", 1),
		ChainFee:  sdk.NewCoin("ugraviton", sdkmath.ZeroInt()),
	})
	requireBridgePausedError(t, err)
}

// TestRequestBatchRejectedWhenBridgePaused verifies that msgServer.RequestBatch calls
// RequireBridgeActive (before any other validation) and rejects the message while the
// bridge is paused.
// nolint: exhaustruct
func TestRequestBatchRejectedWhenBridgePaused(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	setBridgePaused(t, ctx, input.GravityKeeper)

	sv := msgServer{input.GravityKeeper}
	_, err := sv.RequestBatch(ctx, &types.MsgRequestBatch{
		Sender: AccAddrs[0].String(),
		Denom:  "ugraviton",
	})
	requireBridgePausedError(t, err)
}

// TestConfirmBatchAllowedWhenBridgePaused verifies that msgServer.ConfirmBatch does not
// reject the message while the bridge is paused.
// nolint: exhaustruct
func TestConfirmBatchAllowedWhenBridgePaused(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	setBridgePaused(t, ctx, input.GravityKeeper)

	// Set up a validator
	privKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	ethAddress, err := types.NewEthAddress(crypto.PubkeyToAddress(privKey.PublicKey).String())
	require.NoError(t, err)
	input.GravityKeeper.SetEthAddressForValidator(ctx, ValAddrs[0], *ethAddress)

	// Store an outgoing batch with nonce 0 for the token contract
	//nolint: goconst
	tokenContract := "0xb462864E395d88d6bc7C5dd5F3F5eb4cc2599255"
	contractAddr, err := types.NewEthAddress(tokenContract)
	require.NoError(t, err)
	batch := types.InternalOutgoingTxBatch{
		BatchNonce:         0,
		BatchTimeout:       100,
		Transactions:       []*types.InternalOutgoingTransferTx{},
		TokenContract:      *contractAddr,
		CosmosBlockCreated: uint64(ctx.BlockHeight()),
	}
	input.GravityKeeper.StoreBatch(ctx, batch)

	// Sign the batch checkpoint
	gravityID := input.GravityKeeper.GetGravityID(ctx)
	checkpoint := batch.ToExternal().GetCheckpoint(gravityID)
	sig, err := types.NewEthereumSignature(checkpoint, privKey)
	require.NoError(t, err)

	sv := msgServer{input.GravityKeeper}
	_, err = sv.ConfirmBatch(ctx, &types.MsgConfirmBatch{
		Nonce:         0,
		TokenContract: tokenContract,
		EthSigner:     ethAddress.GetAddress().Hex(),
		Orchestrator:  OrchAddrs[0].String(),
		Signature:     hex.EncodeToString(sig),
	})
	require.NoError(t, err)
}

// TestConfirmLogicCallRejectedWhenBridgePaused verifies that msgServer.ConfirmLogicCall calls
// RequireBridgeActive (before any other validation) and rejects the message while the
// bridge is paused.
// nolint: exhaustruct
func TestConfirmLogicCallRejectedWhenBridgePaused(t *testing.T) {
	input, ctx := SetupFiveValChain(t)
	defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

	setBridgePaused(t, ctx, input.GravityKeeper)

	sv := msgServer{input.GravityKeeper}
	_, err := sv.ConfirmLogicCall(ctx, &types.MsgConfirmLogicCall{
		InvalidationId:    "00",
		InvalidationNonce: 0,
		EthSigner:         "0xb462864E395d88d6bc7C5dd5F3F5eb4cc2599255",
		Orchestrator:      OrchAddrs[0].String(),
		Signature:         "00",
	})
	requireBridgePausedError(t, err)
}

// TestClaimHandlersRejectedWhenBridgePaused verifies that every claim submission entrypoint
// (which funnels through claimHandlerCommon) calls RequireBridgeActive and rejects the claim
// while the bridge is paused. This covers SendToCosmosClaim, BatchSendToEthClaim,
// ERC20DeployedClaim, LogicCallExecutedClaim, and ValsetUpdateClaim.
// nolint: exhaustruct
func TestClaimHandlersRejectedWhenBridgePaused(t *testing.T) {
	//nolint: goconst
	tokenContract := "0x429881672B9AE42b8EbA0E26cD9C73711b891Ca5"

	testCases := map[string]func(sv msgServer, ctx sdk.Context) error{
		"SendToCosmosClaim": func(sv msgServer, ctx sdk.Context) error {
			_, err := sv.SendToCosmosClaim(ctx, &types.MsgSendToCosmosClaim{
				EventNonce:     1,
				EthBlockHeight: 1,
				TokenContract:  tokenContract,
				Amount:         sdkmath.NewInt(1),
				EthereumSender: "0xd041c41EA1bf0F006ADBb6d2c9ef9D425dE5eaD7",
				CosmosReceiver: AccAddrs[0].String(),
				Orchestrator:   OrchAddrs[0].String(),
			})
			return err
		},
		"BatchSendToEthClaim": func(sv msgServer, ctx sdk.Context) error {
			_, err := sv.BatchSendToEthClaim(ctx, &types.MsgBatchSendToEthClaim{
				TokenContract:  tokenContract,
				BatchNonce:     1,
				EventNonce:     1,
				EthBlockHeight: 1,
				Orchestrator:   OrchAddrs[0].String(),
			})
			return err
		},
		"ERC20DeployedClaim": func(sv msgServer, ctx sdk.Context) error {
			_, err := sv.ERC20DeployedClaim(ctx, &types.MsgERC20DeployedClaim{
				CosmosDenom:    "footoken",
				TokenContract:  tokenContract,
				EventNonce:     1,
				EthBlockHeight: 1,
				Name:           "Foo Token",
				Symbol:         "FOO",
				Decimals:       6,
				Orchestrator:   OrchAddrs[0].String(),
			})
			return err
		},
		"LogicCallExecutedClaim": func(sv msgServer, ctx sdk.Context) error {
			_, err := sv.LogicCallExecutedClaim(ctx, &types.MsgLogicCallExecutedClaim{
				EventNonce:        1,
				EthBlockHeight:    1,
				InvalidationId:    []byte("test-invalidation-id"),
				InvalidationNonce: 1,
				Orchestrator:      OrchAddrs[0].String(),
			})
			return err
		},
		"ValsetUpdateClaim": func(sv msgServer, ctx sdk.Context) error {
			_, err := sv.ValsetUpdateClaim(ctx, &types.MsgValsetUpdatedClaim{
				EventNonce:     1,
				ValsetNonce:    0,
				EthBlockHeight: 1,
				Members:        types.BridgeValidators{},
				RewardAmount:   sdkmath.ZeroInt(),
				RewardToken:    types.ZeroAddress().GetAddress().Hex(),
				Orchestrator:   OrchAddrs[0].String(),
			})
			return err
		},
	}

	for name, invoke := range testCases {
		name, invoke := name, invoke
		t.Run(name, func(t *testing.T) {
			input, ctx := SetupFiveValChain(t)
			defer func() { input.Context.Logger().Info("Asserting invariants at test end"); input.AssertInvariants() }()

			setBridgePaused(t, ctx, input.GravityKeeper)

			sv := msgServer{input.GravityKeeper}
			err := invoke(sv, ctx)
			requireBridgePausedError(t, err)
		})
	}
}
