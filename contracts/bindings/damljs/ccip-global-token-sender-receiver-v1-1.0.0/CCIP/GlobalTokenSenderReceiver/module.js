"use strict";
/* eslint-disable-next-line no-unused-vars */
function __export(m) {
/* eslint-disable-next-line no-prototype-builtins */
    for (var p in m) if (!exports.hasOwnProperty(p)) exports[p] = m[p];
}
Object.defineProperty(exports, "__esModule", { value: true });

/* eslint-disable-next-line no-unused-vars */
var jtv = require('@mojotech/json-type-validation');
/* eslint-disable-next-line no-unused-vars */
var damlTypes = require('@daml/types');

var pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4 = require('@chainlink/canton-contracts/ccip-extension-api-v2-2.0.0');
var pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f = require('@chainlink/canton-contracts/splice-api-token-metadata-v1-1.0.0');
var pkg6feabd6c3535eaaa23c820efbdaed64e15d733bdbfc292b88225888162774cfb = require('@chainlink/canton-contracts/ccip-codec-v2-2.0.0');
var pkg9e70a8b3510d617f8a136213f33d6a903a10ca0eeec76bb06ba55d1ed9680f69 = require('@chainlink/canton-contracts/ghc-stdlib-DA-Internal-Template-1.0.0');
var pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984 = require('@chainlink/canton-contracts/ccip-client-api-v2-2.0.0');
var pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8 = require('@chainlink/canton-contracts/chainlink-api-2.0.0');
var pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133 = require('@chainlink/canton-contracts/ccip-user-v1-1.0.0');

exports.Execute = {
  decoder: damlTypes.lazyMemo(function () {
    return jtv.object({
      receiverParty: damlTypes.Party.decoder,
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).decoder,
      encodedMessage: damlTypes.Text.decoder,
      tokenTransfer: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverTokenTransferInput.decoder,
      ccvInputs: damlTypes.List(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverCCVInput).decoder,
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.decoder,
    });
  }),
  encode: function (__typed__) {
    return {
      receiverParty: damlTypes.Party.encode(__typed__.receiverParty),
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).encode(__typed__.routerCid),
      encodedMessage: damlTypes.Text.encode(__typed__.encodedMessage),
      tokenTransfer: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverTokenTransferInput.encode(__typed__.tokenTransfer),
      ccvInputs: damlTypes.List(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverCCVInput).encode(__typed__.ccvInputs),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.encode(__typed__.context),
    };
  },
};

exports.GetFee = {
  decoder: damlTypes.lazyMemo(function () {
    return jtv.object({
      senderParty: damlTypes.Party.decoder,
      destinationChainSelector: damlTypes.Numeric(0).decoder,
      message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage.decoder,
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).decoder,
      ccvSendInputs: damlTypes.List(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderCCVSendInput).decoder,
      tokenTransferInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderTokenTransferInput.decoder,
      executorInput: jtv.Decoder.withDefault(null, damlTypes.Optional(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderExecutorInput).decoder),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.decoder,
    });
  }),
  encode: function (__typed__) {
    return {
      senderParty: damlTypes.Party.encode(__typed__.senderParty),
      destinationChainSelector: damlTypes.Numeric(0).encode(__typed__.destinationChainSelector),
      message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage.encode(__typed__.message),
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).encode(__typed__.routerCid),
      ccvSendInputs: damlTypes.List(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderCCVSendInput).encode(__typed__.ccvSendInputs),
      tokenTransferInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderTokenTransferInput.encode(__typed__.tokenTransferInput),
      executorInput: damlTypes.Optional(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderExecutorInput).encode(__typed__.executorInput),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.encode(__typed__.context),
    };
  },
};

exports.GetRequiredCCVsForExecute = {
  decoder: damlTypes.lazyMemo(function () {
    return jtv.object({
      receiverParty: damlTypes.Party.decoder,
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).decoder,
      encodedMessage: damlTypes.Text.decoder,
      tokenPoolCid: damlTypes.ContractId(pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4.CCIP.InterfacesV2.TokenPool.ITokenPool).decoder,
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.decoder,
    });
  }),
  encode: function (__typed__) {
    return {
      receiverParty: damlTypes.Party.encode(__typed__.receiverParty),
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).encode(__typed__.routerCid),
      encodedMessage: damlTypes.Text.encode(__typed__.encodedMessage),
      tokenPoolCid: damlTypes.ContractId(pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4.CCIP.InterfacesV2.TokenPool.ITokenPool).encode(__typed__.tokenPoolCid),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.encode(__typed__.context),
    };
  },
};

