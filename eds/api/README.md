# CCIP Explicit Disclosure APIs

Since users are required to interact with contracts that they're not a stakeholder of, Explicit Disclosure APIs are
provided to users in order to grant them access. Users are required to query these APIs before sending/executing
messages.

While some of these APIs will be run by Chainlink Labs, **in the case of third-party token pools / CCVs / Executors, the
operator of these is required to run their own API and make it available to users.**

## Available APIs

### Global Canton CCIP API

The Global Canton CCIP API provides endpoints for users to query explicit disclosures for the global CCIP contracts, such as:

- FeeQuoter
- OnRamp
- OffRamp
- PerPartyRouterFactory
- RMNRemote
- TokenAdminRegistry

This API is only run by Chainlink Labs, and is made available for all users.

#### Receiver Check

> Endpoint: `POST /ccip/v1/global/message/receiverCheck`

This endpoint performs a best-effort check that a message receiver can interact with CCIP:
a version of each of the configured required package names (see `[ccip_api.receiver_check]`
in the EDS config) must be vetted by all participants hosting either the receiver party or
the CCIP owner party — the same vetting constraint a message submission applies to its
informees. Transporter and other senders can call this endpoint before sending a
message/token transfer to Canton, to warn users when the receiver would be unable to
execute the message (potentially sticking funds).

Including the CCIP owner party makes the verdict independent of which EDS instance serves
the check, and of per-validator vetting differences within the CCIP owner's own validators
(e.g. during an upgrade).

The check resolves the preferred packages for the configured required package names against
the receiver party via the `InteractiveSubmissionService.GetPreferredPackages` Ledger API.
Results are memoized (default 5 minutes), as the check actively reaches out to the EDS
node's participant.

The response contains:

- `valid`: whether the receiver can interact with the CCIP contracts through all required packages
- `packages`: the resolved preferred packages (name + version) for each required package name
  that could be resolved; partially populated when `valid` is false
- `missingPackages`: the required package names for which no commonly-vetted version exists
  across the participants hosting the receiver or the CCIP owner party
- `reason`: a human-readable explanation when `valid` is false

**Note**: This endpoint is optional. If the EDS operator has not configured the receiver check,
the endpoint returns `404`, which clients should treat as "not implemented" (non-blocking).
Similarly, `500` responses mean the check could not be performed (e.g. the EDS node's
participant is unreachable), not that the check failed.

#### PerPartyRouterFactory

> Endpoint: `POST /ccip/v1/global/perPartyRouter/factory`

This endpoint allows users to get an explicit disclosure for the CCIP per-party-router-factory.

It is required for a party to instantiate a per-party-router, which is required for sending and executing messages via
CCIP.

#### Look up a Token Pool on the Token Admin Registry

> Endpoint: `GET /ccip/v1/global/tokenAdminRegistry/token/{instrumentId}`

This allows the user to look up a token pool for a given instrument.

If the provided Instrument has a registered token pool, the API will return the instance address of the token pool.

If the token pool's operator has registered and API endpoint with the global EDS registry, then this will also return
the base URL for the token pool's API, which can be used to query for explicit disclosures from the token pool.

#### Send

> Endpoint: `POST /ccip/v1/global/message/send`

This endpoint allows the user to query the necessary disclosures for sending a message via CCIP.

#### Execute

> Endpoint: `POST /ccip/v1/global/message/execute`

This endpoint allows the user to query the necessary disclosures for executing a message via CCIP.

### Canton Token Pool API

The Canton Token Pool API is provided and run by the operator of a token pool, and provides endpoints for users to query
explicit disclosures for a specific token pool contract.

#### Send

> Endpoint: `POST /ccip/v1/external/tokenPool/{address}/send`

Send accepts the outgoing message including a token transfer.

It returns the necessary disclosures and inputs for the token pool, as well as a list of required CCVs that this token
transfer requires, which the user will need to query before actually sending the message.

#### Execute

> Endpoint: `POST /ccip/v1/external/tokenPool/{address}/execute`

Execute accepts the encoded message that is to-be-executed on Canton.

It returns the necessary disclosures and input for the token pool.

### Canton CCV API

The Canton CCV API is provided and run by the operator of a CCV, and provides endpoints for users to query explicit disclosures
for a specific CCV contract.

#### Send

> Endpoint: `POST /ccip/v1/external/ccv/{address}/send`

