package keeper

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	sdkante "github.com/cosmos/cosmos-sdk/x/auth/ante"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	auctiontypes "github.com/Gravity-Bridge/Gravity-Bridge/module/x/auction/types"
	"github.com/Gravity-Bridge/Gravity-Bridge/module/x/gravity/types"
	typesv2 "github.com/Gravity-Bridge/Gravity-Bridge/module/x/gravity/types/v2"
)

// BasisPointDivisor used in determining if a SendToEth fee meets the governance-controlled minimum
const BasisPointDivisor uint64 = 10000

type msgServer struct {
	Keeper
}

// nolint: exhaustruct
var _ typesv2.MsgServer = msgServer{}

// NewMsgServerImpl returns an implementation of the gov MsgServer interface
// for the provided Keeper.
func NewMsgServerImpl(keeper Keeper) types.MsgServer {
	return &msgServer{Keeper: keeper}
}

// SetOrchestratorAddress handles MsgSetOrchestratorAddress
func (k msgServer) SetOrchestratorAddress(c context.Context, msg *types.MsgSetOrchestratorAddress) (*types.MsgSetOrchestratorAddressResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgSetOrchestratorAddress", "msg", msg)
	// ensure that this passes validation, checks the key validity
	err := msg.ValidateBasic()
	if err != nil {
		return nil, errorsmod.Wrap(err, "Key not valid")
	}

	// check the following, all should be validated in validate basic
	// check the following, all should be validated in validate basic
	valAcc, e1 := sdk.AccAddressFromBech32(msg.Validator)
	orch, e2 := sdk.AccAddressFromBech32(msg.Orchestrator)
	ethAddr, e3 := types.NewEthAddress(msg.EthAddress)
	if e1 != nil || e2 != nil || e3 != nil {
		return nil, errorsmod.Wrap(err, "Key not valid")
	}
	val := sdk.ValAddress(valAcc)

	// ensure that the validator exists
	validator, err := k.Keeper.StakingKeeper.Validator(ctx, val)
	if err != nil || validator == nil {
		return nil, errorsmod.Wrap(stakingtypes.ErrNoValidatorFound, val.String())
	}

	_, foundExistingOrchestratorKey := k.GetOrchestratorValidator(ctx, orch)
	_, foundExistingEthAddress := k.GetEthAddressByValidator(ctx, val)

	// ensure that the validator does not have an existing key
	if foundExistingOrchestratorKey || foundExistingEthAddress {
		return nil, errorsmod.Wrap(types.ErrResetDelegateKeys, val.String())
	}

	// ensure that neither key is a duplicate
	delegateKeys := k.GetDelegateKeys(ctx)
	for i := range delegateKeys {
		if delegateKeys[i].EthAddress == ethAddr.GetAddress().Hex() {
			return nil, types.ErrDuplicateEthereumKey
		}
		if delegateKeys[i].Orchestrator == orch.String() {
			return nil, types.ErrDuplicateOrchestratorKey
		}
	}

	// set the orchestrator address and the ethereum address
	k.SetOrchestratorValidator(ctx, val, orch)
	k.SetEthAddressForValidator(ctx, val, *ethAddr)

	return &types.MsgSetOrchestratorAddressResponse{}, ctx.EventManager().EmitTypedEvent(
		&types.EventSetOperatorAddress{
			Message: msg.Type(),
			Address: orch.String(),
		},
	)
}

// ValsetConfirm handles MsgValsetConfirm
func (k msgServer) ValsetConfirm(c context.Context, msg *types.MsgValsetConfirm) (*types.MsgValsetConfirmResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgValsetConfirm", "msg", msg)

	valset := k.GetValset(ctx, msg.Nonce) // A valset request was previously created
	if valset == nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "couldn't find valset")
	}

	gravityID := k.GetGravityID(ctx)
	checkpoint := valset.GetCheckpoint(gravityID)
	orchaddr, err := sdk.AccAddressFromBech32(msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "acc address invalid")
	}
	err = k.confirmHandlerCommon(ctx, msg.EthAddress, orchaddr, msg.Signature, checkpoint)
	if err != nil {
		return nil, err
	}

	// persist signature
	if k.GetValsetConfirm(ctx, msg.Nonce, orchaddr) != nil {
		return nil, errorsmod.Wrap(types.ErrDuplicate, "signature duplicate")
	}
	key := k.SetValsetConfirm(ctx, *msg)

	return &types.MsgValsetConfirmResponse{}, ctx.EventManager().EmitTypedEvent(
		&types.EventValsetConfirmKey{
			Message: msg.Type(),
			Key:     string(key),
		},
	)
}