exports.GetRequiredCCVsForSend = {
  decoder: damlTypes.lazyMemo(function () {
    return jtv.object({
      senderParty: damlTypes.Party.decoder,
      destinationChainSelector: damlTypes.Numeric(0).decoder,
      message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage.decoder,
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).decoder,
      tokenPoolCid: damlTypes.ContractId(pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4.CCIP.InterfacesV2.TokenPool.ITokenPool).decoder,
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.decoder,
    });
  }),
  encode: function (__typed__) {
    return {
      senderParty: damlTypes.Party.encode(__typed__.senderParty),
      destinationChainSelector: damlTypes.Numeric(0).encode(__typed__.destinationChainSelector),
      message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage.encode(__typed__.message),
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).encode(__typed__.routerCid),
      tokenPoolCid: damlTypes.ContractId(pkg289011bdbefe42c7dbea0a4f101127095e8b5f5281d45c84f6eca06de11689a4.CCIP.InterfacesV2.TokenPool.ITokenPool).encode(__typed__.tokenPoolCid),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.encode(__typed__.context),
    };
  },
};

exports.GlobalTokenSenderReceiver = damlTypes.assembleTemplate(
  {
    templateId: '#ccip-global-token-sender-receiver-v1:CCIP.GlobalTokenSenderReceiver:GlobalTokenSenderReceiver',
    templateIdWithPackageId: 'd09d33ca64edf54488c76cbaed9f0ed26f7f0d1c376cd9be989922c8eee199f1:CCIP.GlobalTokenSenderReceiver:GlobalTokenSenderReceiver',
    keyDecoder: jtv.constant(undefined),
    keyEncode: function () { throw 'EncodeError'; },
    decoder: damlTypes.lazyMemo(function () {
      return jtv.object({
        instanceId: damlTypes.Text.decoder,
        owner: damlTypes.Party.decoder,
        observers: damlTypes.List(damlTypes.Party).decoder,
        requiredCCVs: damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).decoder,
        optionalCCVs: damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).decoder,
        optionalThreshold: damlTypes.Int.decoder,
        receiverFinalityConfig: pkg6feabd6c3535eaaa23c820efbdaed64e15d733bdbfc292b88225888162774cfb.CCIP.CodecV2.FinalityConfig.FinalityConfig.decoder,
      });
    }),
    encode: function (__typed__) {
      return {
        instanceId: damlTypes.Text.encode(__typed__.instanceId),
        owner: damlTypes.Party.encode(__typed__.owner),
        observers: damlTypes.List(damlTypes.Party).encode(__typed__.observers),
        requiredCCVs: damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).encode(__typed__.requiredCCVs),
        optionalCCVs: damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).encode(__typed__.optionalCCVs),
        optionalThreshold: damlTypes.Int.encode(__typed__.optionalThreshold),
        receiverFinalityConfig: pkg6feabd6c3535eaaa23c820efbdaed64e15d733bdbfc292b88225888162774cfb.CCIP.CodecV2.FinalityConfig.FinalityConfig.encode(__typed__.receiverFinalityConfig),
      };
    },
    Archive: {
      template: function () { return exports.GlobalTokenSenderReceiver; },
      choiceName: 'Archive',
      argumentDecoder: damlTypes.lazyMemo(function () {
        return pkg9e70a8b3510d617f8a136213f33d6a903a10ca0eeec76bb06ba55d1ed9680f69.DA.Internal.Template.Archive.decoder;
      }),
      argumentEncode: function (__typed__) { return pkg9e70a8b3510d617f8a136213f33d6a903a10ca0eeec76bb06ba55d1ed9680f69.DA.Internal.Template.Archive.encode(__typed__); },
      resultDecoder: damlTypes.lazyMemo(function () {
        return damlTypes.Unit.decoder;
      }),
      resultEncode: function (__typed__) { return damlTypes.Unit.encode(__typed__); },
    },
    Execute: {
      template: function () { return exports.GlobalTokenSenderReceiver; },
      choiceName: 'Execute',
      argumentDecoder: damlTypes.lazyMemo(function () {
        return exports.Execute.decoder;
      }),
      argumentEncode: function (__typed__) { return exports.Execute.encode(__typed__); },
      resultDecoder: damlTypes.lazyMemo(function () {
        return pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverExecuteResult.decoder;
      }),
      resultEncode: function (__typed__) { return pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ReceiverExecuteResult.encode(__typed__); },
    },
    GetFee: {
      template: function () { return exports.GlobalTokenSenderReceiver; },
      choiceName: 'GetFee',
      argumentDecoder: damlTypes.lazyMemo(function () {
        return exports.GetFee.decoder;
      }),
      argumentEncode: function (__typed__) { return exports.GetFee.encode(__typed__); },
      resultDecoder: damlTypes.lazyMemo(function () {
        return pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderGetFeeResult.decoder;
      }),
      resultEncode: function (__typed__) { return pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderGetFeeResult.encode(__typed__); },
    },
    GetRequiredCCVsForExecute: {
      template: function () { return exports.GlobalTokenSenderReceiver; },
      choiceName: 'GetRequiredCCVsForExecute',
      argumentDecoder: damlTypes.lazyMemo(function () {
        return exports.GetRequiredCCVsForExecute.decoder;
      }),
      argumentEncode: function (__typed__) { return exports.GetRequiredCCVsForExecute.encode(__typed__); },
      resultDecoder: damlTypes.lazyMemo(function () {
        return damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).decoder;
      }),
      resultEncode: function (__typed__) { return damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).encode(__typed__); },
    },
    GetRequiredCCVsForSend: {
      template: function () { return exports.GlobalTokenSenderReceiver; },
      choiceName: 'GetRequiredCCVsForSend',
      argumentDecoder: damlTypes.lazyMemo(function () {
        return exports.GetRequiredCCVsForSend.decoder;
      }),
      argumentEncode: function (__typed__) { return exports.GetRequiredCCVsForSend.encode(__typed__); },
      resultDecoder: damlTypes.lazyMemo(function () {
        return damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).decoder;
      }),
      resultEncode: function (__typed__) { return damlTypes.List(pkgb9f630bb75179b06f350030282a2276259016da59ba60677b3a8280d854dc2d8.Chainlink.InstanceAddress.RawInstanceAddress).encode(__typed__); },
    },
    Send: {
      template: function () { return exports.GlobalTokenSenderReceiver; },
      choiceName: 'Send',
      argumentDecoder: damlTypes.lazyMemo(function () {
        return exports.Send.decoder;
      }),
      argumentEncode: function (__typed__) { return exports.Send.encode(__typed__); },
      resultDecoder: damlTypes.lazyMemo(function () {
        return pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.CCIPSendResult.decoder;
      }),
      resultEncode: function (__typed__) { return pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.CCIPSendResult.encode(__typed__); },
    },
  },
  pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.ICCIPSender,
  pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Receiver.ICCIPReceiver,
);