Send accepts the outgoing message, as well as a list of all CCVs that the sender and token pool require for this
message.

It returns the necessary disclosures and inputs for the CCV.

#### Execute

> Endpoint: `POST /ccip/v1/external/ccv/{address}/execute`

Execute accepts the encoded message that is to-be-executed on Canton.

It returns the necessary disclosures and inputs for the CCV.

### Canton Executor API

The Canton Executor API is provided and run by the operator of an Executor, and provides endpoints for users to query explicit
disclosures for a specific Executor contract.

#### Send

> Endpoint: `POST /ccip/v1/external/executor/{address}/send`

Send accepts the outgoing message, as well as a list of all CCVs that the sender and token pool require for this
message.

It returns the necessary disclosures and inputs for the Executor.

#### Execute

The Executor provides no API for execution, as it has no contract involved in the execution of a message on the
destination chain.

## Sending a message

### Overview

Sending a message from Canton requires the following API calls:

1. (If the message includes a token transfer) The user needs to query the Canton Token Pool API for the token's token pool to
   get the token pool disclosures along with a list of required CCVs for this token transfer.
    1. If the token pool is unknown, the user needs to query the global Canton CCIP API to look up the token pool for the
       token from the Token Admin Registry.
2. The user needs to query the global Canton CCIP API to get the disclosures for sending a message, providing the list of
   required CCVs from the previous step along with any sender-required CCVs that the sender-contract might require.
    1. The global Canton CCIP API will return the disclosures for sending a message
    2. Along with an aggregated list of all CCVs that are required for this message (this includes the sender-required
       CCVs, token-pool-required CCVs, and any default/lane-mandates CCVs that the global Canton CCIP API determines are
       required for this message based on the message content and the provided lists of required CCVs).
    3. If an Executor has been requested/specified for the message, then the global Canton CCIP API will also return the
       address of the Executor contract.
3. The user needs to query the Canton Executor API to get the disclosures for the Executor, providing the list of all CCVs that
   were returned by the previous step.
    1. The Canton Executor API accepts a list of CCVs along with the message, as an Executor can limit the CCVs that can be
       used with it. This allows the Executor to provide disclosures based on the specific CCVs that will be used with
       this message or reject the request if the provided CCVs are not compatible with this Executor.
4. The user needs to query the Canton CCV API for each CCV that was returned by the global Canton CCIP API.
5. The user submits the transaction to the Canton participant, which includes the message and all required disclosures
   from the previous steps, along with the necessary inputs for each of the TP,CCV, and Executor contracts which have
   been returned by their corresponding APIs.

### Diagram

```mermaid
---
title: Sending a message
config:
    sequence:
        messageAlign: center
        noteAlign: left
        noteMargin: 10
    
---

sequenceDiagram
    actor User
    participant TP as Canton Token Pool API
    participant CCIP as Global Canton CCIP API
    participant Executor as Canton Executor API
    participant CCV as Canton CCV API
    participant Canton as Canton Participant

    opt If token transfer
        opt If the token pool is unknown
            User ->>+ CCIP: GET /ccip/v1/global/tokenAdminRegistry/token/{instrumentId}
            CCIP -->>- User: Return
            note over User, CCIP: Returns: <br/> - instanceAddress: InstanceAddress of the pool <br/> - rawInstanceAddress: RawInstanceAddress of the pool <br/> - baseURL: URL of the token pool API
        end

        User ->>+ TP: POST /ccip/v1/external/tokenPool/{address}/send
        note over User, TP: Provide: <br/> - message: the message to be sent
        TP -->>- User: Return requiredCCVs
        note over User, TP: Returns: <br/> - requiredCCVs: List of CCVs that this token transfer requires <br/> - contractId: <br/> - instanceAddress: <br/> - rawInstanceAddress: <br/> - disclosedContracts[]
    end

    User ->>+ CCIP: POST /ccip/v1/global/message/send
    note over User, CCIP: Provide: <br/> - message: the message to be sent <br/> - senderRequiredCCVs: List of CCVs that the sender requires <br/> - tokenPoolRequiredCCVs: List of CCVs that the token pool requires
    CCIP -->>- User: Return
    note over User, CCIP: Returns: <br/> - ccvs[]: <br/> ---- instanceAddress: <br/> ---- rawInstanceAddress: <br/> ---- baseURL: URL of the Canton CCV API <br/> - disclosedContracts[]

    User ->>+ Executor: POST /ccip/v1/external/executor/{address}/send
    note over User, Executor: Provide: <br/> - message: the message to be sent <br/> - ccvs[]: List of all CCVs that will be used for this message
    Executor -->>- User: Return
    note over User, Executor: Returns: <br/> - contractId: <br/> - instanceAddress: <br/> - rawInstanceAddress: <br/> - disclosedContracts[]

    loop For each CCV
        User ->>+ CCV: POST /ccip/v1/external/ccv/{address}/send
        note over User, CCV: Provide: <br/> - message: the message to be sent
        CCV -->>- User: Return
        note over User, CCV: Returns: <br/> - contractId: <br/> - instanceAddress: <br/> - rawInstanceAddress: <br/> - disclosedContracts[]
    end

    User ->> Canton: Submit Transaction
    note over User, Canton: The user submits the transaction to the Canton participant, which includes the message and all required disclosures from the previous steps. <br/> Along with the necessary inputs for each of the TP,CCV, and Executor contracts which have been returned by their corresponding APIs.

```

