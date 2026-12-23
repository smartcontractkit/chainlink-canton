# Changelog

## [1.5.0](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.4.0...eds/v1.5.0) (2026-12-23)


### Features

* **contracts:** Allow GlobalTokenSenderReceiver to be owned by third-party ([#1344](https://github.com/smartcontractkit/chainlink-canton/issues/1344)) ([393bb19](https://github.com/smartcontractkit/chainlink-canton/commit/393bb196d37d0ec5639243c24ca75366fa07ccb7))


### Bug Fixes

* Increase and make gRPC receive limit configurable ([#1321](https://github.com/smartcontractkit/chainlink-canton/issues/1321)) ([ac531d0](https://github.com/smartcontractkit/chainlink-canton/commit/ac531d0f4e3127c2aa54e8924f64115b0e45e2d2))

## [1.4.0](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.3.0...eds/v1.4.0) (2026-12-09)


### Features

* Add Global Token Sender Receiver contract ([#1235](https://github.com/smartcontractkit/chainlink-canton/issues/1235)) ([a66a3e2](https://github.com/smartcontractkit/chainlink-canton/commit/a66a3e29320943ded68a15d3564e9659efcabfb7))
* **eds:** Add receiver check endpoint ([#1324](https://github.com/smartcontractkit/chainlink-canton/issues/1324)) ([95eb7e4](https://github.com/smartcontractkit/chainlink-canton/commit/95eb7e42e3282cfb86e37203c252ca55abee0261))


### Bug Fixes

* **eds:** Bound EDS metrics cardinality ([#1310](https://github.com/smartcontractkit/chainlink-canton/issues/1310)) ([6c3491f](https://github.com/smartcontractkit/chainlink-canton/commit/6c3491f258be5c282c60af886ef34ff63cb26bce))
* **eds:** Filter locked LnR TP holdings ([#1312](https://github.com/smartcontractkit/chainlink-canton/issues/1312)) ([d982f35](https://github.com/smartcontractkit/chainlink-canton/commit/d982f3551b2bda54839c85c8c76b0eb24e33a126))

## [1.3.0](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.2.1...eds/v1.3.0) (2026-11-17)


### Features

* **contracts:** Accept pending lock transfers in LRTP ([#1199](https://github.com/smartcontractkit/chainlink-canton/issues/1199)) ([fa58b01](https://github.com/smartcontractkit/chainlink-canton/commit/fa58b016268b20fcbe7b9e459d58cbb70e059add))
* **eds:** Add DA dependency request metrics ([#1262](https://github.com/smartcontractkit/chainlink-canton/issues/1262)) ([e42fcd9](https://github.com/smartcontractkit/chainlink-canton/commit/e42fcd9de910090e6c49ef649b95c953faa5a399))

## [1.2.1](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.2.0...eds/v1.2.1) (2026-10-29)


### Bug Fixes

* **eds:** Count subscription uptime while the stream is live, not only on updates ([#1176](https://github.com/smartcontractkit/chainlink-canton/issues/1176)) ([35986fe](https://github.com/smartcontractkit/chainlink-canton/commit/35986fe13af066591a51919a2e10e6a05d97d75e))

## [1.2.0](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.1.1...eds/v1.2.0) (2026-10-27)


### Features

* **eds:** Fail closed when the update stream reconnects without progress ([#1165](https://github.com/smartcontractkit/chainlink-canton/issues/1165)) ([dbba982](https://github.com/smartcontractkit/chainlink-canton/commit/dbba9829e07973694266ea24fa61a80d476108b5))


### Bug Fixes

* Update alpine and go docker images ([#1172](https://github.com/smartcontractkit/chainlink-canton/issues/1172)) ([7fba94d](https://github.com/smartcontractkit/chainlink-canton/commit/7fba94d6663e929308ea3eaa2177f2b1f7e669eb))

## [1.1.1](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.1.0...eds/v1.1.1) (2026-10-19)


### Bug Fixes

* **eds:** Correctly apply config defaults during overrides ([#1145](https://github.com/smartcontractkit/chainlink-canton/issues/1145)) ([518e005](https://github.com/smartcontractkit/chainlink-canton/commit/518e0059dcde72020428e6ca4142b1ad7011f01f))

## [1.1.0](https://github.com/smartcontractkit/chainlink-canton/compare/eds/v1.0.0...eds/v1.1.0) (2026-10-15)


### Features

* **eds:** Resolve fee token disclosures as part of CCIPSend (NONEVM-6275) ([#1135](https://github.com/smartcontractkit/chainlink-canton/issues/1135)) ([4f3c0f2](https://github.com/smartcontractkit/chainlink-canton/commit/4f3c0f29cd76883f56b30fa39b7e65735f7203a2))

## 1.0.0 (2026-09-16)


### Features

* Registry token pools with EDS auto-discovery ([#981](https://github.com/smartcontractkit/chainlink-canton/issues/981)) ([6217345](https://github.com/smartcontractkit/chainlink-canton/commit/6217345e01d45c3e9ed4e70bf4571ae710ed4db4))
