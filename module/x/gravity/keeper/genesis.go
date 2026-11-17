package keeper

import (
	"fmt"

	errorsmod "cosmossdk.io/errors"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/Gravity-Bridge/Gravity-Bridge/module/x/gravity/types"
)

func initBridgeDataFromGenesis(ctx sdk.Context, k Keeper, data types.GenesisState) {
	// reset valsets in state
	highest := uint64(0)
	for _, vs := range data.Valsets {
		if vs.Nonce > highest {
			highest = vs.Nonce
		}
		k.StoreValset(ctx, vs)
	}
	k.SetLatestValsetNonce(ctx, highest)

	// reset valset confirmations in state
	for _, conf := range data.ValsetConfirms {
		k.SetValsetConfirm(ctx, conf)
	}

	// reset batches in state
	for _, batch := range data.Batches {
		// TODO: block height?
		intBatch, err := batch.ToInternal()
		if err != nil {
			panic(errorsmod.Wrapf(err, "unable to make batch internal: %v", batch))
		}
		k.StoreBatch(ctx, *intBatch)
	}

	// reset batch confirmations in state
	for _, conf := range data.BatchConfirms {
		conf := conf
		k.SetBatchConfirm(ctx, &conf)
	}

	// reset logic calls in state
	for _, call := range data.LogicCalls {
		k.SetOutgoingLogicCall(ctx, call)
	}

	// reset logic call confirmations in state
	for _, conf := range data.LogicCallConfirms {
		conf := conf
		k.SetLogicCallConfirm(ctx, &conf)
	}
}

