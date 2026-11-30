# Changelog

## [0.4.4](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.4.3...v0.4.4) (2026-11-30)


### Features

* v0.4.4 catch-up with the Python/TS SDKs ([#35](https://github.com/spacingmind/claude-agent-sdk-go/issues/35)) ([d747efe](https://github.com/spacingmind/claude-agent-sdk-go/commit/d747efe59f5f3fe8b499af1239a05ab3063cd533))

## [0.4.3](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.4.2...v0.4.3) (2026-11-16)


### Features

* Client.PID exposes the CLI subprocess pid ([#32](https://github.com/spacingmind/claude-agent-sdk-go/issues/32)) ([04e7227](https://github.com/spacingmind/claude-agent-sdk-go/commit/04e7227b2809c5c97acac48cc57f19017c542ec9))

## [0.4.2](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.4.1...v0.4.2) (2026-10-26)


### Bug Fixes

* deliver every stdout message and the exit status when the CLI exits ([#28](https://github.com/spacingmind/claude-agent-sdk-go/issues/28)) ([161f164](https://github.com/spacingmind/claude-agent-sdk-go/commit/161f16485096d85eb47d1d72064a4310519d7672))

## [0.4.1](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.4.0...v0.4.1) (2026-10-22)


### Bug Fixes

* Prompt no longer ends at a background-task notification result ([#25](https://github.com/spacingmind/claude-agent-sdk-go/issues/25)) ([948e705](https://github.com/spacingmind/claude-agent-sdk-go/commit/948e705fdace3aa1c23494c62d0df7c0556644af))

## [0.4.0](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.3.3...v0.4.0) (2026-10-22)


### Features

* multi-block user turns with images (QueryBlocks, PromptBlocks) ([#22](https://github.com/spacingmind/claude-agent-sdk-go/issues/22)) ([a9a81d8](https://github.com/spacingmind/claude-agent-sdk-go/commit/a9a81d83257fd741fc1b1a3f791166ca22ce3aba))

## [0.3.3](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.3.2...v0.3.3) (2026-08-28)


### Bug Fixes

* release-please tag/goreleaser pipeline fixes, PR title enforcement, coverage ([#16](https://github.com/spacingmind/claude-agent-sdk-go/issues/16)) ([1542af4](https://github.com/spacingmind/claude-agent-sdk-go/commit/1542af4187de17f106bfa0fae410941142417e5e))

## [0.3.2](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.3.1...v0.3.2) (2026-08-28)


### Bug Fixes

* goreleaser changelog exclude filters ignore commit scopes ([#13](https://github.com/spacingmind/claude-agent-sdk-go/issues/13)) ([28093c2](https://github.com/spacingmind/claude-agent-sdk-go/commit/28093c29578c3fa565750b6ff1816276605f88f5))

## [0.3.1](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.3.0...v0.3.1) (2026-08-28)


### Bug Fixes

* run goreleaser via release-please's release_created output ([#11](https://github.com/spacingmind/claude-agent-sdk-go/issues/11)) ([82a2f9b](https://github.com/spacingmind/claude-agent-sdk-go/commit/82a2f9bea38d6f0d5ee7e919806adc345150d117))

## [0.3.0](https://github.com/spacingmind/claude-agent-sdk-go/compare/v0.2.1...v0.3.0) (2026-08-28)


### Features

* CLI binary discovery, 3-stage close escalation, version check (phase 4c) ([969fa5f](https://github.com/spacingmind/claude-agent-sdk-go/commit/969fa5f6ea5a01fd9fafd9d919fdb53875c2b36e))
* **messages:** message & content-block parity with upstream SDKs ([788a98a](https://github.com/spacingmind/claude-agent-sdk-go/commit/788a98a30410a8c696d53bfc490d6b36f5ad886c))


### Bug Fixes

* CI trigger branch name (main, not master) ([f204576](https://github.com/spacingmind/claude-agent-sdk-go/commit/f204576f53ad174e1e372011ee2085ac882c9de2))
* correct release-please tag format, enforce PR title convention ([#9](https://github.com/spacingmind/claude-agent-sdk-go/issues/9)) ([a9b45f0](https://github.com/spacingmind/claude-agent-sdk-go/commit/a9b45f064b4c45de7db49fa2312ffb6dfb32ea6d))
* never show raw git author name/email in changelog entries ([a1d36e9](https://github.com/spacingmind/claude-agent-sdk-go/commit/a1d36e96b6ad27cc49916674808177e942d68475))
* remove skip-github-release, it breaks release-please's tag tracking ([5dad4c9](https://github.com/spacingmind/claude-agent-sdk-go/commit/5dad4c9259f5e9a5efb7ead95a62241f12c2b4e7))
* suppress Close() wait error on SIGTERM stage too, not just SIGKILL ([2bdef98](https://github.com/spacingmind/claude-agent-sdk-go/commit/2bdef9896461816b15bd8259438bb3fdafc86655))

## [0.2.1](https://github.com/spacingmind/claude-agent-sdk-go/compare/claude-agent-sdk-go-v0.2.0...claude-agent-sdk-go-v0.2.1) (2026-08-28)


### Bug Fixes

* remove skip-github-release, it breaks release-please's tag tracking ([5dad4c9](https://github.com/spacingmind/claude-agent-sdk-go/commit/5dad4c9259f5e9a5efb7ead95a62241f12c2b4e7))

## [0.2.0](https://github.com/spacingmind/claude-agent-sdk-go/compare/claude-agent-sdk-go-v0.1.0...claude-agent-sdk-go-v0.2.0) (2026-08-28)


### Features

* CLI binary discovery, 3-stage close escalation, version check (phase 4c) ([969fa5f](https://github.com/spacingmind/claude-agent-sdk-go/commit/969fa5f6ea5a01fd9fafd9d919fdb53875c2b36e))
* **messages:** message & content-block parity with upstream SDKs ([788a98a](https://github.com/spacingmind/claude-agent-sdk-go/commit/788a98a30410a8c696d53bfc490d6b36f5ad886c))


### Bug Fixes

* CI trigger branch name (main, not master) ([f204576](https://github.com/spacingmind/claude-agent-sdk-go/commit/f204576f53ad174e1e372011ee2085ac882c9de2))
* never show raw git author name/email in changelog entries ([a1d36e9](https://github.com/spacingmind/claude-agent-sdk-go/commit/a1d36e96b6ad27cc49916674808177e942d68475))
* suppress Close() wait error on SIGTERM stage too, not just SIGKILL ([2bdef98](https://github.com/spacingmind/claude-agent-sdk-go/commit/2bdef9896461816b15bd8259438bb3fdafc86655))
