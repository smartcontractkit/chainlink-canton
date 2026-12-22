// Generated from ../../CCIP/GlobalTokenSenderReceiver/module.daml

/* eslint-disable @typescript-eslint/camelcase */
/* eslint-disable @typescript-eslint/no-namespace */
/* eslint-disable @typescript-eslint/no-use-before-define */
import * as jtv from '@mojotech/json-type-validation';
import * as damlTypes from '@daml/types';

import * as pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4 from '@chainlink/canton-contracts/ccip-extension-api-v2-2.0.0';
import * as pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f from '@chainlink/canton-contracts/splice-api-token-metadata-v1-1.0.0';
import * as pkg6feabd6c3535eaaa23c820efbdaed64e15d733bdbfc292b88225888162774cfb from '@chainlink/canton-contracts/ccip-codec-v2-2.0.0';
import * as pkg9e70a8b3510d617f8a136213f33d6a903a10ca0eeec76bb06ba55d1ed9680f69 from '@chainlink/canton-contracts/ghc-stdlib-DA-Internal-Template-1.0.0';
import * as pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984 from '@chainlink/canton-contracts/ccip-client-api-v2-2.0.0';
import * as pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8 from '@chainlink/canton-contracts/chainlink-api-2.0.0';
import * as pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133 from '@chainlink/canton-contracts/ccip-user-v1-1.0.0';

export declare type Execute = {
  receiverParty: damlTypes.Party,
  routerCid: damlTypes.ContractId<pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter>,
  encodedMessage: string,
  tokenTransfer: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverTokenTransferInput,
  ccvInputs: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverCCVInput[],
  context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext,
}

export declare const Execute:
  damlTypes.Serializable<Execute>

export declare type GetFee = {
  senderParty: damlTypes.Party,
  destinationChainSelector: damlTypes.Numeric,
  message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage,
  routerCid: damlTypes.ContractId<pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter>,
  ccvSendInputs: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderCCVSendInput[],
  tokenTransferInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderTokenTransferInput,
  executorInput: damlTypes.Optional<pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderExecutorInput>,
  context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext,
}

export declare const GetFee:
  damlTypes.Serializable<GetFee>

export declare type GetRequiredCCVsForExecute = {
  receiverParty: damlTypes.Party,
  routerCid: damlTypes.ContractId<pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter>,
  encodedMessage: string,
  tokenPoolCid: damlTypes.ContractId<pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4.CCIP.InterfacesV2.TokenPool.ITokenPool>,
  context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext,
}

export declare const GetRequiredCCVsForExecute:
  damlTypes.Serializable<GetRequiredCCVsForExecute>

export declare type GetRequiredCCVsForSend = {
  senderParty: damlTypes.Party,
  destinationChainSelector: damlTypes.Numeric,
  message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage,
  routerCid: damlTypes.ContractId<pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter>,
  tokenPoolCid: damlTypes.ContractId<pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4.CCIP.InterfacesV2.TokenPool.ITokenPool>,
  context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext,
}

export declare const GetRequiredCCVsForSend:
  damlTypes.Serializable<GetRequiredCCVsForSend>

export declare type GlobalTokenSenderReceiver = {
  instanceId: string,
  owner: damlTypes.Party,
  observers: damlTypes.Party[],
  requiredCCVs: pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress[],
  optionalCCVs: pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress[],
  optionalThreshold: damlTypes.Int,
  receiverFinalityConfig: pkg6feabd6c3535eaaa23c820efbdaed64e15d733bdbfc292b88225888162774cfb.CCIP.CodecV2.FinalityConfig.FinalityConfig,
}

export declare interface GlobalTokenSenderReceiverInterface {
  Archive: 
    damlTypes.Choice<GlobalTokenSenderReceiver, pkg9e70a8b3510d617f8a136213f33d6a903a10ca0eeec76bb06ba55d1ed9680f69.DA.Internal.Template.Archive, {}, undefined> &
    damlTypes.ChoiceFrom<damlTypes.Template<GlobalTokenSenderReceiver, undefined>>;
  Execute: 
    damlTypes.Choice<GlobalTokenSenderReceiver, Execute, pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverExecuteResult, undefined> &
    damlTypes.ChoiceFrom<damlTypes.Template<GlobalTokenSenderReceiver, undefined>>;
  GetFee: 
    damlTypes.Choice<GlobalTokenSenderReceiver, GetFee, pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderGetFeeResult, undefined> &
    damlTypes.ChoiceFrom<damlTypes.Template<GlobalTokenSenderReceiver, undefined>>;
  GetRequiredCCVsForExecute: 
    damlTypes.Choice<GlobalTokenSenderReceiver, GetRequiredCCVsForExecute, pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress[], undefined> &
    damlTypes.ChoiceFrom<damlTypes.Template<GlobalTokenSenderReceiver, undefined>>;
  GetRequiredCCVsForSend: 
    damlTypes.Choice<GlobalTokenSenderReceiver, GetRequiredCCVsForSend, pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress[], undefined> &
    damlTypes.ChoiceFrom<damlTypes.Template<GlobalTokenSenderReceiver, undefined>>;
  Send: 
    damlTypes.Choice<GlobalTokenSenderReceiver, Send, pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.CCIPSendResult, undefined> &
    damlTypes.ChoiceFrom<damlTypes.Template<GlobalTokenSenderReceiver, undefined>>;
}
export declare const GlobalTokenSenderReceiver:
  damlTypes.Template<GlobalTokenSenderReceiver, undefined, '#ccip-global-token-sender-receiver-v1:CCIP.GlobalTokenSenderReceiver:GlobalTokenSenderReceiver'> &
  damlTypes.ToInterface<GlobalTokenSenderReceiver, pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.ICCIPSender | pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ICCIPReceiver> &
  GlobalTokenSenderReceiverInterface

export declare type Send = {
  senderParty: damlTypes.Party,
  destinationChainSelector: damlTypes.Numeric,
  message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage,
  routerCid: damlTypes.ContractId<pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter>,
  feeTokenInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderFeeTokenInput,
  ccvSendInputs: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderCCVSendInput[],
  tokenTransferInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderTokenTransferInput,
  executorInput: damlTypes.Optional<pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderExecutorInput>,
  context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext,
}

export declare const Send:
  damlTypes.Serializable<Send>