// InitGenesis starts a chain from a genesis state
// nolint: gocyclo
func InitGenesis(ctx sdk.Context, k Keeper, data types.GenesisState) {
	err := k.SetParams(ctx, *data.Params)
	if err != nil {
		panic(errorsmod.Wrap(err, "failed to set params"))
	}

	// restore various nonces, this MUST match GravityNonces in genesis
	k.SetLatestValsetNonce(ctx, data.GravityNonces.LatestValsetNonce)
	k.setLastObservedEventNonce(ctx, data.GravityNonces.LastObservedNonce)
	k.SetLastSlashedValsetNonce(ctx, data.GravityNonces.LastSlashedValsetNonce)
	k.SetLastSlashedBatchBlock(ctx, data.GravityNonces.LastSlashedBatchBlock)
	k.SetLastSlashedLogicCallBlock(ctx, data.GravityNonces.LastSlashedLogicCallBlock)
	k.setID(ctx, data.GravityNonces.LastTxPoolId, []byte(types.KeyLastTXPoolID))
	k.setID(ctx, data.GravityNonces.LastBatchId, []byte(types.KeyLastOutgoingBatchID))

	initBridgeDataFromGenesis(ctx, k, data)

	// reset pool transactions in state
	for _, tx := range data.UnbatchedTransfers {
		intTx, err := tx.ToInternal()
		if err != nil {
			panic(errorsmod.Wrapf(err, "invalid unbatched tx: %v", tx))
		}
		if err := k.addUnbatchedTX(ctx, intTx); err != nil {
			panic(err)
		}
	}

	// reset attestations in state
	for _, att := range data.Attestations {
		att := att
		claim, err := k.UnpackAttestationClaim(&att)
		if err != nil {
			panic("couldn't cast to claim")
		}

		// If claim_type and claim_components are missing (legacy genesis), populate them now.
		if att.ClaimType == types.CLAIM_TYPE_UNSPECIFIED || att.ClaimComponents == nil {
			att.ClaimType = claim.GetType()
			components, err := types.ExtractClaimHashComponents(claim)
			if err != nil {
				panic(fmt.Errorf("error when extracting ClaimHashComponents: %v", err))
			}
			att.ClaimComponents = components
		}

		// TODO: block height?
		hash, err := claim.ClaimHash()
		if err != nil {
			panic(fmt.Errorf("error when computing ClaimHash for %v", hash))
		}
		k.SetAttestation(ctx, claim.GetEventNonce(), hash, &att)
	}

	// reset attestation state of specific validators
	// this must be done after the above to be correct
	for _, att := range data.Attestations {
		att := att
		claim, err := k.UnpackAttestationClaim(&att)
		if err != nil {
			panic("couldn't cast to claim")
		}
		/*
			reconstruct the latest event nonce for every validator
			if somehow this genesis state is saved when all attestations
			have been cleaned up GetLastEventNonceByValidator handles that case

			if we were to save and load the last event nonce for every validator
			then we would need to carry that state forever across all chain restarts
			but since we've already had to handle the edge case of new validators joining
			while all attestations have already been cleaned up we can do this instead and
			not carry around every validator's event nonce counter forever.
		*/
		for _, vote := range att.Votes {
			val, err := sdk.ValAddressFromBech32(vote)
			if err != nil {
				panic(err)
			}
			last := k.GetLastEventNonceByValidator(ctx, val)
			if claim.GetEventNonce() > last {
				k.SetLastEventNonceByValidator(ctx, val, claim.GetEventNonce())
			}
		}
	}

	// reset delegate keys in state
	if hasDuplicates(data.DelegateKeys) {
		panic("Duplicate delegate key found in Genesis!")
	}
	for _, keys := range data.DelegateKeys {
		err := keys.ValidateBasic()
		if err != nil {
			panic("Invalid delegate key in Genesis!")
		}
		val, err := sdk.ValAddressFromBech32(keys.Validator)
		if err != nil {
			panic(err)
		}
		ethAddr, err := types.NewEthAddress(keys.EthAddress)
		if err != nil {
			panic(err)
		}

		orch, err := sdk.AccAddressFromBech32(keys.Orchestrator)
		if err != nil {
			panic(err)
		}

		// set the orchestrator address
		k.SetOrchestratorValidator(ctx, val, orch)
		// set the ethereum address
		k.SetEthAddressForValidator(ctx, val, *ethAddr)
	}

	// populate state with remapped ERC20 addresses (set by the recovery upgrade)
	for i, hexAddr := range data.RemappedErc20S {
		addr, err := types.NewEthAddress(hexAddr)
		if err != nil {
			panic(fmt.Errorf("invalid remapped ERC20 address in genesis for item %d: %s: %v", i, hexAddr, err))
		}
		k.SetRemappedERC20(ctx, *addr)
	}

	// populate state with cosmos originated denom-erc20 mapping
	// Note: This should happen after populating the remapped ERC20s to ensure there are no
	// collisions during the validation step
	for i, item := range data.Erc20ToDenoms {
		ethAddr, err := types.NewEthAddress(item.Erc20)
		if err != nil {
			panic(fmt.Errorf("invalid erc20 address in Erc20ToDenoms for item %d: %s", i, item.Erc20))
		}
		if err := types.ValidateStrictDenom(item.Denom); err != nil {
			panic(errorsmod.Wrapf(err, "invalid denom in genesis state: %s", item.Denom))
		}
		if err := k.setCosmosOriginatedMapping(ctx, item.Denom, *ethAddr); err != nil {
			panic(errorsmod.Wrapf(err, "invalid cosmos-originated mapping in genesis state for denom %q", item.Denom))
		}
	}

	// populate state with the CosmosBridgeableTokens allowlist
	for _, metadata := range data.CosmosBridgeableTokens {
		if err := metadata.Validate(); err != nil {
			panic(errorsmod.Wrapf(err, "invalid CosmosBridgeableTokens metadata in genesis state for denom %q", metadata.Base))
		}
		k.bankKeeper.SetDenomMetaData(ctx, metadata)
		k.SetCosmosBridgeableToken(ctx, metadata)
	}
	if err := k.assertCosmosBridgeableTokensConsistent(ctx); err != nil {
		panic(errorsmod.Wrap(err, "CosmosBridgeableTokens post-genesis consistency check failed"))
	}
	// The mappings and allowlist are imported independently, so check them against each other
	if err := ValidateCrossListIntegrity(ctx, k); err != nil {
		panic(errorsmod.Wrap(err, "cosmos-originated mappings inconsistent with CosmosBridgeableTokens in genesis state"))
	}

	// now that we have the denom-erc20 mapping we need to validate
	// that the valset reward is possible and cosmos originated remove
	// this if you want a non-cosmos originated reward
	params, err := k.GetParams(ctx)
	if err != nil {
		panic(errorsmod.Wrap(err, "failed to get params"))
	}
	valsetReward := params.ValsetReward
	if valsetReward.IsValid() && !valsetReward.IsZero() {
		if err := types.ValidateStrictDenom(valsetReward.Denom); err != nil {
			panic(errorsmod.Wrapf(err, "invalid valset reward denom in genesis state"))
		}
		_, exists := k.getCosmosOriginatedERC20ForDenom(ctx, valsetReward.Denom)
		if !exists {
			panic("Invalid Cosmos originated denom for valset reward")
		}
	}

	for _, forward := range data.PendingIbcAutoForwards {
		err := k.addPendingIbcAutoForward(ctx, forward, forward.Token.Denom)
		if err != nil {
			panic(fmt.Errorf("unable to restore pending ibc auto forward (%v) to store: %v", forward, err))
		}
	}
}

func hasDuplicates(d []types.MsgSetOrchestratorAddress) bool {
	ethMap := make(map[string]struct{}, len(d))
	orchMap := make(map[string]struct{}, len(d))
	// creates a hashmap then ensures that the hashmap and the array
	// have the same length, this acts as an O(n) duplicates check
	for i := range d {
		ethMap[d[i].EthAddress] = struct{}{}
		orchMap[d[i].Orchestrator] = struct{}{}
	}
	return len(ethMap) != len(d) || len(orchMap) != len(d)
}