damlTypes.registerTemplate(exports.GlobalTokenSenderReceiver, ['d09d33ca64edf54488c76cbaed9f0ed26f7f0d1c376cd9be989922c8eee199f1', '#ccip-global-token-sender-receiver-v1']);

exports.Send = {
  decoder: damlTypes.lazyMemo(function () {
    return jtv.object({
      senderParty: damlTypes.Party.decoder,
      destinationChainSelector: damlTypes.Numeric(0).decoder,
      message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage.decoder,
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).decoder,
      feeTokenInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderFeeTokenInput.decoder,
      ccvSendInputs: damlTypes.List(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderCCVSendInput).decoder,
      tokenTransferInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderTokenTransferInput.decoder,
      executorInput: jtv.Decoder.withDefault(null, damlTypes.Optional(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderExecutorInput).decoder),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.decoder,
    });
  }),
  encode: function (__typed__) {
    return {
      senderParty: damlTypes.Party.encode(__typed__.senderParty),
      destinationChainSelector: damlTypes.Numeric(0).encode(__typed__.destinationChainSelector),
      message: pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.Canton2AnyMessage.encode(__typed__.message),
      routerCid: damlTypes.ContractId(pkgb8e4dfb8d64853c7f9aee4e93385462587745bdc703fceb750993f2723ebd984.CCIP.ClientV2.PerPartyRouter).encode(__typed__.routerCid),
      feeTokenInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderFeeTokenInput.encode(__typed__.feeTokenInput),
      ccvSendInputs: damlTypes.List(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderCCVSendInput).encode(__typed__.ccvSendInputs),
      tokenTransferInput: pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderTokenTransferInput.encode(__typed__.tokenTransferInput),
      executorInput: damlTypes.Optional(pkgc3e6ac359ed375c1e742eb6f0a1ad2435b6a678212c91509ff23dfa69d71f133.CCIP.UserV1.Sender.SenderExecutorInput).encode(__typed__.executorInput),
      context: pkg4ded6b668cb3b64f7a88a30874cd41c75829f5e064b3fbbadf41ec7e8363354f.Splice.Api.Token.MetadataV1.ChoiceContext.encode(__typed__.context),
    };
  },
};