// SendToEth handles MsgSendToEth
func (k msgServer) SendToEth(c context.Context, msg *types.MsgSendToEth) (*types.MsgSendToEthResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgSendToEth", "msg", msg)

	err := k.RequireBridgeActive(ctx)
	if err != nil {
		return nil, err
	}

	// Perform additional validation on the denoms
	if err := types.ValidateStrictDenom(msg.Amount.Denom); err != nil {
		return nil, errorsmod.Wrap(err, "invalid amount denom")
	}
	if err := types.ValidateStrictDenom(msg.BridgeFee.Denom); err != nil {
		return nil, errorsmod.Wrap(err, "invalid bridge fee denom")
	}
	if err := types.ValidateStrictDenom(msg.ChainFee.Denom); err != nil {
		return nil, errorsmod.Wrap(err, "invalid chain fee denom")
	}
	if msg.Amount.Denom != msg.BridgeFee.Denom || msg.Amount.Denom != msg.ChainFee.Denom {
		return nil, errorsmod.Wrap(types.ErrInvalid, "amount, bridge fee, and chain fee must all be the same denom")
	}

	amountOrigin, err := k.ClassifyDenom(ctx, msg.Amount.Denom)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to classify amount denom")
	}
	if amountOrigin.Origin == types.AssetOriginCosmos {
		_, err := k.assertMetadataWhitelisted(ctx, msg.Amount.Denom)
		if err != nil {
			return nil, errorsmod.Wrap(err, "token not whitelisted for SendToEth")
		}
	}
	sender, err := sdk.AccAddressFromBech32(msg.Sender)
	if err != nil {
		return nil, errorsmod.Wrap(err, "invalid sender")
	}

	dest, err := types.NewEthAddress(msg.EthDest)
	if err != nil {
		return nil, errorsmod.Wrap(err, "invalid eth dest")
	}

	if k.InvalidSendToEthAddress(ctx, *dest, *amountOrigin.ERC20) {
		return nil, errorsmod.Wrap(types.ErrInvalid, "destination address is invalid or blacklisted")
	}

	// Collect the ChainFee and give to stakers, ensuring it meets MinChainFeeBasisPoints
	if err := k.checkAndDeductSendToEthFees(ctx, sender, msg.Amount, msg.ChainFee); err != nil {
		return nil, errorsmod.Wrapf(err, "Could not deduct chainFee %v from account %v", msg.ChainFee.String(), msg.Sender)
	}

	txID, err := k.AddToOutgoingPool(ctx, sender, *dest, msg.Amount, msg.BridgeFee)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not add to outgoing pool")
	}

	return &types.MsgSendToEthResponse{}, ctx.EventManager().EmitTypedEvent(
		&types.EventOutgoingTxId{
			Message: msg.Type(),
			TxId:    fmt.Sprint(txID),
		},
	)
}

// checkAndDeductSendToEthFees asserts that the minimum chainFee has been met for the given sendAmount,
// then deducts the chain fee from sender, giving a portion of the fee to the auction pool and the remainder to stakers
func (k msgServer) checkAndDeductSendToEthFees(ctx sdk.Context, sender sdk.AccAddress, sendAmount sdk.Coin, chainFee sdk.Coin) error {
	// Compute the minimum fee which must be paid
	minFeeBasisPoints := int64(0)
	params, err := k.Keeper.GetParamsIfSet(ctx)
	if err == nil {
		// The params have been set, get the min send to eth fee
		minFeeBasisPoints = int64(params.MinChainFeeBasisPoints)
	}
	minFee := sdkmath.LegacyNewDecFromInt(sendAmount.Amount).
		QuoInt64(int64(BasisPointDivisor)).
		MulInt64(minFeeBasisPoints).
		TruncateInt()

	// Require that the minimum has been met
	if minFee.GT(sdkmath.ZeroInt()) { // Ignore fees too low to collect
		minFeeCoin := sdk.NewCoin(sendAmount.GetDenom(), minFee)
		if chainFee.IsLT(minFeeCoin) {
			err := errorsmod.Wrapf(
				sdkerrors.ErrInsufficientFee,
				"chain fee provided [%s] is insufficient, need at least [%s]",
				chainFee,
				minFeeCoin,
			)
			return err
		}
	}

	// First, check if we will split the ChainFee between the Auction pool and
	chainFeeAuctionable := k.auctionKeeper.IsDenomAuctionable(ctx, chainFee.Denom)

	// Finally, collect any provided fees
	// nolint: exhaustruct
	if !(chainFee == sdk.Coin{}) && chainFee.Amount.IsPositive() {
		senderAcc := k.accountKeeper.GetAccount(ctx, sender)

		var stakerFee sdkmath.Int
		if chainFeeAuctionable {
			// Determine the pool's share by first multiplying the total with the [0,1] fraction param, ignoring any dust
			poolFee := params.ChainFeeAuctionPoolFraction.Mul(sdkmath.LegacyNewDecFromInt(chainFee.Amount)).TruncateInt()
			// Then the stakers will receive the remainder
			stakerFee = chainFee.Amount.Sub(poolFee)

			// Send fee to pool
			err = k.bankKeeper.SendCoinsFromAccountToModule(ctx, sender, auctiontypes.AuctionPoolAccountName, sdk.NewCoins(sdk.NewCoin(chainFee.Denom, poolFee)))
			if err != nil {
				ctx.Logger().Error("Could not deduct MsgSendToEth auction pool fee!", "error", err, "account", senderAcc, "chainFee", chainFee, "auctionPoolFee", poolFee)
				return err
			}
		} else {
			// Non Auctionable Token, stakers receive the full amount
			stakerFee = chainFee.Amount
		}

		// Send fee to stakers
		err = sdkante.DeductFees(k.bankKeeper, ctx, senderAcc, sdk.NewCoins(sdk.NewCoin(chainFee.Denom, stakerFee)))
		if err != nil {
			ctx.Logger().Error("Could not deduct MsgSendToEth staker fee!", "error", err, "account", senderAcc, "chainFee", chainFee, "stakerFee", stakerFee)
			return err
		}

		// Report the fee collection to the event log
		return ctx.EventManager().EmitTypedEvent(
			&types.EventSendToEthFeeCollected{
				Sender:     sender.String(),
				SendAmount: sendAmount.String(),
				FeeAmount:  chainFee.String(),
			},
		)
	}

	return nil
}