// ExportGenesis exports all the state needed to restart the chain
// from the current state of the chain
func ExportGenesis(ctx sdk.Context, k Keeper) types.GenesisState {
	var (
		p, err             = k.GetParams(ctx)
		calls              = k.GetOutgoingLogicCalls(ctx)
		batches            = k.GetOutgoingTxBatches(ctx)
		valsets            = k.GetValsets(ctx)
		attmap, attKeys    = k.GetAttestationMapping(ctx)
		vsconfs            = []types.MsgValsetConfirm{}
		batchconfs         = []types.MsgConfirmBatch{}
		callconfs          = []types.MsgConfirmLogicCall{}
		attestations       = []types.Attestation{}
		delegates          = k.GetDelegateKeys(ctx)
		erc20ToDenoms      = []types.ERC20ToDenom{}
		unbatchedTransfers = k.GetUnbatchedTransactions(ctx)
		pendingForwards    = k.PendingIbcAutoForwards(ctx, 0)
	)
	if err != nil {
		panic(errorsmod.Wrap(err, "failed to get params"))
	}
	var forwards []types.PendingIbcAutoForward
	for _, forward := range pendingForwards {
		forwards = append(forwards, *forward)
	}

	// export valset confirmations from state
	for _, vs := range valsets {
		// TODO: set height = 0?
		vsconfs = append(vsconfs, k.GetValsetConfirms(ctx, vs.Nonce)...)
	}

	// export batch confirmations from state
	extBatches := make([]types.OutgoingTxBatch, len(batches))
	for i, batch := range batches {
		// TODO: set height = 0?
		batchconfs = append(batchconfs,
			k.GetBatchConfirmByNonceAndTokenContract(ctx, batch.BatchNonce, batch.TokenContract)...)
		extBatches[i] = batch.ToExternal()
	}

	// export logic call confirmations from state
	for _, call := range calls {
		// TODO: set height = 0?
		callconfs = append(callconfs,
			k.GetLogicConfirmsByInvalidationIdAndNonce(ctx, call.InvalidationId, call.InvalidationNonce)...)
	}

	// export attestations from state
	for _, key := range attKeys {
		// TODO: set height = 0?
		attestations = append(attestations, attmap[key]...)
	}

	// export erc20 to denom relations
	k.IterateCosmosOriginatedMappings(ctx, func(denom string, erc20 *types.EthAddress) bool {
		erc20ToDenoms = append(erc20ToDenoms, types.ERC20ToDenom{Erc20: erc20.GetAddress().Hex(), Denom: denom})
		return false
	})

	// export remapped ERC20 addresses
	var remappedERC20s []string
	k.IterateRemappedERC20s(ctx, func(addr types.EthAddress) bool {
		remappedERC20s = append(remappedERC20s, addr.GetAddress().Hex())
		return false
	})

	// export the CosmosBridgeableTokens allowlist
	cosmosBridgeableTokens := k.GetAllCosmosBridgeableTokens(ctx)

	unbatchedTxs := make([]types.OutgoingTransferTx, len(unbatchedTransfers))
	for i, v := range unbatchedTransfers {
		unbatchedTxs[i] = v.ToExternal()
	}

	//nolint: exhaustruct
	return types.GenesisState{
		Params: &p,
		GravityNonces: types.GravityNonces{
			LatestValsetNonce:         k.GetLatestValsetNonce(ctx),
			LastObservedNonce:         k.GetLastObservedEventNonce(ctx),
			LastSlashedValsetNonce:    k.GetLastSlashedValsetNonce(ctx),
			LastSlashedBatchBlock:     k.GetLastSlashedBatchBlock(ctx),
			LastSlashedLogicCallBlock: k.GetLastSlashedLogicCallBlock(ctx),
			LastTxPoolId:              k.getID(ctx, types.KeyLastTXPoolID),
			LastBatchId:               k.getID(ctx, types.KeyLastOutgoingBatchID),
		},
		Valsets:                valsets,
		ValsetConfirms:         vsconfs,
		Batches:                extBatches,
		BatchConfirms:          batchconfs,
		LogicCalls:             calls,
		LogicCallConfirms:      callconfs,
		Attestations:           attestations,
		DelegateKeys:           delegates,
		Erc20ToDenoms:          erc20ToDenoms,
		UnbatchedTransfers:     unbatchedTxs,
		PendingIbcAutoForwards: forwards,
		RemappedErc20S:         remappedERC20s,
		CosmosBridgeableTokens: cosmosBridgeableTokens,
	}
}