## Executing a message

### Overview

Executing a message on Canton requires the following API calls:

1. The user queries the global Canton CCIP API, providing the encoded message itself and a list of addresses of all CCVs that
   have verified this message.
    1. The global Canton CCIP API will return the disclosures for all global CCIP contracts that are relevant for execution
    2. If the message contains a token transfer, it will also return the Token Pool that's registered for the token
       being transferred.
2. The user needs to query the Canton Token Pool API for the token pool of the transferred token, providing the encoded
   message.
3. The user needs to query the Canton CCV API for each CCV that verified this message to get the disclosures for execution,
   providing the encoded message to each CCV's Canton CCV API.
4. The user submits the transaction to their Canton participant, which includes the message and all required disclosures
   from the previous steps, along with the necessary inputs for each of the TP and CCV contracts which have been
   returned by their corresponding APIs.

### Diagram

```mermaid
---
title: Executing a message
config:
    sequence:
        messageAlign: center
        noteAlign: left
        noteMargin: 10
---

sequenceDiagram
    actor User
    participant CCIP as Global Canton CCIP API
    participant TP as Canton Token Pool API
    participant CCV as Canton CCV API
    participant Canton as Canton Participant

    User ->>+ CCIP: POST /ccip/v1/global/message/execute
    note over User, CCIP: Provide: <br/> - encodedMessage: the encoded message to-be-executed
    CCIP -->>- User: Return
    note over User, CCIP: Returns: <br/> - tokenPool: <br/> ---- instanceAddress: <br/> ---- rawInstanceAddress: <br/> - disclosedContracts[]

    User ->>+ TP: POST /ccip/v1/external/tokenPool/{address}/execute
    note over User, TP: Provide: <br/> - encodedMessage: the encoded message to-be-executed
    TP -->>- User: Return
    note over User, TP: Returns: <br/> - contractId: <br/> - instanceAddress: <br/> - rawInstanceAddress: <br/> - disclosedContracts[]

    loop For each CCV
        User ->>+ CCV: POST /ccip/v1/external/ccv/{address}/execute
        note over User, CCV: Provide: <br/> - encodedMessage: the encoded message to-be-executed
        CCV -->>- User: Return
        note over User, CCV: Returns: <br/> - contractId: <br/> - instanceAddress: <br/> - rawInstanceAddress: <br/> - disclosedContracts[]
    end

    User ->> Canton: Submit Transaction
    note over User, Canton: The user submits the transaction to the Canton participant, which includes the message and verifier results and all required disclosures from the previous steps. <br/> Along with the necessary inputs for each of the TP,CCV, and Executor contracts which have been returned by their corresponding APIs.

```

## EDS URL Discovery

This standard expects third-party operators of Token Pools, CCVs, and Executors to run their own APIs for their
contracts, which users can query to get the necessary disclosures. In order for a user to be able to query these APIs,
they need to know the API URL endpoint for these contracts.

To determine the correct endpoint to query for a specific contract, users should inspect the `RawInstanceAddress` of a
contract which is in the form of `prefix@{ownerParty}`. Where each `ownerParty` indicates a different API endpoint to
query for disclosures related to this contract. The mapping of `ownerParty` to API endpoint has to be done off-ledger by
the user.

In order to facilitate this mapping, operators of third-party contracts are expected to create a CNS entry for their
party, with the key being `ccip.chain.link/edsUrls` and the value being a comma-separated list of URLs.