// RequestBatch handles MsgRequestBatch
func (k msgServer) RequestBatch(c context.Context, msg *types.MsgRequestBatch) (*types.MsgRequestBatchResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgRequestBatch", "msg", msg)

	// While the bridge is paused new batches must not be created, reject before any other logic runs
	if err := k.RequireBridgeActive(ctx); err != nil {
		return nil, err
	}

	if err := types.ValidateStrictDenom(msg.Denom); err != nil {
		return nil, errorsmod.Wrap(err, "invalid denom in request batch")
	}

	// Check if the denom is a gravity coin, if not, check if there is a deployed ERC20 representing it.
	// If not, error out
	batchOrigin, err := k.ClassifyDenom(ctx, msg.Denom)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to classify denom in request batch")
	}

	if batchOrigin.Origin == types.AssetOriginCosmos {
		_, err := k.assertMetadataWhitelisted(ctx, msg.Denom)
		if err != nil {
			return nil, errorsmod.Wrap(err, "token not whitelisted for RequestBatch")
		}
	}

	batch, err := k.BuildOutgoingTXBatch(ctx, *batchOrigin.ERC20, OutgoingTxBatchSize)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not build outgoing tx batch")
	}

	return &types.MsgRequestBatchResponse{}, ctx.EventManager().EmitTypedEvent(
		&types.EventBatchCreated{
			Message:    msg.Type(),
			BatchNonce: fmt.Sprint(batch.BatchNonce),
		},
	)
}

// ConfirmBatch handles MsgConfirmBatch
func (k msgServer) ConfirmBatch(c context.Context, msg *types.MsgConfirmBatch) (*types.MsgConfirmBatchResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgConfirmBatch", "msg", msg)
	err := msg.ValidateBasic()
	if err != nil {
		return nil, errorsmod.Wrap(err, "invalid MsgConfirmBatch")
	}
	contract, err := types.NewEthAddress(msg.TokenContract)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "eth address invalid")
	}

	contractOrigin, err := k.ClassifyERC20(ctx, *contract)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to classify ERC20 in ConfirmBatch")
	}
	if contractOrigin.Origin == types.AssetOriginCosmos {
		_, err := k.assertMetadataWhitelisted(ctx, contractOrigin.Denom)
		if err != nil {
			return nil, errorsmod.Wrap(err, "token not whitelisted for ConfirmBatch")
		}
	}

	// fetch the outgoing batch given the nonce
	batch := k.GetOutgoingTXBatch(ctx, *contract, msg.Nonce)
	if batch == nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "couldn't find batch")
	}

	gravityID := k.GetGravityID(ctx)
	checkpoint := batch.GetCheckpoint(gravityID)
	orchaddr, err := sdk.AccAddressFromBech32(msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "acc address invalid")
	}

	err = k.confirmHandlerCommon(ctx, msg.EthSigner, orchaddr, msg.Signature, checkpoint)
	if err != nil {
		return nil, err
	}

	// check if we already have this confirm
	if k.GetBatchConfirm(ctx, msg.Nonce, *contract, orchaddr) != nil {
		return nil, errorsmod.Wrap(types.ErrDuplicate, "duplicate signature")
	}
	key := k.SetBatchConfirm(ctx, msg)

	return &types.MsgConfirmBatchResponse{}, ctx.EventManager().EmitTypedEvent(
		&types.EventBatchConfirmKey{
			Message:         msg.Type(),
			BatchConfirmKey: string(key),
		},
	)
}

