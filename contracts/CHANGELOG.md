# Changelog

## [2.4.0](https://github.com/smartcontractkit/chainlink-canton/compare/contracts/v2.3.0...contracts/v2.4.0) (2026-12-23)


### Features

* **contracts:** Add JS/TypeScript bindings ([#1265](https://github.com/smartcontractkit/chainlink-canton/issues/1265)) ([d6b739e](https://github.com/smartcontractkit/chainlink-canton/commit/d6b739e938382ecd0939d4b43bb810966f14047f))
* **contracts:** Add option to retract packages ([#1311](https://github.com/smartcontractkit/chainlink-canton/issues/1311)) ([390a91d](https://github.com/smartcontractkit/chainlink-canton/commit/390a91dc81fc96d7d46f1c8a0445428c16f3b3a4))
* **contracts:** Allow GlobalTokenSenderReceiver to be owned by third-party ([#1344](https://github.com/smartcontractkit/chainlink-canton/issues/1344)) ([393bb19](https://github.com/smartcontractkit/chainlink-canton/commit/393bb196d37d0ec5639243c24ca75366fa07ccb7))
* **contracts:** Clarify ICCIPReceiver & ICCIPSender caller behavior ([#1342](https://github.com/smartcontractkit/chainlink-canton/issues/1342)) ([4217311](https://github.com/smartcontractkit/chainlink-canton/commit/4217311ba0f89cb60a1b1064f45a55b9af996b85))
* MCMS Treasury helper contract for fees ([#786](https://github.com/smartcontractkit/chainlink-canton/issues/786)) ([c92ccc4](https://github.com/smartcontractkit/chainlink-canton/commit/c92ccc4c443f4515fcd9941d4d8e50f0bdb7896a))


### Bug Fixes

* **contracts:** Harden artifact drift checks ([#1322](https://github.com/smartcontractkit/chainlink-canton/issues/1322)) ([bb048e5](https://github.com/smartcontractkit/chainlink-canton/commit/bb048e5f9b5fb1afe416ba186f1a5a703061c718))
* **contracts:** Keep the lock-release pool's change labelled on release ([#1266](https://github.com/smartcontractkit/chainlink-canton/issues/1266)) ([6ccedfd](https://github.com/smartcontractkit/chainlink-canton/commit/6ccedfd213a3b3dd1aca85a74c8d17f62d23c582))
* **contracts:** Release registry burn-mint and lock-release pools v2.0.1 ([#1441](https://github.com/smartcontractkit/chainlink-canton/issues/1441)) ([2363e14](https://github.com/smartcontractkit/chainlink-canton/commit/2363e14cab9cb5f5f8613d726edc0bc97716389b))
* **mcms:** Don't clear pending timelock operations on SetRoot ([#1088](https://github.com/smartcontractkit/chainlink-canton/issues/1088)) ([59968bf](https://github.com/smartcontractkit/chainlink-canton/commit/59968bf33213c423f1da05c895f2006e1b3424af))

## [2.3.0](https://github.com/smartcontractkit/chainlink-canton/compare/contracts/v2.2.0...contracts/v2.3.0) (2026-11-18)


### Features

* Add Global Token Sender Receiver contract ([#1235](https://github.com/smartcontractkit/chainlink-canton/issues/1235)) ([a66a3e2](https://github.com/smartcontractkit/chainlink-canton/commit/a66a3e29320943ded68a15d3564e9659efcabfb7))
* **contracts:** Accept pending lock transfers in LRTP ([#1199](https://github.com/smartcontractkit/chainlink-canton/issues/1199)) ([fa58b01](https://github.com/smartcontractkit/chainlink-canton/commit/fa58b016268b20fcbe7b9e459d58cbb70e059add))
* **contracts:** Decouple registry pools from ccip-core via APIV2 interfaces; fresh -v2 lineage ([#1222](https://github.com/smartcontractkit/chainlink-canton/issues/1222)) ([f4a0aa9](https://github.com/smartcontractkit/chainlink-canton/commit/f4a0aa9408be5ae437675f8cda8a39a5d3c87f01))
* **contracts:** Deploy LinkTokenAdmin and registry burn-mint pool from FactoryV2 ([#1225](https://github.com/smartcontractkit/chainlink-canton/issues/1225)) ([16fbaf9](https://github.com/smartcontractkit/chainlink-canton/commit/16fbaf997442d5b40900024c92bd73b846a9092d))
* **contracts:** Deploy registry rate limiters from FactoryV2 ([#1236](https://github.com/smartcontractkit/chainlink-canton/issues/1236)) ([f101324](https://github.com/smartcontractkit/chainlink-canton/commit/f101324ded92a0a6e5ae244573253fba7e18a043))
* **contracts:** MCMS-governed LinkTokenAdmin for registry-issued LINK ([#1113](https://github.com/smartcontractkit/chainlink-canton/issues/1113)) ([ad4f03c](https://github.com/smartcontractkit/chainlink-canton/commit/ad4f03c7090ea4f5b2ea9a0189b36cbc39b67a81))
* **deployment:** Deploy and govern LinkTokenAdmin through MCMS ([#1227](https://github.com/smartcontractkit/chainlink-canton/issues/1227)) ([aaed779](https://github.com/smartcontractkit/chainlink-canton/commit/aaed7798db8f230f5450c8c5f3b7f2f308b38bf0))


### Bug Fixes

* Bind registry to configued address  ([#1259](https://github.com/smartcontractkit/chainlink-canton/issues/1259)) ([9b6b638](https://github.com/smartcontractkit/chainlink-canton/commit/9b6b638b6b6507ae754644fa954c85779e2c99bc))
* **contracts:** Carry accept-step sender change into LockOrBurn result ([#1218](https://github.com/smartcontractkit/chainlink-canton/issues/1218)) ([03e0f46](https://github.com/smartcontractkit/chainlink-canton/commit/03e0f46f45d9d362e0561c75b4b9e3b4b822ff08))
* **contracts:** Reuse accepted TAR admin in Initialize; validate timeouts and rate limits ([#1221](https://github.com/smartcontractkit/chainlink-canton/issues/1221)) ([90c3b76](https://github.com/smartcontractkit/chainlink-canton/commit/90c3b76ff5d9899b73e6b8dedd2d683adc4ab60a))

## [2.2.0](https://github.com/smartcontractkit/chainlink-canton/compare/contracts/v2.1.1...contracts/v2.2.0) (2026-10-26)


### Features

* **cli:** Add CCIPReceiver administration commands ([#1066](https://github.com/smartcontractkit/chainlink-canton/issues/1066)) ([a73abfa](https://github.com/smartcontractkit/chainlink-canton/commit/a73abfa549238e32b97d009d948229971742877e))
* **contracts:** PoolReceiveMetadata to Registry LnR TP ([#1097](https://github.com/smartcontractkit/chainlink-canton/issues/1097)) ([7fa56f1](https://github.com/smartcontractkit/chainlink-canton/commit/7fa56f19e7905caef8cdc84ff7af4225e09df7e5))
* **contracts:** Release registry pool DARs 1.0.0 ([#1169](https://github.com/smartcontractkit/chainlink-canton/issues/1169)) ([7cf4a95](https://github.com/smartcontractkit/chainlink-canton/commit/7cf4a95244c71b563000db8f8901158f288d868d))


### Bug Fixes

* **contracts:** Add MCMS dispatch for SetPoolReceiveMetadata in registry LnR pool ([#1170](https://github.com/smartcontractkit/chainlink-canton/issues/1170)) ([33d0d6b](https://github.com/smartcontractkit/chainlink-canton/commit/33d0d6b78f7a5c329955f79eeb0859891ef7eeab))
* **rate limiters:** Cap refills at maxInt64 ([#1102](https://github.com/smartcontractkit/chainlink-canton/issues/1102)) ([846535f](https://github.com/smartcontractkit/chainlink-canton/commit/846535f26498ef6b73cf03d7be2f8e7c5ea4ed38))

## [2.1.1](https://github.com/smartcontractkit/chainlink-canton/compare/contracts/v2.1.0...contracts/v2.1.1) (2026-09-22)


### Features

* **cli:** Add external party onboarding and signing support ([#946](https://github.com/smartcontractkit/chainlink-canton/issues/946)) ([ad6d200](https://github.com/smartcontractkit/chainlink-canton/commit/ad6d200df65afb1ff1f0f5c860a27b088bb0b7dc))

### Bug Fixes

* **contracts:** Make RateLimiter lastUpdated an optional parameter ([#1065](https://github.com/smartcontractkit/chainlink-canton/issues/1065)) ([b8badb0](https://github.com/smartcontractkit/chainlink-canton/commit/b8badb06d2561903684887ad5d2148e313c8f429))

## [2.1.0](https://github.com/smartcontractkit/chainlink-canton/compare/contracts/v2.0.0...contracts/v2.1.0) (2026-09-10)


### Features

* **contracts:** Add PerPartyRouter InstanceId namespace ([#913](https://github.com/smartcontractkit/chainlink-canton/issues/913)) ([d3cff3b](https://github.com/smartcontractkit/chainlink-canton/commit/d3cff3bccaf5fe37b3fef0bfae91e7e754b008af))
* **contracts:** Deprecate BurnMintTokenPool transferTimeout ([#969](https://github.com/smartcontractkit/chainlink-canton/issues/969)) ([8662e97](https://github.com/smartcontractkit/chainlink-canton/commit/8662e97dae0987e5a85e3fc7a11b2b859fa64eee))
* **contracts:** Deprecate PerPartyRouter.feeTransferLifetime and use global lifetime of 14 days instead ([#947](https://github.com/smartcontractkit/chainlink-canton/issues/947)) ([9b53053](https://github.com/smartcontractkit/chainlink-canton/commit/9b53053c84ce6ddcbd3341ab2db86fc4d10f52ba))
* **contracts:** Deprecate TokenAdminRegistry entryCount field ([#941](https://github.com/smartcontractkit/chainlink-canton/issues/941)) ([46ab0cf](https://github.com/smartcontractkit/chainlink-canton/commit/46ab0cf037b1fe9b304800e1dd9a717771c77d12))
* **contracts:** Handle fractional seconds in RateLimiter ([#923](https://github.com/smartcontractkit/chainlink-canton/issues/923)) ([006f911](https://github.com/smartcontractkit/chainlink-canton/commit/006f911d9e7ce1b6b00417a87d27bdf0b7e43f3d))
* **contracts:** Release versions ([#980](https://github.com/smartcontractkit/chainlink-canton/issues/980)) ([9db8ca9](https://github.com/smartcontractkit/chainlink-canton/commit/9db8ca9f3ca5087f10c577efe6888cc52a01eb05))


### Bug Fixes

* **contracts:** Bind SetRateLimitConfig to the signed limiter address ([#915](https://github.com/smartcontractkit/chainlink-canton/issues/915)) ([19e20d1](https://github.com/smartcontractkit/chainlink-canton/commit/19e20d15c635b729af4b5a575e448bda3accc0da))
* **contracts:** LnR Pool - require transferTimeout to be non-zero ([#970](https://github.com/smartcontractkit/chainlink-canton/issues/970)) ([c4d1d35](https://github.com/smartcontractkit/chainlink-canton/commit/c4d1d3535f22ae98ebe803c1552bcc3d92eb7062))
* **contracts:** Remove PublicFetch calls from TAR SetTransferFactory & SetBurnMintFactory ([#926](https://github.com/smartcontractkit/chainlink-canton/issues/926)) ([87d9824](https://github.com/smartcontractkit/chainlink-canton/commit/87d982474ce84458c3ad91557b9be8ce2f8bb3c7))

## 2.0.0 (2026-08-24)


### ⚠ BREAKING CHANGES

* update /contracts to v2 ([#919](https://github.com/smartcontractkit/chainlink-canton/issues/919))

### Builds

* Update /contracts to v2 ([#919](https://github.com/smartcontractkit/chainlink-canton/issues/919)) ([48860c6](https://github.com/smartcontractkit/chainlink-canton/commit/48860c64ab3f55549cc220f3df8d05445c8445ec))


### Features

* Release 2.0.0 ([#917](https://github.com/smartcontractkit/chainlink-canton/issues/917)) ([72dc0ee](https://github.com/smartcontractkit/chainlink-canton/commit/72dc0ee1dee3bb7e0fa7e4eab4dc71cdc4d1fe43))