// ConfirmLogicCall handles MsgConfirmLogicCall
func (k msgServer) ConfirmLogicCall(c context.Context, msg *types.MsgConfirmLogicCall) (*types.MsgConfirmLogicCallResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgConfirmLogicCall", "msg", msg)
	err := k.RequireBridgeActive(ctx)
	if err != nil {
		return nil, err
	}
	invalidationIdBytes, err := hex.DecodeString(msg.InvalidationId)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "invalidation id encoding")
	}

	// fetch the outgoing logic given the nonce
	logic := k.GetOutgoingLogicCall(ctx, invalidationIdBytes, msg.InvalidationNonce)
	if logic == nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "couldn't find logic")
	}

	gravityID := k.GetGravityID(ctx)
	checkpoint := logic.GetCheckpoint(gravityID)
	orchaddr, err := sdk.AccAddressFromBech32(msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "acc address invalid")
	}
	err = k.confirmHandlerCommon(ctx, msg.EthSigner, orchaddr, msg.Signature, checkpoint)
	if err != nil {
		return nil, err
	}

	// check if we already have this confirm
	if k.GetLogicCallConfirm(ctx, invalidationIdBytes, msg.InvalidationNonce, orchaddr) != nil {
		return nil, errorsmod.Wrap(types.ErrDuplicate, "duplicate signature")
	}

	k.SetLogicCallConfirm(ctx, msg)

	return nil, nil
}

// checkOrchestratorValidatorInSet checks that the orchestrator refers to a validator that is
// currently in the set
func (k msgServer) checkOrchestratorValidatorInSet(ctx sdk.Context, orchestrator string) error {
	orchaddr, err := sdk.AccAddressFromBech32(orchestrator)
	if err != nil {
		return errorsmod.Wrap(types.ErrInvalid, "acc address invalid")
	}
	validator, found := k.GetOrchestratorValidator(ctx, orchaddr)
	if !found {
		return errorsmod.Wrap(types.ErrUnknown, "validator")
	}

	// return an error if the validator isn't in the active set
	operator, err := sdk.ValAddressFromBech32(validator.GetOperator())
	if err != nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidAddress, "operator address")
	}
	val, err := k.StakingKeeper.Validator(ctx, operator)
	if err != nil || val == nil || !val.IsBonded() {
		return errorsmod.Wrap(sdkerrors.ErrorInvalidSigner, "validator not in active set")
	}

	return nil
}

// claimHandlerCommon is an internal function that provides common code for processing claims once they are
// translated from the message to the Ethereum claim interface
func (k msgServer) claimHandlerCommon(ctx sdk.Context, msgAny *codectypes.Any, msg types.EthereumClaim) error {
	err := k.RequireBridgeActive(ctx)
	if err != nil {
		return err
	}
	if err := types.ValidateClaimFieldLengths(msg); err != nil {
		return err
	}

	// Add the claim to the store
	_, err = k.Attest(ctx, msg, msgAny)
	if err != nil {
		return errorsmod.Wrap(err, "create attestation")
	}
	hash, err := msg.ClaimHash()
	if err != nil {
		return errorsmod.Wrap(err, "unable to compute claim hash")
	}

	// Emit the handle message event
	return ctx.EventManager().EmitTypedEvent(
		&types.EventClaim{
			Message:       string(msg.GetType()),
			ClaimHash:     string(hash),
			AttestationId: string(types.GetAttestationKey(msg.GetEventNonce(), hash)),
		},
	)
}

// confirmHandlerCommon is an internal function that provides common code for processing claim messages
func (k msgServer) confirmHandlerCommon(ctx sdk.Context, ethAddress string, orchestrator sdk.AccAddress, signature string, checkpoint []byte) error {
	sigBytes, err := hex.DecodeString(signature)
	if err != nil {
		return errorsmod.Wrap(types.ErrInvalid, "signature decoding")
	}

	submittedEthAddress, err := types.NewEthAddress(ethAddress)
	if err != nil {
		return errorsmod.Wrap(types.ErrInvalid, "invalid eth address")
	}

	validator, found := k.GetOrchestratorValidator(ctx, orchestrator)
	if !found {
		return errorsmod.Wrap(types.ErrUnknown, "validator")
	}

	if !validator.IsBonded() && !validator.IsUnbonding() {
		// We must only accept confirms from bonded or unbonding validators
		return errorsmod.Wrap(types.ErrInvalid, "validator is unbonded")
	}

	operator, err := sdk.ValAddressFromBech32(validator.GetOperator())
	if err != nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidAddress, "operator address")
	}
	if err := sdk.VerifyAddressFormat(operator); err != nil {
		return errorsmod.Wrapf(err, "discovered invalid validator address for orchestrator %v", orchestrator)
	}

	ethAddressFromStore, found := k.GetEthAddressByValidator(ctx, operator)
	if !found {
		return errorsmod.Wrap(types.ErrEmpty, "no eth address set for validator")
	}

	if *ethAddressFromStore != *submittedEthAddress {
		return errorsmod.Wrap(types.ErrInvalid, "submitted eth address does not match delegate eth address")
	}

	err = types.ValidateEthereumSignature(checkpoint, sigBytes, *ethAddressFromStore)
	if err != nil {
		return errorsmod.Wrap(types.ErrInvalid, fmt.Sprintf("signature verification failed expected sig by %s with checkpoint %s found %s", ethAddress, hex.EncodeToString(checkpoint), signature))
	}

	return nil
}

// DepositClaim handles MsgSendToCosmosClaim
// TODO it is possible to submit an old msgDepositClaim (old defined as covering an event nonce that has already been
// executed aka 'observed' and had it's slashing window expire) that will never be cleaned up in the endblocker. This
// should not be a security risk as 'old' events can never execute but it does store spam in the chain.
func (k msgServer) SendToCosmosClaim(c context.Context, msg *types.MsgSendToCosmosClaim) (*types.MsgSendToCosmosClaimResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgSendToCosmosClaim", "msg", msg)

	// While the bridge is paused oracle events must not be submitted, reject before any other logic runs
	if err := k.RequireBridgeActive(ctx); err != nil {
		return nil, err
	}

	err := k.checkOrchestratorValidatorInSet(ctx, msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check orchstrator validator inset")
	}

	contract, err := types.NewEthAddress(msg.TokenContract)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "eth address invalid")
	}
	contractOrigin, err := k.ClassifyERC20(ctx, *contract)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to classify ERC20 in SendToCosmosClaim")
	}
	if contractOrigin.Origin == types.AssetOriginCosmos {
		if _, err := k.assertMetadataWhitelisted(ctx, contractOrigin.Denom); err != nil {
			return nil, errorsmod.Wrap(err, "token not whitelisted for SendToCosmos")
		}
	}

	any, err := codectypes.NewAnyWithValue(msg)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check Any value")
	}
	err = k.claimHandlerCommon(ctx, any, msg)
	if err != nil {
		return nil, err
	}

	return &types.MsgSendToCosmosClaimResponse{}, nil
}

// ExecuteIbcAutoForwards moves pending IBC Auto-Forwards to their respective chains by calling ibc-transfer's Transfer
// function with all the relevant information
// Note: this endpoint and the related queue are necessary due to a Tendermint bug where events created in EndBlocker
// do not appear. We process SendToCosmos observations in EndBlocker but are therefore unable to auto-forward these txs
// in the same block. This endpoint triggers the creation of those ibc-transfer events which relayers watch for.
func (k msgServer) ExecuteIbcAutoForwards(c context.Context, msg *types.MsgExecuteIbcAutoForwards) (*types.MsgExecuteIbcAutoForwardsResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgExecuteIbcAutoForwards", "msg", msg)

	if err := k.ProcessPendingIbcAutoForwards(ctx, msg.GetForwardsToClear()); err != nil {
		return nil, err
	}

	return &types.MsgExecuteIbcAutoForwardsResponse{}, nil
}

// WithdrawClaim handles MsgBatchSendToEthClaim
// TODO it is possible to submit an old msgWithdrawClaim (old defined as covering an event nonce that has already been
// executed aka 'observed' and had it's slashing window expire) that will never be cleaned up in the endblocker. This
// should not be a security risk as 'old' events can never execute but it does store spam in the chain.
func (k msgServer) BatchSendToEthClaim(c context.Context, msg *types.MsgBatchSendToEthClaim) (*types.MsgBatchSendToEthClaimResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgBatchSendToEthClaim", "msg", msg)

	// While the bridge is paused oracle events must not be submitted, reject before any other logic runs
	if err := k.RequireBridgeActive(ctx); err != nil {
		return nil, err
	}

	err := k.checkOrchestratorValidatorInSet(ctx, msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check orchestrator validator")
	}

	/* Perform some additional checks on the input to determine if it is valid before allowing it on the chain
	   Note that because of the gas meter we must avoid calls which consume gas, like fetching data from the keeper
	*/
	additionalPatchChecks(ctx, k, msg)

	contract, err := types.NewEthAddress(msg.TokenContract)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "eth address invalid")
	}
	contractOrigin, err := k.ClassifyERC20(ctx, *contract)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to classify ERC20 in BatchSendToEthClaim")
	}
	if contractOrigin.Origin == types.AssetOriginCosmos {
		if _, err := k.assertMetadataWhitelisted(ctx, contractOrigin.Denom); err != nil {
			return nil, errorsmod.Wrap(err, "token not whitelisted for SendToEth")
		}
	}
	msgAny, err := codectypes.NewAnyWithValue(msg)
	if err != nil {
		panic(errorsmod.Wrap(err, "Could not check Any value"))
	}

	err = k.claimHandlerCommon(ctx, msgAny, msg)
	if err != nil {
		return nil, err
	}

	return &types.MsgBatchSendToEthClaimResponse{}, nil
}

// Performs additional checks on msg to determine if it is valid
func additionalPatchChecks(ctx sdk.Context, k msgServer, msg *types.MsgBatchSendToEthClaim) {
	contractAddress, err := types.NewEthAddress(msg.TokenContract)

	if err != nil {
		panic(errorsmod.Wrap(err, "Invalid TokenContract on MsgBatchSendToEthClaim"))
	}

	// Replicate the following but without using a gas meter:
	b := k.GetOutgoingTXBatch(ctx, *contractAddress, msg.BatchNonce)
	if b == nil {
		// Batch deleted, just add the vote to the stored attestation
		return
	}

	if b.BatchTimeout <= msg.EthBlockHeight {
		panic(fmt.Errorf("batch with nonce %d submitted after it timed out (submission %d >= timeout %d)", msg.BatchNonce, msg.EthBlockHeight, b.BatchTimeout))
	}
}

// ERC20Deployed handles MsgERC20Deployed
func (k msgServer) ERC20DeployedClaim(c context.Context, msg *types.MsgERC20DeployedClaim) (*types.MsgERC20DeployedClaimResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgERC20DeployedClaim", "msg", msg)

	// While the bridge is paused oracle events must not be submitted, reject before any other logic runs
	if err := k.RequireBridgeActive(ctx); err != nil {
		return nil, err
	}

	if err := types.ValidateStrictDenom(msg.CosmosDenom); err != nil {
		return nil, errorsmod.Wrap(err, "invalid cosmos denom in ERC20 deployed claim")
	}

	err := k.checkOrchestratorValidatorInSet(ctx, msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check orchestrator validator in set")
	}

	contract, err := types.NewEthAddress(msg.TokenContract)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalid, "eth address invalid")
	}
	contractOrigin, err := k.ClassifyERC20(ctx, *contract)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to classify ERC20 in ERC20DeployedClaim")
	}
	if contractOrigin.Origin == types.AssetOriginCosmos {
		if _, err := k.assertMetadataWhitelisted(ctx, contractOrigin.Denom); err != nil {
			return nil, errorsmod.Wrap(err, "token not whitelisted for DeployErc20")
		}
	}
	// validateERC20DeployedClaim (allowlist, metadata match, duplicate mapping) deliberately runs only
	// in handleErc20Deployed. Gravity.sol deployERC20 is permissionless and the orchestrator only
	// filters stateless problems, so rejecting a stateful failure here would leave every validator
	// unable to vote on the event and halt the oracle. At execution a failure just leaves no mapping.

	any, err := codectypes.NewAnyWithValue(msg)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check Any value")
	}
	err = k.claimHandlerCommon(ctx, any, msg)
	if err != nil {
		return nil, err
	}

	return &types.MsgERC20DeployedClaimResponse{}, nil
}

// LogicCallExecutedClaim handles claims for executing a logic call on Ethereum
func (k msgServer) LogicCallExecutedClaim(c context.Context, msg *types.MsgLogicCallExecutedClaim) (*types.MsgLogicCallExecutedClaimResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgLogicCallExecutedClaim", "msg", msg)

	// While the bridge is paused oracle events must not be submitted, reject before any other logic runs
	if err := k.RequireBridgeActive(ctx); err != nil {
		return nil, err
	}

	err := k.checkOrchestratorValidatorInSet(ctx, msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check orchestrator validator in set")
	}
	any, err := codectypes.NewAnyWithValue(msg)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check Any value")
	}
	err = k.claimHandlerCommon(ctx, any, msg)
	if err != nil {
		return nil, err
	}

	return &types.MsgLogicCallExecutedClaimResponse{}, nil
}

// ValsetUpdatedClaim handles claims for executing a validator set update on Ethereum
func (k msgServer) ValsetUpdateClaim(c context.Context, msg *types.MsgValsetUpdatedClaim) (*types.MsgValsetUpdatedClaimResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgValsetUpdatedClaim", "msg", msg)

	// While the bridge is paused oracle events must not be submitted, reject before any other logic runs
	if err := k.RequireBridgeActive(ctx); err != nil {
		return nil, err
	}

	err := k.checkOrchestratorValidatorInSet(ctx, msg.Orchestrator)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check orchestrator validator in set")
	}
	any, err := codectypes.NewAnyWithValue(msg)
	if err != nil {
		return nil, errorsmod.Wrap(err, "Could not check Any value")
	}
	err = k.claimHandlerCommon(ctx, any, msg)
	if err != nil {
		return nil, err
	}

	return &types.MsgValsetUpdatedClaimResponse{}, nil
}

func (k msgServer) CancelSendToEth(c context.Context, msg *types.MsgCancelSendToEth) (*types.MsgCancelSendToEthResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgCancelSendToEth", "msg", msg)
	sender, err := sdk.AccAddressFromBech32(msg.Sender)
	if err != nil {
		return nil, err
	}
	err = k.RemoveFromOutgoingPoolAndRefund(ctx, msg.TransactionId, sender)
	if err != nil {
		return nil, err
	}

	return &types.MsgCancelSendToEthResponse{}, nil
}

func (k msgServer) SubmitBadSignatureEvidence(c context.Context, msg *types.MsgSubmitBadSignatureEvidence) (*types.MsgSubmitBadSignatureEvidenceResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	k.Logger(ctx).Debug("MsgSubmitBadSignatureEvidence", "msg", msg)

	err := k.CheckBadSignatureEvidence(ctx, msg)
	if err != nil {
		return nil, err
	}

	return &types.MsgSubmitBadSignatureEvidenceResponse{}, ctx.EventManager().EmitTypedEvent(
		&types.EventBadSignatureEvidence{
			Message:                fmt.Sprint(msg.Type()),
			BadEthSignature:        fmt.Sprint(msg.Signature),
			BadEthSignatureSubject: fmt.Sprint(msg.Subject),
		},
	)
}

// UpdateParamsProposal updates the gravity module Params using the x/gov v1 proposal interface
// nolint: gocyclo
func (k msgServer) UpdateParamsProposal(c context.Context, msg *typesv2.MsgUpdateParamsProposal) (*typesv2.MsgUpdateParamsProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	if k.GetAuthority() != msg.Authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "invalid authority; expected %s, got %s", k.GetAuthority(), msg.Authority)
	}

	updatedParams, err := k.GetParams(ctx)
	if err != nil {
		return nil, errorsmod.Wrap(err, "could not get current params")
	}

	for _, param := range msg.ParamUpdates {
		switch param.Key {
		case types.ParamGravityId:
			updatedParams.GravityId = param.Value
		case types.ParamContractHash:
			updatedParams.ContractSourceHash = param.Value
		case types.ParamBridgeEthereumAddress:
			updatedParams.BridgeEthereumAddress = param.Value
		case types.ParamBridgeChainId:
			chainId, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid BridgeChainId", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid BridgeChainId: %s", err.Error())
			}
			updatedParams.BridgeChainId = chainId
		case types.ParamSignedValsetsWindow:
			signedValsetsWindow, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid SignedValsetsWindow", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SignedValsetsWindow: %s", err.Error())
			}
			updatedParams.SignedValsetsWindow = signedValsetsWindow
		case types.ParamSignedBatchesWindow:
			signedBatchesWindow, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid SignedBatchesWindow", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SignedBatchesWindow: %s", err.Error())
			}
			updatedParams.SignedBatchesWindow = signedBatchesWindow
		case types.ParamSignedLogicCallsWindow:
			signedLogicCallsWindow, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid SignedLogicCallsWindow", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SignedLogicCallsWindow: %s", err.Error())
			}
			updatedParams.SignedLogicCallsWindow = signedLogicCallsWindow
		case types.ParamTargetBatchTimeout:
			targetBatchTimeout, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid TargetBatchTimeout", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid TargetBatchTimeout: %s", err.Error())
			}
			updatedParams.TargetBatchTimeout = targetBatchTimeout
		case types.ParamAverageBlockTime:
			averageBlockTime, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid AverageBlockTime", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid AverageBlockTime: %s", err.Error())
			}
			updatedParams.AverageBlockTime = averageBlockTime
		case types.ParamAverageEthereumBlockTime:
			averageEthereumBlockTime, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid AverageEthereumBlockTime", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid AverageEthereumBlockTime: %s", err.Error())
			}
			updatedParams.AverageEthereumBlockTime = averageEthereumBlockTime
		case types.ParamSlashFractionValset:
			slashFractionValset, err := sdkmath.LegacyNewDecFromStr(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid SlashFractionValset", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SlashFractionValset: %s", err.Error())
			}
			updatedParams.SlashFractionValset = slashFractionValset
		case types.ParamSlashFractionBatch:
			slashFractionBatch, err := sdkmath.LegacyNewDecFromStr(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid SlashFractionBatch", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SlashFractionBatch: %s", err.Error())
			}
			updatedParams.SlashFractionBatch = slashFractionBatch
		case types.ParamSlashFractionLogicCall:
			slashFractionLogicCall, err := sdkmath.LegacyNewDecFromStr(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid SlashFractionLogicCall", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SlashFractionLogicCall: %s", err.Error())
			}
			updatedParams.SlashFractionLogicCall = slashFractionLogicCall
		case types.ParamUnbondSlashingValsetsWindow:
			unbondSlashingValsetsWindow, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid UnbondSlashingValsetsWindow", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid UnbondSlashingValsetsWindow: %s", err.Error())
			}
			updatedParams.UnbondSlashingValsetsWindow = unbondSlashingValsetsWindow
		case types.ParamSlashFractionBadEthSignature:
			slashFractionBadEthSignature, err := sdkmath.LegacyNewDecFromStr(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid SlashFractionBadEthSignature", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid SlashFractionBadEthSignature: %s", err.Error())
			}
			updatedParams.SlashFractionBadEthSignature = slashFractionBadEthSignature
		case types.ParamValsetRewardAmount:
			valsetReward, err := sdk.ParseCoinNormalized(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid ValsetReward", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid ValsetReward: %s", err.Error())
			}
			if err := types.ValidateStrictDenom(valsetReward.Denom); err != nil {
				return nil, errorsmod.Wrap(err, "invalid valset reward denom")
			}
			updatedParams.ValsetReward = valsetReward
		case types.ParamBridgeActive:
			bridgeActive, err := strconv.ParseBool(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid BridgeActive", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid BridgeActive: %s", err.Error())
			}
			updatedParams.BridgeActive = bridgeActive
		case types.ParamEthereumBlacklist:
			blacklist := []string{}
			err := json.Unmarshal([]byte(param.Value), &blacklist)
			if err != nil {
				k.Logger(ctx).Error("invalid EthereumBlacklist", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrJSONUnmarshal, "invalid EthereumBlacklist: %s", err.Error())
			}
			updatedParams.EthereumBlacklist = blacklist
		case types.ParamMinChainFeeBasisPoints:
			minChainFeeBasisPoints, err := strconv.ParseUint(param.Value, 10, 64)
			if err != nil {
				k.Logger(ctx).Error("invalid MinChainFeeBasisPoints", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid MinChainFeeBasisPoints: %s", err.Error())
			}
			updatedParams.MinChainFeeBasisPoints = minChainFeeBasisPoints
		case types.ParamChainFeeAuctionPoolFraction:
			chainFeeAuctionPoolFraction, err := sdkmath.LegacyNewDecFromStr(param.Value)
			if err != nil {
				k.Logger(ctx).Error("invalid ChainFeeAuctionPoolFraction", "error", err, "value", param.Value)
				return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidType, "invalid ChainFeeAuctionPoolFraction: %s", err.Error())
			}
			updatedParams.ChainFeeAuctionPoolFraction = chainFeeAuctionPoolFraction
		default:
			k.Logger(ctx).Error("unknown parameter key", "key", param.Key)
			return nil, errorsmod.Wrapf(sdkerrors.ErrUnknownRequest, "unknown parameter key: %s", param.Key)
		}
	}

	if err := k.SetParams(ctx, updatedParams); err != nil {
		return nil, err
	}

	return &typesv2.MsgUpdateParamsProposalResponse{}, nil
}

// AirdropProposal executes an airdrop proposal using the x/gov v1 proposal interface
func (k msgServer) AirdropProposal(c context.Context, msg *typesv2.MsgAirdropProposal) (*typesv2.MsgAirdropProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	if k.GetAuthority() != msg.Authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "invalid authority; expected %s, got %s", k.GetAuthority(), msg.Authority)
	}

	err := k.HandleAirdropProposal(ctx, msg.Proposal)
	if err != nil {
		return nil, err
	}

	return &typesv2.MsgAirdropProposalResponse{}, nil
}

// UnhaltBridgeProposal executes an unhalt bridge proposal using the x/gov v1 proposal interface
func (k msgServer) UnhaltBridgeProposal(c context.Context, msg *typesv2.MsgUnhaltBridgeProposal) (*typesv2.MsgUnhaltBridgeProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	if k.GetAuthority() != msg.Authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "invalid authority; expected %s, got %s", k.GetAuthority(), msg.Authority)
	}

	err := k.HandleUnhaltBridgeProposal(ctx, msg.Proposal)
	if err != nil {
		return nil, err
	}

	return &typesv2.MsgUnhaltBridgeProposalResponse{}, nil

}

// SetCosmosBridgeableTokensProposal executes a set cosmos bridgeable tokens proposal using the x/gov v1 proposal interface
func (k msgServer) SetCosmosBridgeableTokensProposal(c context.Context, msg *typesv2.MsgSetCosmosBridgeableTokensProposal) (*typesv2.MsgSetCosmosBridgeableTokensProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	if k.GetAuthority() != msg.Authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "invalid authority; expected %s, got %s", k.GetAuthority(), msg.Authority)
	}

	err := k.HandleSetCosmosBridgeableTokensProposal(ctx, msg.Proposal)
	if err != nil {
		return nil, err
	}

	return &typesv2.MsgSetCosmosBridgeableTokensProposalResponse{}, nil
}

// DeleteCosmosBridgeableTokensProposal executes a delete cosmos bridgeable tokens proposal using the x/gov v1 proposal interface
func (k msgServer) DeleteCosmosBridgeableTokensProposal(c context.Context, msg *typesv2.MsgDeleteCosmosBridgeableTokensProposal) (*typesv2.MsgDeleteCosmosBridgeableTokensProposalResponse, error) {
	ctx := sdk.UnwrapSDKContext(c)
	if k.GetAuthority() != msg.Authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "invalid authority; expected %s, got %s", k.GetAuthority(), msg.Authority)
	}

	err := k.HandleDeleteCosmosBridgeableTokensProposal(ctx, msg.Proposal)
	if err != nil {
		return nil, err
	}

	return &typesv2.MsgDeleteCosmosBridgeableTokensProposalResponse{}, nil
}
