# Changelog

## [3.26.0](https://github.com/bluegardenproject/tracks/compare/v3.25.0...v3.26.0) (2026-12-26)


### Features

* **core:** serve local sessions and recover them across restarts ([b8e761d](https://github.com/bluegardenproject/tracks/commit/b8e761d177d4b4dd14aea4c65536c11b6530fb8c))
* **core:** supervise an interactive PTY independently of its viewers ([369c82b](https://github.com/bluegardenproject/tracks/commit/369c82b6cd746f1f3f786afa9b3f53ad0ac72754))
* **terminal:** open and reattach Core sessions from Grand Central ([1b26fa7](https://github.com/bluegardenproject/tracks/commit/1b26fa77d3077b84212f92fb11766595f9eba3ce))


### Bug Fixes

* **deps:** bump the go-minor-and-patch group with 2 updates ([35f8803](https://github.com/bluegardenproject/tracks/commit/35f88036477518a8adda4260aac97bcc0b41c335))
* **deps:** bump the go-minor-and-patch group with 3 updates ([4ac444c](https://github.com/bluegardenproject/tracks/commit/4ac444c625e2b1b8d2402f65029232ff69dbd374))


### Documentation

* define model-independent quality contracts for Tracks development ([9710caa](https://github.com/bluegardenproject/tracks/commit/9710caa7f53753c6ab85b585824fd2b61446dba3))

## [3.25.0](https://github.com/bluegardenproject/tracks/compare/v3.24.3...v3.25.0) (2026-12-14)


### Features

* **mcp:** accept message as an alias of body in relay_send ([9e2a74f](https://github.com/bluegardenproject/tracks/commit/9e2a74fd46c75b0b9ad387a7b85d5ec4277ec29e))
* **relay:** allow an answer to reply to a report ([b89ee98](https://github.com/bluegardenproject/tracks/commit/b89ee980f8742b6dee0836a3307f6a25554b84fe))
* **relay:** show the end of a long report too ([59d01c7](https://github.com/bluegardenproject/tracks/commit/59d01c7ad579993099293e463b899a341788ea44))
* **repos:** list repos and take any name of one for --repo ([d83c271](https://github.com/bluegardenproject/tracks/commit/d83c271d2538831f05073297be0ec76a54939cda))
* **side:** end a side track without a PR when it reports done ([2921a49](https://github.com/bluegardenproject/tracks/commit/2921a49d0a688c01d31877afb404fd670cc63753))
* **store:** hold side tracks for PRs they wait on ([727b944](https://github.com/bluegardenproject/tracks/commit/727b9440e6727270cfe72821ef404838d54f7ec0))
* **tracks:** read where a merged PR went ([cdcd661](https://github.com/bluegardenproject/tracks/commit/cdcd661e64cb6a5fbb3843488ea4869adc381ee9))
* **train:** tracks find their trains live ([09cc7ea](https://github.com/bluegardenproject/tracks/commit/09cc7eab0a6fddafc1633c7ce2da482869f8bcd1))


### Bug Fixes

* **cli:** make tracks plugin list read without writing ([1b75899](https://github.com/bluegardenproject/tracks/commit/1b75899a62fc202abe9c8687416aa5125d369cf6))
* **cli:** reject a --pr value that isn't a pull request link ([6d90bb9](https://github.com/bluegardenproject/tracks/commit/6d90bb976327b5b26cbb4fd8716ddd94444fcc6b))
* **cli:** resolve --repo of tracks check --list on the daemon ([f32a321](https://github.com/bluegardenproject/tracks/commit/f32a32170495bccc716ec7461f85964aab55d99d))
* **deps:** bump modernc.org/sqlite ([d0ec3d5](https://github.com/bluegardenproject/tracks/commit/d0ec3d51ea4e047b4545813f6ef0d81cc5ed21c1))
* **relay:** start a side track's cursor on its main track's relay at its end ([855f722](https://github.com/bluegardenproject/tracks/commit/855f7220ad8cde5eb4b6ecc15b22b8cfb0b4b0d3))
* **remarks:** leave security scanners' summary comments unanswered ([accc8a9](https://github.com/bluegardenproject/tracks/commit/accc8a960345cf65a6389ac693eeabcc0e7a3b1c))
* **setup:** list repos without a setup instead of leaving them out ([f84043d](https://github.com/bluegardenproject/tracks/commit/f84043d2caf83c0478c8ec687059af2a05fe77a2))
* **side:** a closed PR doesn't hold back a merge's end, an ended side track's held PRs are told ([8e85dd3](https://github.com/bluegardenproject/tracks/commit/8e85dd30d9bc28b318ba3b7ef43dee79dae00366))
* **side:** a dead hold isn't a comment hold, drop a gone main track's instructions ([2370f3d](https://github.com/bluegardenproject/tracks/commit/2370f3d9487718ec0a0caaf50a14f52f294ef3ff))
* **side:** a dead-branch merge keeps the side track open whatever else settles ([b8ce146](https://github.com/bluegardenproject/tracks/commit/b8ce146e214ee89eb95c2223e7e711ad727e60c5))
* **side:** drop instructions of answered holds, separate unread PRs in a hold's reason ([105e988](https://github.com/bluegardenproject/tracks/commit/105e988748dd38923fbaa2821e7a40505ad3f55a))
* **side:** drop moot comment instructions before ending a side track on merge ([9456c00](https://github.com/bluegardenproject/tracks/commit/9456c001a11cf730bddcd69f3b73081e886cc94d))
* **side:** end side tracks at the right time after a merge ([6f29877](https://github.com/bluegardenproject/tracks/commit/6f29877dfa1ec54f77f88161f6bec5edaef05509))
* **side:** keep a deferred merge's comment instructions, join the follow-up read's errors ([3d8009f](https://github.com/bluegardenproject/tracks/commit/3d8009fe099bd8e1c938d9a8cc00047ceb3d516b))
* **side:** keep answered holds until the PRs still to tell of are decided ([51c5a3a](https://github.com/bluegardenproject/tracks/commit/51c5a3a427858caaedf51346aba707d0896bbdc3))
* **side:** keep comment instructions of held PRs, decide sibling merges together ([c02a401](https://github.com/bluegardenproject/tracks/commit/c02a4019f3ab9521058b2cb3522afb109f524f49))
* **side:** settle holds per PR, tell a deferred merge once, read dead branches strictly ([7f126b8](https://github.com/bluegardenproject/tracks/commit/7f126b890209df8ff8b0d508de72bfe02a5ee9ea))
* **side:** tell an ended side track's PRs only once the main track is back, keep nothing stale ([a87c6e7](https://github.com/bluegardenproject/tracks/commit/a87c6e7b3a61b96b290ec521fd658cb41d6831fd))
* **side:** wait for a restarted side track's other PR, fail a follow-up read on any error ([69f9b22](https://github.com/bluegardenproject/tracks/commit/69f9b22f140a64f5656039b2e692cc90e521a46a))
* **tracks:** don't let instructions keep a pointer waiting ([bf05877](https://github.com/bluegardenproject/tracks/commit/bf0587769d4f2e1ea86fc694dd347016845e8a07))
* **train:** match mixed-case connector names in the train hint ([c48c3a9](https://github.com/bluegardenproject/tracks/commit/c48c3a9b4e50717cd4dac0bf197a3dbced0ec39f))


### Documentation

* define the Tracks v4 architecture and roadmap ([f386056](https://github.com/bluegardenproject/tracks/commit/f3860564dd36579c3d20672d02371af7f1b1e109))
* describe when Tracks ends a side track ([7c2a1f2](https://github.com/bluegardenproject/tracks/commit/7c2a1f2f468e7211dcc607a074185a17631a26a4))
* **factory:** side tracks may start trains; train prompt wording deferred ([7ea58aa](https://github.com/bluegardenproject/tracks/commit/7ea58aaf6a151c3ffe3015ee635714fb246a54e5))

## [3.24.3](https://github.com/bluegardenproject/tracks/compare/v3.24.2...v3.24.3) (2026-12-10)


### Documentation

* record remaining 2026-11 audit follow-ups ([9b7dec4](https://github.com/bluegardenproject/tracks/commit/9b7dec49f5df2255791fd4ce712666f1d73afcfb))

## [3.24.2](https://github.com/bluegardenproject/tracks/compare/v3.24.1...v3.24.2) (2026-12-10)


### Bug Fixes

* **ui:** sanitize terminal text, fix width panics, clipboard paste, and live-reload state ([28eac4d](https://github.com/bluegardenproject/tracks/commit/28eac4d464fa2d58e4c7bcc7db9ed05367fda91c))

## [3.24.1](https://github.com/bluegardenproject/tracks/compare/v3.24.0...v3.24.1) (2026-12-10)


### Bug Fixes

* **plugins:** run gh outside Claude's sandbox in a git: pr train ([c411582](https://github.com/bluegardenproject/tracks/commit/c41158275a64f474a354417d77150f3a453e9cdb))

## [3.24.0](https://github.com/bluegardenproject/tracks/compare/v3.23.0...v3.24.0) (2026-12-09)


### Features

* **github:** handle PR comments without the user ([2b1edc9](https://github.com/bluegardenproject/tracks/commit/2b1edc9ef7d42e20ce0298940cfa7592cfa589b5))
* **plugins:** protocol 1.5, read-only git for a plugin train and a pull request to review ([9153ef8](https://github.com/bluegardenproject/tracks/commit/9153ef8baeb6ff45e04571c7a6fbea1c08f0807c))
* **review:** the reviewer reads the review rules repos keep for coding agents ([bfc9b03](https://github.com/bluegardenproject/tracks/commit/bfc9b03d68585949a960ae86853dbc7e95a63ecf))
* **side:** update branches by merging the base in where the repo allows it ([0dc1281](https://github.com/bluegardenproject/tracks/commit/0dc1281ce5fecc346ea33fdbd5e08c215bc27b66))
* **tracks:** tell the main track when a PR's checks pass ([032fca0](https://github.com/bluegardenproject/tracks/commit/032fca07901db4b591d3239426e04dcd90a8c5fb))
* **trains:** tell a plugin train's track when the train needs someone ([3bd828a](https://github.com/bluegardenproject/tracks/commit/3bd828a733ac09d18a739339c11a6aed314fd361))
* **trains:** tell the track of a reviewer that needs someone too ([e281fec](https://github.com/bluegardenproject/tracks/commit/e281fecd3498b8a906a9dce570ba7109a166ae46))


### Bug Fixes

* **plugins:** accept a relative gitdir, bring the --pr help and the gh refusal in line with the design ([f0bda96](https://github.com/bluegardenproject/tracks/commit/f0bda9650e0cccdf422ad2488ffb51be4a5f9b2f))
* **plugins:** allow gh api compare ranges, keep the flags the call already has, recheck the track after a fetch ([d848fb2](https://github.com/bluegardenproject/tracks/commit/d848fb2d72df8a7a93377181455b11c0f00c0fba))
* **plugins:** check a pull request out as untrusted code: no hook, fsmonitor or smudge filter runs ([0956244](https://github.com/bluegardenproject/tracks/commit/095624499da82569469320ea60101aec7263554d))
* **plugins:** harden the git gate after an adversarial review, and keep a pull request's files out of the train's settings ([0993b2a](https://github.com/bluegardenproject/tracks/commit/0993b2a7492e09cd7a7017d81fda8af0a799c9e2))
* **plugins:** match the gh api endpoint on its path ([89e4adc](https://github.com/bluegardenproject/tracks/commit/89e4adcaa63ea2d33df623e3483a0fc332b18d43))
* **plugins:** one shared empty working directory for pull request trains, so the trust question is asked once ([5ec18b8](https://github.com/bluegardenproject/tracks/commit/5ec18b834c48bd457115ccdcbd50637619f4a65e))
* **plugins:** refuse a fragment in a gh api endpoint ([ee7ebb8](https://github.com/bluegardenproject/tracks/commit/ee7ebb81784f540f2a29cc0a6a1b11718b001745))
* **plugins:** release the review lock around a train's fetches, check -L function paths ([6eeac50](https://github.com/bluegardenproject/tracks/commit/6eeac504c9fdfa3a722329396c447f583d46de57))
* **plugins:** second hardening round: %G modifiers, an empty working directory, symlinks as plain files, gh through the wrapper's path ([e6d228b](https://github.com/bluegardenproject/tracks/commit/e6d228b9c93564331fed53d48ed69564759d1d02))
* **side:** fetch before the rebase in the unknown-mode restack, ignore quoted mentions in the push gate ([e32fddd](https://github.com/bluegardenproject/tracks/commit/e32fddd37c30f3dfe5d28326fbe9e75a33466cdb))
* **side:** hand a rebase's force-push to the main track, drop the push gate ([a97e176](https://github.com/bluegardenproject/tracks/commit/a97e176e6808007476ca183181b895e7652f1169))
* **side:** the push gate needs the remote and the branch named, an unknown mode checks ([3ae464f](https://github.com/bluegardenproject/tracks/commit/3ae464f19e940f92826c9240ea537e85f3e40f25))
* **side:** the push gate only allows pushes from the track's own worktrees ([c468f1a](https://github.com/bluegardenproject/tracks/commit/c468f1a9c302bc071ee3ead87ecd8e639ef779a3))
* **trains:** start watching on the first pass, and not twice for a reviewer ([4a6b354](https://github.com/bluegardenproject/tracks/commit/4a6b35487401a555473e208487065523830e66d0))


### Documentation

* **plugins:** say where a pull request train runs, in help and comments ([67e5754](https://github.com/bluegardenproject/tracks/commit/67e5754f2f519127e859ff6502d6deac44ce59c6))

## [3.23.0](https://github.com/bluegardenproject/tracks/compare/v3.22.1...v3.23.0) (2026-12-09)


### Features

* **ui:** a wider Platform, 34 columns instead of 26 ([32735db](https://github.com/bluegardenproject/tracks/commit/32735db7c4bc5a526ff84bfffecfcf6826c7594f))


### Documentation

* plan the software factory ([6c47dad](https://github.com/bluegardenproject/tracks/commit/6c47dadc5db30ff26c4c835db4c8c4d0a3d0bf71))

## [3.22.1](https://github.com/bluegardenproject/tracks/compare/v3.22.0...v3.22.1) (2026-12-09)


### Bug Fixes

* **plugins:** let Claude plugin trains read their folder without a trust prompt ([db692be](https://github.com/bluegardenproject/tracks/commit/db692be89229dac9eb85e18cdc1b6ed0b026c206))


### Code Refactoring

* **plugins:** let ReadRules clean and dedupe the plugin folders ([8477f96](https://github.com/bluegardenproject/tracks/commit/8477f962e811f088c2011607e5795aa3f412469e))

## [3.22.0](https://github.com/bluegardenproject/tracks/compare/v3.21.0...v3.22.0) (2026-12-08)


### Features

* **plugins:** limit a required MCP server to some of its tools ([6581062](https://github.com/bluegardenproject/tracks/commit/6581062f64b78d4b0e96926f5968ab5c76b255b0))
* **plugins:** protocol 1.4 for the requires_mcp tools limit ([9fc4fae](https://github.com/bluegardenproject/tracks/commit/9fc4fae8eb5cc36c311e1dff7215c39239accba7))
* **plugins:** readable names for plugin trains: display name, title, handle from the title ([fe939f4](https://github.com/bluegardenproject/tracks/commit/fe939f4efa04eb01456faab4088bbba711313dd9))
* **plugins:** requires_mcp accepts claude.ai connector names ([52397ac](https://github.com/bluegardenproject/tracks/commit/52397acdbc837613b378234bcdbe96159676f4d7))


### Bug Fixes

* **agents:** keep the start-command test off the real tmux ([eaa0f59](https://github.com/bluegardenproject/tracks/commit/eaa0f5983623bd6f6291da3b94502b1f07b4157b))
* **plugins:** close gaps in the requires_mcp tools limit ([261da38](https://github.com/bluegardenproject/tracks/commit/261da38e700f388e6b417dd873140dafc1a8ff3e))
* **ui:** leave a gap under Relay Station in Signals ([c5edbcc](https://github.com/bluegardenproject/tracks/commit/c5edbcc63d34f826dd72386fe664869f805d2e46))


### Documentation

* write down sandboxing, install progress and internal logs ([07438a4](https://github.com/bluegardenproject/tracks/commit/07438a4f4d083694d0e46b45b8e484480ece0ccd))

## [3.21.0](https://github.com/bluegardenproject/tracks/compare/v3.20.0...v3.21.0) (2026-12-07)


### Features

* **plugins:** a plugin train can read its own plugin folder ([c80c577](https://github.com/bluegardenproject/tracks/commit/c80c577ba2ecc4eb328896339581a36c7cc49819))

## [3.20.0](https://github.com/bluegardenproject/tracks/compare/v3.19.0...v3.20.0) (2026-12-07)


### Features

* **plugins:** a tracks-plugin-check program and a GitHub Action for plugin repos ([68fe26f](https://github.com/bluegardenproject/tracks/commit/68fe26f1da38e5224911928088e2251eb46abd34))
* **plugins:** install a plugin from a subfolder of its repo ([11da93e](https://github.com/bluegardenproject/tracks/commit/11da93e68dd9e6689705cba3638d909099fe55ad))
* **relay:** a message kind for a track's follow-ups to its trains ([af883fc](https://github.com/bluegardenproject/tracks/commit/af883fc290512caa39551d25708b90344c9a6fe3))
* **relay:** a pointer for plugin trains that names the relay_read tool ([e8b8228](https://github.com/bluegardenproject/tracks/commit/e8b822853611488dd291613b8aebb096b6de2b19))


### Bug Fixes

* **agents:** pass the first prompt through a file, not the command line ([dd9d239](https://github.com/bluegardenproject/tracks/commit/dd9d23992c34e8382a4cdd0bf01eae0164f9152b))
* **deps:** bump the go-minor-and-patch group with 2 updates ([0c42bae](https://github.com/bluegardenproject/tracks/commit/0c42baeb80c33595d50ba0c877610b5e1206a21e))
* **plugins:** check a subfolder's exact case and normalise it before cloning ([940fdcd](https://github.com/bluegardenproject/tracks/commit/940fdcd1819af6e874b24f38c143330e4f3ce09f))
* **relay:** a train's pointer says read them for several messages ([3b3da2b](https://github.com/bluegardenproject/tracks/commit/3b3da2b7a44809b6132cc031138209be58db1e71))


### Code Refactoring

* **plugins:** derive the subfolder from the installed path instead of a column ([f45b860](https://github.com/bluegardenproject/tracks/commit/f45b86031f80b08dfde73e75b93845c015c405dd))


### Documentation

* bring the roadmap up to date ([9b8234e](https://github.com/bluegardenproject/tracks/commit/9b8234e52c55388372c5eb5ac8b4cb45b1c1d424))

## [3.19.0](https://github.com/bluegardenproject/tracks/compare/v3.18.0...v3.19.0) (2026-12-03)


### Features

* **plugins:** add tracks plugin check and plugin.yaml JSON Schema ([c93eba5](https://github.com/bluegardenproject/tracks/commit/c93eba52b9dc92cf7e5f86c6ed6176cda77957eb))
* **plugins:** an optional description for plugin settings ([e9053ba](https://github.com/bluegardenproject/tracks/commit/e9053baba49b90ce268f890a72d5424fa4c730bd))
* **ui:** fold side tracks under their main track in Station ([d4c350d](https://github.com/bluegardenproject/tracks/commit/d4c350daed79252c559766d12a96d778b6702acf))
* **ui:** keep side tracks with an exited or failed agent in view when folded ([1748f64](https://github.com/bluegardenproject/tracks/commit/1748f64b30291a584b40f645102f4deb2860a9ce))
* **ui:** open links with a plain click ([85757af](https://github.com/bluegardenproject/tracks/commit/85757af8b3902856a0cb376fef943edac01d0a9b))


### Bug Fixes

* **plugins:** hold a plugin train's first turn for its claude.ai connectors ([2b01700](https://github.com/bluegardenproject/tracks/commit/2b0170038651967a718d48274f0b593bd0aa5bd2))
* **plugins:** let plugin trains reach deferred MCP tools, and allow only their own ([bc58eb6](https://github.com/bluegardenproject/tracks/commit/bc58eb6ce14d26859ecf2c85739974188fefbfbc))

## [3.18.0](https://github.com/bluegardenproject/tracks/compare/v3.17.0...v3.18.0) (2026-12-02)


### Features

* **agents:** tell tracks about attached PRs and take-overs ([c6992c7](https://github.com/bluegardenproject/tracks/commit/c6992c7b3dc7073826d0a41d3f72d3603a9ac3cf))
* **plugins:** run plugin trains with train registry and requires_mcp ([58eea2d](https://github.com/bluegardenproject/tracks/commit/58eea2d31ba703d9243b77dbb74ae321a3bcf94b))
* **pr-comments:** challenge every review comment before acting on it ([9484340](https://github.com/bluegardenproject/tracks/commit/948434063ae80501b416109471f8b9db0aadccdf))
* **pr:** attach PRs a track didn't open, and take them over ([fc1f0c9](https://github.com/bluegardenproject/tracks/commit/fc1f0c94a9cd4ac356a5f926a3610452f6b2657d))
* **station:** Fast Work, a reduced New track form beside Fast Review ([68c9443](https://github.com/bluegardenproject/tracks/commit/68c944342da150e1b555c7609574ea70d8d24c1c))
* **ui:** add the Plugins tab ([9ccd2cd](https://github.com/bluegardenproject/tracks/commit/9ccd2cd3291392da40d6a5655ee4853130bba7f4))


### Bug Fixes

* **plugins:** give plugin trains the user's settings ([a9eebb9](https://github.com/bluegardenproject/tracks/commit/a9eebb9f4b2a49f6a7d84f81c6ad8d8174c88858))
* **review:** decline a Cursor reviewer's MCP approval question, and show it when it stays ([dd69d32](https://github.com/bluegardenproject/tracks/commit/dd69d32349728214dcf4757842be67dddacfa463))
* **ui:** Plugins tab review follow-ups ([55446d7](https://github.com/bluegardenproject/tracks/commit/55446d7c48b9168e7f55b9045e75797d689550df))


### Documentation

* **roadmap:** update Subscriptions with watermark ([#317](https://github.com/bluegardenproject/tracks/issues/317)) and dependency updates ([2c08968](https://github.com/bluegardenproject/tracks/commit/2c08968f71f9b9b1afb69949d5d5cf47872123fd))

## [3.17.0](https://github.com/bluegardenproject/tracks/compare/v3.16.0...v3.17.0) (2026-12-02)


### Features

* **agents:** tell the main track about merge plans ([455b075](https://github.com/bluegardenproject/tracks/commit/455b075538f081e4b058a02cc2f101c39f918a9f))
* **mergeplan:** merge plans with approval gates, driven by Tracks ([13698c1](https://github.com/bluegardenproject/tracks/commit/13698c139aa74b0533a5f51d2f4fcedf8678efe7))

## [3.16.0](https://github.com/bluegardenproject/tracks/compare/v3.15.0...v3.16.0) (2026-12-01)


### Features

* **agents:** tell the main track it can choose side tracks' models ([bec10cb](https://github.com/bluegardenproject/tracks/commit/bec10cb9672a7219f29736c3cbd545ad139baa63))
* **pr:** watermark PR comments via tracks pr CLI and MCP tools ([c9bd9fd](https://github.com/bluegardenproject/tracks/commit/c9bd9fd908d34c4ac60af7ff1a61d2db76b17dde))


### Bug Fixes

* **trains:** keep trains listed until ended, end them when PRs settle ([9ef4253](https://github.com/bluegardenproject/tracks/commit/9ef4253d5d333f089401d5dae33d471d6989cd0f))

## [3.15.0](https://github.com/bluegardenproject/tracks/compare/v3.14.0...v3.15.0) (2026-12-01)


### Features

* **models:** type the model, no model lists ([6144851](https://github.com/bluegardenproject/tracks/commit/61448511f379d22e883d5c0df5e3c5683085df75))


### Documentation

* **roadmap:** subscriptions, and a watermark on Tracks' PR comments ([5b071db](https://github.com/bluegardenproject/tracks/commit/5b071db16eefe2ce7f9885e512a61fe8dea46179))
* **trains:** Phase 3 step 4, merge plans, decided ([56bca03](https://github.com/bluegardenproject/tracks/commit/56bca03ebbe46c5be25a3141b902e79d7734613c))

## [3.14.0](https://github.com/bluegardenproject/tracks/compare/v3.13.0...v3.14.0) (2026-12-01)


### Features

* **models:** type a custom model in every picker; drop Tracks' model check ([44749c3](https://github.com/bluegardenproject/tracks/commit/44749c35d357e48e25cc45445461788728661914))

## [3.13.0](https://github.com/bluegardenproject/tracks/compare/v3.12.1...v3.13.0) (2026-12-01)


### Features

* **side:** models for side tracks ([e319ccb](https://github.com/bluegardenproject/tracks/commit/e319ccbb756fdc674c0a7fec388a4762fa0d122c))


### Bug Fixes

* **side:** review findings on side models ([1c46aa6](https://github.com/bluegardenproject/tracks/commit/1c46aa6853ecb7fe8ed7d88c3a5ae4cfa2228338))

## [3.12.1](https://github.com/bluegardenproject/tracks/compare/v3.12.0...v3.12.1) (2026-12-01)


### Bug Fixes

* **decisions:** the inbox's frame takes the Fast Track's accent colour ([c81c2dd](https://github.com/bluegardenproject/tracks/commit/c81c2dd531aad24491ac3c21ba9dda888992b401))


### Documentation

* Phase 3 steps 1, 2, 3 and 5 are built, in 3.12.0 ([a17449e](https://github.com/bluegardenproject/tracks/commit/a17449e3eae47d39e2368168fcaa4fcc2894e747))
* **trains:** Phase 3 step 6, models for side tracks, decided ([1323484](https://github.com/bluegardenproject/tracks/commit/13234848198cd3334ec320183f0ff946632e34f8))

## [3.12.0](https://github.com/bluegardenproject/tracks/compare/v3.11.0...v3.12.0) (2026-12-01)


### Features

* **agents:** tell agents about decisions, reply-to and checks ([b223deb](https://github.com/bluegardenproject/tracks/commit/b223deb079a5ee83dadf4fb1b0ac6fb3aacdaec6))
* **agents:** tell agents about Tracks' MCP tools, outcomes and side-track events ([33ccf02](https://github.com/bluegardenproject/tracks/commit/33ccf02c26ee9d59ee1762a252ece08eb939b939))
* **check:** checks Tracks runs, tracks check and check_run ([eea5043](https://github.com/bluegardenproject/tracks/commit/eea5043b6c60cb68689e6f3852fef23d36ae5cb6))
* **decisions:** the decision inbox, Phase 3 step 3 ([1893704](https://github.com/bluegardenproject/tracks/commit/18937049704883797a12ee371ad9875785a49bd6))
* **platform:** Grand Central, Trains and Signals, each scrolling ([96cbe1c](https://github.com/bluegardenproject/tracks/commit/96cbe1c6246d1579da79a2b0284ab6b45ce6543f))
* **platform:** hide ended side tracks ([f2ad606](https://github.com/bluegardenproject/tracks/commit/f2ad60633d0c73297e4f19f18e2afeb3d7b99cd1))
* **relay:** answers name their question with reply_to ([86383df](https://github.com/bluegardenproject/tracks/commit/86383dff8d6af0c35b72b8495095c17fe637fb78))
* **side:** end a side track on merge; one [@github](https://github.com/github) message per event ([f32e41d](https://github.com/bluegardenproject/tracks/commit/f32e41d02d1483bffe1f7ff824e1a839e8ec9e06))
* **side:** open questions in side list and after a restart ([4cccf14](https://github.com/bluegardenproject/tracks/commit/4cccf14a3497c8306d08debed340c61461d3b052))
* **side:** wake the main track when a side track needs someone; tracks side restart ([957921b](https://github.com/bluegardenproject/tracks/commit/957921b464ea3be4910c5fc033221b21ccf7b260))


### Bug Fixes

* **agents:** a check's "takes arguments" goes inside its parentheses ([002b52b](https://github.com/bluegardenproject/tracks/commit/002b52b901daca2dddc472c27dcbbcb72a06dfee))
* **check:** {args} inside a quoted $(...) is quoted too ([d0d701d](https://github.com/bluegardenproject/tracks/commit/d0d701ddf3b1539a6a717d47c5e42fb9eab03c91))
* **check:** a new run stops the old check pane's process group ([f9aff70](https://github.com/bluegardenproject/tracks/commit/f9aff70a9fd2df93e5b3253cc25fb1b914618b6a))
* **check:** check_run takes repo; stop a timed-out check's process group ([a1a466f](https://github.com/bluegardenproject/tracks/commit/a1a466ff473d97b20e11e353704bce4decda5477))
* **check:** ending a track stops its running checks ([11ab741](https://github.com/bluegardenproject/tracks/commit/11ab741b7ff80594e3b9aedc6f9f5e5dedeb5f43))
* **check:** refuse {args} inside backticks ([e59500b](https://github.com/bluegardenproject/tracks/commit/e59500b14ae9ba0a2f66d8bac3e5a77eba18be23))
* **check:** start a check outside the run lock; failed state before exit code ([da2f293](https://github.com/bluegardenproject/tracks/commit/da2f293fe952316547c6917bba7efc65bbd14459))
* **check:** tracks close stops a running check's process group ([936a37b](https://github.com/bluegardenproject/tracks/commit/936a37b7565ed4c1deb5fa3284d3ffa11e62e7ec))
* **decisions:** a paste goes into the reply; no reminder while a track's window is closed ([2d2324a](https://github.com/bluegardenproject/tracks/commit/2d2324abfb248f27d0716bd598fc5d8351354085))
* **decisions:** held answers in Signals, option buttons wrap, focus follows clicks ([bae8f31](https://github.com/bluegardenproject/tracks/commit/bae8f31210fc79c0fd4b76a58896bd80d86faf92))
* **decisions:** no decision on an ended track; --withdraw takes [#3](https://github.com/bluegardenproject/tracks/issues/3); Ctrl+C in the reply quits ([2a93261](https://github.com/bluegardenproject/tracks/commit/2a93261f3f5e9804177ab5fdcde74763459cc732))
* **decisions:** the relay follows as the inbox opens; a short popup keeps the relay ([8089ebc](https://github.com/bluegardenproject/tracks/commit/8089ebc8f53069509299bd7f7df7952a058c9a5a))
* **decisions:** the restart event names the agent's decisions only; the relay keeps its end as the inbox resizes ([4623b91](https://github.com/bluegardenproject/tracks/commit/4623b911144455d73f991e1b4140708ad315014e))
* **decisions:** the review's warns: relay show's lead, a body's indent, the inbox under an error ([439b04d](https://github.com/bluegardenproject/tracks/commit/439b04d17edb44872467a1f03ea4adbe02b9ec79))
* **mcp:** relay_send refuses reply_to 0 ([429598a](https://github.com/bluegardenproject/tracks/commit/429598a75a5fbbb0318129a48e69ff1da8570a3c))
* **platform:** a frame with no rows inside doesn't scroll ([42fc620](https://github.com/bluegardenproject/tracks/commit/42fc62099264a317612b000a2175340c4b2d9c7f))
* **platform:** a lone tall block takes every row; Asking in the trains key ([4e666f5](https://github.com/bluegardenproject/tracks/commit/4e666f5d665b4f00e0d9765d8e2ce98b0027d4c9))
* **relay:** an empty --reply-to is refused, not ignored ([a2ead0f](https://github.com/bluegardenproject/tracks/commit/a2ead0f6b08634071a115494a8f5823936f28a03))
* **side:** notify of a side track's PR once ([466699d](https://github.com/bluegardenproject/tracks/commit/466699d9df8d1295106837a7afd14bfb9be0d564))
* **side:** only open side tracks wait for an answer; relay show refuses an empty number ([76a20a9](https://github.com/bluegardenproject/tracks/commit/76a20a941bb8e7f59953e023b6e3907efed2fc0c))
* **store:** repo checks are migration 0031 again ([7306f01](https://github.com/bluegardenproject/tracks/commit/7306f01479d06a96f28296cd68534da47bd97e20))
* **store:** repo checks are migration 0033, after main's 0032 ([fcf68ef](https://github.com/bluegardenproject/tracks/commit/fcf68ef66ea5e02c71094be374ea73bd75404559))


### Performance Improvements

* **side:** queue only the PR changes to notify of ([39e7ede](https://github.com/bluegardenproject/tracks/commit/39e7ede7f2e529b9a91eb6692e7b2bfb70bd1755))


### Code Refactoring

* **decisions:** drop the WaitingDecisions seam: side.Pending carries them now ([bf82c0e](https://github.com/bluegardenproject/tracks/commit/bf82c0e5189eaf3f7f1a18163499a42188d99a9b))


### Documentation

* **relay:** [@user](https://github.com/user)'s only messages are the user's answers ([ae5eb51](https://github.com/bluegardenproject/tracks/commit/ae5eb51c96dd03057e24e4b6f0e32fb6263ec20e))
* **trains:** Phase 3 step 1 is built ([9b9b23e](https://github.com/bluegardenproject/tracks/commit/9b9b23e99d9c5f65d71501da23899eacc61990d4))
* **trains:** Phase 3 step 3, the decision inbox, decided ([32b33b2](https://github.com/bluegardenproject/tracks/commit/32b33b2e2d5df24326858ab023ae107fd2c528c4))
* **trains:** Phase 3 step 5, checks Tracks runs, decided ([86e3422](https://github.com/bluegardenproject/tracks/commit/86e342233742a6f934943b2f24ed3a892e49fd71))
* **trains:** Phase 3, autonomous side tracks ([8695099](https://github.com/bluegardenproject/tracks/commit/8695099677d54cc32fbc5ee9d6a82976ba4ae270))
* **trains:** Phase 3, what [#286](https://github.com/bluegardenproject/tracks/issues/286) already reports and checks Tracks runs ([8b324e2](https://github.com/bluegardenproject/tracks/commit/8b324e2a7cac66f23a5a246202542a5b8bbb49dd))

## [3.11.0](https://github.com/bluegardenproject/tracks/compare/v3.10.0...v3.11.0) (2026-11-27)


### Features

* **mcp:** relay_send takes outcome and refs; agent tokens migrate as 0030 ([2a5cfbf](https://github.com/bluegardenproject/tracks/commit/2a5cfbfdd91a05cf76c6eac135f071df5efc2440))
* **mcp:** tracks mcp, Tracks' own MCP server for track agents ([23c03a0](https://github.com/bluegardenproject/tracks/commit/23c03a0e987c1f35cd959a6a73498e639e1e9d8b))
* **platform:** a side track's Platform leads back to its main track ([a5672d1](https://github.com/bluegardenproject/tracks/commit/a5672d128cd8ab4d5b17686c7f2c72d2bdbe0c57))
* **plugins:** the plugin manifest and store, with tracks plugin ([7503388](https://github.com/bluegardenproject/tracks/commit/7503388c452006278cc6a75eea13c93d45f3bf35))
* **relay:** outcome and refs, the envelope's first fields ([59a90f9](https://github.com/bluegardenproject/tracks/commit/59a90f9e393eec490e868c0b1afabbc47a5f4231))
* **side:** a main track ends its side tracks with tracks side end ([b44600f](https://github.com/bluegardenproject/tracks/commit/b44600f22569ac9e9a2f176349991c841dd6998f))
* **side:** side tracks ask their main track first and report blockers ([6f20d31](https://github.com/bluegardenproject/tracks/commit/6f20d316834293709c44ee322bc957e96c28448a))


### Bug Fixes

* **mcp:** the reviewer's warns on agent tokens ([48e8952](https://github.com/bluegardenproject/tracks/commit/48e8952c6708e701d67705919676f51b72fa2a8f))
* **plugins:** code passed off as a brief asks again on update ([5dd53ed](https://github.com/bluegardenproject/tracks/commit/5dd53edd4ba0fda491563360cd6270d932234849))
* **relaystation:** wrap a ref wider than the popup; omit empty refs from JSON ([318bdec](https://github.com/bluegardenproject/tracks/commit/318bdec29b4d7e448ba4e98892bc5aca54077659))


### Documentation

* **protocol:** Cursor's MCP prompt in plan and ask tracks is settled ([e2a1218](https://github.com/bluegardenproject/tracks/commit/e2a12180f3f4e5392ebb2eef98269d3c5463cd2c))
* **protocol:** no sandbox for plugins' code in v2, a follow-up discussion ([c057a90](https://github.com/bluegardenproject/tracks/commit/c057a90b872b26836b92148494d9586329323642))
* **protocol:** plugin decisions, Tracks' MCP server first, the Cursor spike ([85a1fe5](https://github.com/bluegardenproject/tracks/commit/85a1fe501aab0a3ab30f2fbea5ee75851f938ff0))
* **protocol:** the Cursor spike's findings ([77415c3](https://github.com/bluegardenproject/tracks/commit/77415c3ddfb9d0a089c8b7dc76ab8fec695af6bc))
* **protocol:** Tracks keeps its own trains safe, plugins answer for themselves ([5dc6765](https://github.com/bluegardenproject/tracks/commit/5dc6765f2e53e6b1b2ad7ba6ec2c3af67a10fc39))
* **roadmap:** migrations by name is to discuss first ([2037e1d](https://github.com/bluegardenproject/tracks/commit/2037e1d05b7dc02ab07cd0cb2a28843218262560))
* **roadmap:** record applied migrations by name ([f95e8d5](https://github.com/bluegardenproject/tracks/commit/f95e8d51391a822c0fd5c7e466cd60df496505ea))

## [3.10.0](https://github.com/bluegardenproject/tracks/compare/v3.9.0...v3.10.0) (2026-11-27)


### Features

* **settings:** Claude effort per track type ([b349ccf](https://github.com/bluegardenproject/tracks/commit/b349ccf82b5fa6a0587906939332f7d898253bdc))


### Bug Fixes

* **deps:** bump the go-minor-and-patch group with 5 updates ([f901dca](https://github.com/bluegardenproject/tracks/commit/f901dca9a7e78548c137e0f86b15fe7f28785808))
* **settings:** Effort field warns, clicks and keeps its engine ([42d89c8](https://github.com/bluegardenproject/tracks/commit/42d89c84b559e6f588e88c00d83a0db62e61148e))
* **settings:** every key acts on the field drawn as focused ([ad8d190](https://github.com/bluegardenproject/tracks/commit/ad8d19055de78a4100427b8b6d58de3ff7a375e3))
* **settings:** focus and unknown efforts in the Effort picker ([766563a](https://github.com/bluegardenproject/tracks/commit/766563a0155f4838e7f03b3eb2025503dd473e1c))
* **settings:** keep focus off a hidden Effort field ([14330ca](https://github.com/bluegardenproject/tracks/commit/14330cac6818a6d7269e97007d217c9c2d14e411))
* **workspace:** harden git refs, daemon worktree checks, and env copies ([be23ef7](https://github.com/bluegardenproject/tracks/commit/be23ef7f9e82609153891a9e2e64875e12d2cda5))


### Documentation

* **protocol:** v2 planning's agenda, where it stands, and the sandbox follow-up ([1d7d60d](https://github.com/bluegardenproject/tracks/commit/1d7d60dff0056143e2f6af4b29a9bf0cdedd270a))


### Miscellaneous

* **deps:** bump the actions group with 2 updates ([d4197c9](https://github.com/bluegardenproject/tracks/commit/d4197c9e6362d4002ba5801f34ec23f272269976))

## [3.9.0](https://github.com/bluegardenproject/tracks/compare/v3.8.0...v3.9.0) (2026-11-25)


### Features

* **agents:** Copilot's card points to GitHub's install docs ([e230bb9](https://github.com/bluegardenproject/tracks/commit/e230bb935e955ca2f2718294a0ddda48fa451311))
* **agents:** find and add GitHub Copilot on the Engines tab ([8fa29ab](https://github.com/bluegardenproject/tracks/commit/8fa29abeec5c1784d7d457a58ec6b83d43e12be8))
* **agents:** the main track's "Side tracks" paragraph ([c78bb15](https://github.com/bluegardenproject/tracks/commit/c78bb15f5b5532090924c6f4742a7df09c10d061))
* **cli:** reopen the tracks open when Tracks closed, without asking ([46ea5b2](https://github.com/bluegardenproject/tracks/commit/46ea5b2ca2037a542851aaf253e82d4388872454))
* **github:** ask before replying to human comments, a setting ([d83503b](https://github.com/bluegardenproject/tracks/commit/d83503b05226f6087ad45748df4f5a463c0e891e))
* **github:** one GraphQL query a poll for every PR ([9f41360](https://github.com/bluegardenproject/tracks/commit/9f413606114a9e3eb766117283ea71b72703c81d))
* **platform:** a main track's side tracks on its Platform ([0ae5bcc](https://github.com/bluegardenproject/tracks/commit/0ae5bcc5581187abd233767adcca5fef98c1eef1))
* **repos:** an optional prefix before the names of a repo's tracks ([e89cdbb](https://github.com/bluegardenproject/tracks/commit/e89cdbbec1de59b40a14ed053bcd9ac41b64c316))
* **review:** several reviewers in a track, one per target ([de98926](https://github.com/bluegardenproject/tracks/commit/de989263de683179121ad1ad99a466e91c98260c))
* **review:** the repo's Code owner narrows a review only when asked ([4bfaf3d](https://github.com/bluegardenproject/tracks/commit/4bfaf3d785492923e6644c2b7cd963e6826f8cce))
* **review:** tracks review --dir reviews another checkout of a track's repo ([e30b99e](https://github.com/bluegardenproject/tracks/commit/e30b99e5526b1691b1e4ceb77d9d82165d0b1e4f))
* **settings:** Settings → GitHub, the side tracks' policies ([18dcab4](https://github.com/bluegardenproject/tracks/commit/18dcab463737e4dc22589652a52d9d92689d7f17))
* **side:** GitHub's events on a side track's PR, by policy ([07b806f](https://github.com/bluegardenproject/tracks/commit/07b806f2e2bf2a89bb6d8479c2668bf7b88447d4))
* **side:** side tracks ask each other ([75e0879](https://github.com/bluegardenproject/tracks/commit/75e087978061f962f6af8b45c1cecdc7b7c1e71d))
* **side:** side tracks on their main track's relay ([dad83f1](https://github.com/bluegardenproject/tracks/commit/dad83f19f20f9d87e485f1a0b441482132912fd3))
* **side:** side tracks open draft PRs their main track promotes ([bbff9a6](https://github.com/bluegardenproject/tracks/commit/bbff9a6a0d8ef65a59bde456c8b13c6baf2ecd99))
* **side:** side tracks' model and tracks side new|list ([94e56f5](https://github.com/bluegardenproject/tracks/commit/94e56f55c6c1de7134464b76d73dfcfeb1d89c0b))
* **side:** stacked side tracks, and restacking ([14045aa](https://github.com/bluegardenproject/tracks/commit/14045aac9b7d266cbd95e71b6020f115f6a554f2))
* **station:** side tracks grouped under their main track ([f1c0692](https://github.com/bluegardenproject/tracks/commit/f1c069275b04a3aa2a26ad789e1ac1c811ad6d02))


### Bug Fixes

* **agents:** the main track answers with --kind answer, on stdin ([a6bc8fe](https://github.com/bluegardenproject/tracks/commit/a6bc8fe649f82f07ef34b17f9727a5787369de73))
* **cli:** the review's findings on reopening without asking ([e43ed5d](https://github.com/bluegardenproject/tracks/commit/e43ed5dabb3c845619dc157ed34e5a8cd0531737))
* **github:** a poll defines only the fragments it uses ([5c8549d](https://github.com/bluegardenproject/tracks/commit/5c8549de749493ab324199432e31c11cddb7e137))
* **github:** the poll's cost, and its partial answers ([a6b65cc](https://github.com/bluegardenproject/tracks/commit/a6b65cc24485cdcff026e26406d3dbc5d2334a00))
* **github:** the review's hints on the poll ([d392474](https://github.com/bluegardenproject/tracks/commit/d39247447194a1ccb70550bf3eb2ace901670da9))
* **platform:** the Relay Station's new count in a new attention colour ([db65e01](https://github.com/bluegardenproject/tracks/commit/db65e0144dc221510035bffdc6fbd250dc6e1061))
* **platform:** the review's findings on the side tracks ([14e5084](https://github.com/bluegardenproject/tracks/commit/14e508468f9c9f16a2296c2e1de7fe0270efb4ec))
* **platform:** the review's warnings on the side tracks ([aecbca6](https://github.com/bluegardenproject/tracks/commit/aecbca6448e87f7a070211e5c47c3b5805d093bf))
* **side:** a held instruction lets a stalled paste go ([e13ea62](https://github.com/bluegardenproject/tracks/commit/e13ea62b08965cd45d0213e4255b3c25cc0af637))
* **side:** a poll restacks before it tells its events ([f32baa1](https://github.com/bluegardenproject/tracks/commit/f32baa11d8e9d3b5d9fb087908e6936ab4725078))
* **side:** a poll's merges and events are its own, and always told ([f8a6a3f](https://github.com/bluegardenproject/tracks/commit/f8a6a3fc21f18c6f053c9a4d30aca89ad0b5f85c))
* **side:** a restack drops only its own repo's earlier one ([815ed01](https://github.com/bluegardenproject/tracks/commit/815ed01fd97121c6060edeedaa2c1e33e34991aa))
* **side:** a side track's prefix names another, and sibling talk wakes no main track ([01f2bc3](https://github.com/bluegardenproject/tracks/commit/01f2bc37f17df1c6331e69d20d47a5eeea4951c6))
* **side:** an instruction waits as a pointer does; ended side tracks' threads ([dfb67f0](https://github.com/bluegardenproject/tracks/commit/dfb67f0e5c6caaa5d30bebae2e2b150421c5b0be))
* **side:** instruction IDs are never reused; the review's warnings ([e150961](https://github.com/bluegardenproject/tracks/commit/e150961b698ae4a53d9958f9c7b5ba1174864569))
* **side:** name the main track from the lookup sideTrack made ([c545f51](https://github.com/bluegardenproject/tracks/commit/c545f51e8cb50b376c6933dac4401ffb20c8a9c1))
* **side:** restack through merges in the same poll; drop what a restack makes moot ([e97d033](https://github.com/bluegardenproject/tracks/commit/e97d033f13f39af988a461e7cb13a9fa1ba76e78))
* **side:** restacks only safe names, after the whole poll, with a fetch ([9d7d6ad](https://github.com/bluegardenproject/tracks/commit/9d7d6adc0d631ad776e6944b5f09abf7cb7facd4))
* **side:** stack only on Work tracks; a waiting restack takes conflicts ([8707810](https://github.com/bluegardenproject/tracks/commit/87078107b67ec8d51181ea14408cfe137942f12d))
* **side:** the review's findings on stacking ([cf18bfa](https://github.com/bluegardenproject/tracks/commit/cf18bfad0775dd1264fc7340bec93202f1f5085b))
* **side:** the review's findings on the GitHub policies ([acedb45](https://github.com/bluegardenproject/tracks/commit/acedb45a86d2cee6ad69814529522209fa37c60e))
* **side:** the review's last warnings on restacking ([1299aed](https://github.com/bluegardenproject/tracks/commit/1299aeda25b9dd57e64f2530d408e904cd15a225))
* **side:** the review's warnings on waiting instructions ([71eeaa6](https://github.com/bluegardenproject/tracks/commit/71eeaa6a75bcf50f1feef35966f6e973f9b8272c))
* **side:** unread settings act on nothing; archiving and derailing hand over ([0e53889](https://github.com/bluegardenproject/tracks/commit/0e53889e8742d18e41938a606137e3fa757aa200))
* **station:** a side track's cut prefix stays muted ([469c211](https://github.com/bluegardenproject/tracks/commit/469c2113dbb863aae6c526c3e0063d9e906990cc))
* **station:** the PR and errors statuses in columns of their own ([d1f3c63](https://github.com/bluegardenproject/tracks/commit/d1f3c632241dda7d85fd0593dfe00705a93cfcdf))
* **station:** the review's warning on a side track's narrowest name ([db25dfa](https://github.com/bluegardenproject/tracks/commit/db25dfa1a355c9272fc81fb76765e3f5629ca343))
* **store:** instructions' IDs AUTOINCREMENT in a migration of their own ([23a42ae](https://github.com/bluegardenproject/tracks/commit/23a42aea35867a9ceaea05a8e50fa8a2d410d483))
* **train:** Hide in button variant 5, End train in variant 2 ([138da35](https://github.com/bluegardenproject/tracks/commit/138da353dc2b8fec3148f99eed14aee23cf8a8bd))


### Code Refactoring

* **tracksview:** keys, clicks and hovers move to input.go ([ab74db8](https://github.com/bluegardenproject/tracks/commit/ab74db8b4111eaa2f5a7d876b36c0da8ea2c66ba))


### Documentation

* **design:** side tracks and GitHub's events, and plugins' policies ([944c4a3](https://github.com/bluegardenproject/tracks/commit/944c4a3ec921d1d0601e89d23c130d845ffba0ac))
* **protocol:** every train runs as many instances, picked by the track ([e66ed23](https://github.com/bluegardenproject/tracks/commit/e66ed23df20a47bb14471fb5df254360a8861e60))
* **review:** step 12, several reviewers, is built ([31b65ac](https://github.com/bluegardenproject/tracks/commit/31b65ac021eb15d657d050749a1f87ebc76ad065))
* **trains:** steps 1 to 9 built ([bed781b](https://github.com/bluegardenproject/tracks/commit/bed781ba60b2de2c142268bf678e8f0bfc93adc8))


### Miscellaneous

* **relay:** the pair limit in the help, reserved handles both ways ([8fa5922](https://github.com/bluegardenproject/tracks/commit/8fa592285538594da5cf55e0350a24f911a83a3e))

## [3.8.0](https://github.com/bluegardenproject/tracks/compare/v3.7.0...v3.8.0) (2026-11-25)


### Features

* **platform:** the Platform and Signals share the pane half and half ([adeb921](https://github.com/bluegardenproject/tracks/commit/adeb9214f50011d09a8837db13a5190df2fed0a1))


### Bug Fixes

* **platform:** keep the Platform 26 columns wide ([1099a36](https://github.com/bluegardenproject/tracks/commit/1099a36fb58fad3d139fde9fec1c671b7456d48b))
* **platform:** the review's findings on the Platform's size ([f9f0b8f](https://github.com/bluegardenproject/tracks/commit/f9f0b8f8df7451c72f103234082716d4e9f084fe))


### Documentation

* **platform:** SyncTrains fits the Platforms ([f62e337](https://github.com/bluegardenproject/tracks/commit/f62e3374488633315c64235621566946c205c244))

## [3.7.0](https://github.com/bluegardenproject/tracks/compare/v3.6.0...v3.7.0) (2026-11-25)


### Features

* **platform:** always show the Platform, in the Station's colours ([f6fdc3f](https://github.com/bluegardenproject/tracks/commit/f6fdc3f487c13854cddba27b63b6231cc3e5e9d5))
* **relay:** [@github](https://github.com/github)'s events on a track's PRs ([8b971fa](https://github.com/bluegardenproject/tracks/commit/8b971fa29db9d47c915343cd167eb114f33e8eb2))
* **trains:** confirm before End train ends a train ([be6d9d7](https://github.com/bluegardenproject/tracks/commit/be6d9d77b6e12bbf890ea5e24253ff24869c8af0))


### Bug Fixes

* **relay:** keep [@github](https://github.com/github)'s events through a review, and collect them ([17d8ae8](https://github.com/bluegardenproject/tracks/commit/17d8ae89ac53cb24e85b7220686e2e87b1edb720))
* **relay:** the review's hints on [@github](https://github.com/github)'s events ([67761bd](https://github.com/bluegardenproject/tracks/commit/67761bd71b45ea225cdd128b26c431e64004b55f))


### Code Refactoring

* **cli:** share the confirm popups' flow ([d347ae1](https://github.com/bluegardenproject/tracks/commit/d347ae1131b1629979317d18f143d5c33c28fdfc))


### Documentation

* **design:** side tracks' decisions ([dfe2e64](https://github.com/bluegardenproject/tracks/commit/dfe2e648743b8c86a1b3715741525c74ad424559))

## [3.6.0](https://github.com/bluegardenproject/tracks/compare/v3.5.0...v3.6.0) (2026-11-25)


### Features

* **agents:** the relay paragraph in Work and Review prompts ([f159b35](https://github.com/bluegardenproject/tracks/commit/f159b356d3907ac301ebdd1b3c85eac1d1cc6f79))
* **notify:** tell the user when a train reports ([fc1a1a1](https://github.com/bluegardenproject/tracks/commit/fc1a1a1f2d9f54587b0d2137038d761961d279df))
* **platform:** a click on a train opens its overlay ([05012cc](https://github.com/bluegardenproject/tracks/commit/05012ccca4f4d112586ee48ffd0111eba8408daa))
* **platform:** a track window's trains on its left ([bb4eceb](https://github.com/bluegardenproject/tracks/commit/bb4eceb81e4d717b822d11c9c1830a20a5e27477))
* **platform:** Signals, the Relay Station and the PRs' comments ([dc0d788](https://github.com/bluegardenproject/tracks/commit/dc0d788be40cefa245237be184ccfc719b7bfe91))
* **relay:** collect messages a held pointer waits for ([db98027](https://github.com/bluegardenproject/tracks/commit/db980278c9ee007e89586fd058b7a57e55efe038))
* **relay:** messages between a track and its trains ([fae5984](https://github.com/bluegardenproject/tracks/commit/fae59842a2b49a6513e91c704a4b5c096162d5a5))
* **relay:** point an agent to its messages ([744dc21](https://github.com/bluegardenproject/tracks/commit/744dc213789c2063719f4254a80bce2b0bb214a5))
* **relay:** the Relay Station ([f1048a8](https://github.com/bluegardenproject/tracks/commit/f1048a8c8ba190b8b97e2a75a576d37bdd3efa12))
* **relay:** the reviewer on the relay ([e071a9a](https://github.com/bluegardenproject/tracks/commit/e071a9a014d4c556044066a7b67b2fe1ead89b75))
* **relay:** what holds a pointer back from an agent ([836bd0f](https://github.com/bluegardenproject/tracks/commit/836bd0f6bb951c5956c557d45d6a5c145a02a42e))
* **settings:** the reviewer's prefix for its handles ([2e4e717](https://github.com/bluegardenproject/tracks/commit/2e4e7172be07cc91e60c565add6bbcd31f5b2168))
* **station:** open a Review track from a pull request link in Fast Track ([a213308](https://github.com/bluegardenproject/tracks/commit/a213308179929389a074e9a5ed133dd0bae16919))
* **tracks:** note where an independent track was started from ([e7296c0](https://github.com/bluegardenproject/tracks/commit/e7296c0c5e39c9e85e6e62d2282bf738bd723e1e))
* **train:** a session per train and its overlay ([dc0e538](https://github.com/bluegardenproject/tracks/commit/dc0e5384cddeca5831ab57d0b49b36a68fec7e50))
* **train:** list and end a track's trains, the reviewer the first ([317b718](https://github.com/bluegardenproject/tracks/commit/317b718552b419105920b7bf45a27702a2390174))


### Bug Fixes

* **platform:** a Signals click's notice shows under Signals ([1efeb82](https://github.com/bluegardenproject/tracks/commit/1efeb825d5ddd0a9120e3f003d741186bc4960af))
* **platform:** a track whose agent exited keeps its Platform ([e622ce4](https://github.com/bluegardenproject/tracks/commit/e622ce460f5e12574aa3e35f0bca3cc6db2a4794))
* **platform:** the right column leaves the Platform its width ([ec45ca9](https://github.com/bluegardenproject/tracks/commit/ec45ca9890f93d3a843f73c863173a53313b0bab))
* **platform:** the tick doesn't wait for a review starting ([a0b0bef](https://github.com/bluegardenproject/tracks/commit/a0b0bef2febfdfb507d55fa2f6981f2294a167fb))
* **relay:** a collected pointer is done once pasted ([974926b](https://github.com/bluegardenproject/tracks/commit/974926b3e70c509ce00b296ae7100e5d8c3aaf17))
* **relay:** a new agent starts with no turn known ([dec7e93](https://github.com/bluegardenproject/tracks/commit/dec7e93c954d3da24f912df9791ec1be3428a08c))
* **relay:** a reviewer that goes with its track says so ([2de4b18](https://github.com/bluegardenproject/tracks/commit/2de4b18d010dbaedee1b8148d87af2ae482db3b0))
* **relay:** a turn is noted under Report's lock ([e86d67d](https://github.com/bluegardenproject/tracks/commit/e86d67d272938aa3d572066b7adaa980e517a05f))
* **relay:** check a message is UTF-8 before JSON hides it ([1efa19c](https://github.com/bluegardenproject/tracks/commit/1efa19c5abafa3aaf45a3e5b4ed3fa9d2773dc69))
* **relay:** Collect messages goes and stays as it should ([49ac9b8](https://github.com/bluegardenproject/tracks/commit/49ac9b8f8c44bfdcb93b9ce8e6d6b5cf53024eb7))
* **relay:** joined and left always pair up ([76d62ac](https://github.com/bluegardenproject/tracks/commit/76d62ac7678397f84e3d0d2983495b15e300c6f0))
* **relay:** look again under the lock before a pointer goes ([591a22d](https://github.com/bluegardenproject/tracks/commit/591a22d3748a13aca9c579f3e1740a12d89ed1c0))
* **relay:** no pointer into a shell, and none lost to a short turn ([d8a9d12](https://github.com/bluegardenproject/tracks/commit/d8a9d12680f8b0015a0475427f6a23f99a27253e))
* **relay:** no pointer while the user scrolls back ([33071e7](https://github.com/bluegardenproject/tracks/commit/33071e7f982f1aa4a5e43b28b3c3e4ed2cea457d))
* **relay:** no turn noted for an agent that's gone ([0c24319](https://github.com/bluegardenproject/tracks/commit/0c24319d918eaa253cad4116568666f875193709))
* **relay:** show takes [#12](https://github.com/bluegardenproject/tracks/issues/12), and a refused send says why ([bb03754](https://github.com/bluegardenproject/tracks/commit/bb03754368031387dec8c46c3ad2d0a7929ce44a))
* **relay:** the Relay Station follows a restarted daemon ([ee5fc60](https://github.com/bluegardenproject/tracks/commit/ee5fc605366debaf4f45bacad29f13e1d85dd5b5))
* **relay:** the reviewer's notices hold whatever ends it ([6c69a09](https://github.com/bluegardenproject/tracks/commit/6c69a09bfe7c6cbee1c7ae447465348e8cb1e5ab))
* **settings:** an edit of the prefix ends when focus leaves it ([be55af8](https://github.com/bluegardenproject/tracks/commit/be55af8c20c0404f03d26f09a52c41278ba0183c))
* **settings:** keep Trains (agents) whole in the narrowest side-by-side Settings ([12bcfa5](https://github.com/bluegardenproject/tracks/commit/12bcfa591e1f329292d964af51f9ec4130918193))
* **settings:** the prefix's error stays until its text changes ([51b2562](https://github.com/bluegardenproject/tracks/commit/51b2562a50cce230727b898ae90c4b4f1b8bf619))
* **tmux:** read a client's session from list-clients ([378d857](https://github.com/bluegardenproject/tracks/commit/378d857e2ee98c8826049871f5348c1e3bc26d09))
* **tracks:** compare the comments' counts under the lock ([8df0b7d](https://github.com/bluegardenproject/tracks/commit/8df0b7d3c9e1e8eb5a1bf06d88980b4051cff25d))
* **train:** a train is listed while its pane is open ([1abd446](https://github.com/bluegardenproject/tracks/commit/1abd446d7cd67f00e08185e3d2c0bfa067c05871))
* **train:** no ghost reviewer after its track ends; a train's status in review ([ebd98d5](https://github.com/bluegardenproject/tracks/commit/ebd98d59f9de294bbe53e912d741d364627578c4))
* **train:** prefix keys in an overlay leave the tracks alone ([fe613cd](https://github.com/bluegardenproject/tracks/commit/fe613cd3b37bcb0021396a21e217a2401fc96b28))
* **train:** Quick Access reads its own client's session ([65cb969](https://github.com/bluegardenproject/tracks/commit/65cb969cf6d7f3f1c3615a251941dad76ee2afe5))


### Code Refactoring

* **settings:** name the Agents section Trains (agents) ([9b9e8e9](https://github.com/bluegardenproject/tracks/commit/9b9e8e90f6a8a26641e9133cf8e5995523d354c8))
* **widget:** draw status badges in ui/widget ([ea07331](https://github.com/bluegardenproject/tracks/commit/ea07331573dca52c5e1ef9528bb43c8be9cfaf6b))
* **widget:** keep badgeTokens unexported, test Badge ([495a11e](https://github.com/bluegardenproject/tracks/commit/495a11ef783588868b050fe965d80b73c5a170da))


### Documentation

* **design:** an agent protocol to explore for v2 ([ea6e1c9](https://github.com/bluegardenproject/tracks/commit/ea6e1c9f001b93d07904deb462e8930b6599e322))
* **design:** GitHub's news on the relay ([c9998ae](https://github.com/bluegardenproject/tracks/commit/c9998aeb54f0556249a13e3006dc038feabef2b7))
* **design:** side tracks, a main track's parallel builders ([6c6fd3f](https://github.com/bluegardenproject/tracks/commit/6c6fd3fa44457817465dea0358361738216ab1d6))
* **design:** the PR comment buttons move to Signals ([2d83a31](https://github.com/bluegardenproject/tracks/commit/2d83a31b2fbdbaa5a00fa8d0c0fad80c96a1bf92))
* **design:** the scrollback holds a pointer back too ([430253c](https://github.com/bluegardenproject/tracks/commit/430253cf336411c5cfe2843bb94e4115ad175d7b))
* **design:** trains list who's on the platform, and hear who joins ([28e06d4](https://github.com/bluegardenproject/tracks/commit/28e06d4fb4d163aecf97a198c3de96dc53f46ebd))
* **design:** trains, read-only agents a track hands tasks to ([bfb7719](https://github.com/bluegardenproject/tracks/commit/bfb7719c1f94ff5ffeb449a4620cf6bcc29d671e))
* **design:** trains' commands, restarts and missing reports; the Relay Station ([b0fc88c](https://github.com/bluegardenproject/tracks/commit/b0fc88c6c1e97b56fbc34af987d40690780efc1a))
* **design:** trains' spike findings; the Reviewer first, on the relay ([4063a41](https://github.com/bluegardenproject/tracks/commit/4063a418b53e0bc249ac95b986773461231193b7))
* **design:** trains' step 7, the overlay, is built ([43dd4bd](https://github.com/bluegardenproject/tracks/commit/43dd4bd1673761f1ab43ec11470b7da4dab4e315))


### Miscellaneous

* drop the Station's Cost column and the cost reckoning ([e2534e2](https://github.com/bluegardenproject/tracks/commit/e2534e21e11fbbb81ea1747bd9e71f239caa8729))

## [3.5.0](https://github.com/bluegardenproject/tracks/compare/v3.4.0...v3.5.0) (2026-11-20)


### Features

* **review:** stream a Cursor reviewer's turn into its pane ([eba7449](https://github.com/bluegardenproject/tracks/commit/eba7449ea872f70e7d421ab5388098aa5b949fa4))


### Bug Fixes

* **review:** hold back Cursor's repeated segments, keep the last one ([c1ce58a](https://github.com/bluegardenproject/tracks/commit/c1ce58a64fc81c661534727920a7982ad9a82cc0))
* **review:** keep a Cursor review's report segment, and emoji whole ([e3c9a64](https://github.com/bluegardenproject/tracks/commit/e3c9a642221358d73bc0b4f096dd75a06dd0f9d4))
* **review:** say in a Cursor reviewer's pane that it's at work ([d4f40f9](https://github.com/bluegardenproject/tracks/commit/d4f40f9e5a179657e02c7ac30ebd9ed09604e4d0))

## [3.4.0](https://github.com/bluegardenproject/tracks/compare/v3.3.0...v3.4.0) (2026-11-20)


### Features

* **agents:** ask the user before opening a pull request ([b702acc](https://github.com/bluegardenproject/tracks/commit/b702acc3e78527b92529463b4557ea3acc903440))
* **cli:** let agents open a new track with tracks new ([f86e148](https://github.com/bluegardenproject/tracks/commit/f86e1489aefb136bef0aca6cebf7ee252baab555))
* **footer:** close the track's reviewer from the footer ([f6628c5](https://github.com/bluegardenproject/tracks/commit/f6628c5aa695265213b05c6ba43965734a8bf280))
* **footer:** open and hide the track's reviewer from the footer ([021a28d](https://github.com/bluegardenproject/tracks/commit/021a28d784ade4b7cdfd53be79c1a4ab434aa5e9))
* **repos:** a Code owner per repo for Review tracks' reviews ([4271b9e](https://github.com/bluegardenproject/tracks/commit/4271b9eda597cf6868bc3eb6de27b4687ded2211))
* **review:** ask the track's reviewer about its review ([a89cfb3](https://github.com/bluegardenproject/tracks/commit/a89cfb373c7a0af917123905410114eb2a8930e6))
* **review:** bring the pull request into a Review track's packet ([3d0759d](https://github.com/bluegardenproject/tracks/commit/3d0759d68bfb97ead7b870f20620bcb6112d48af))
* **review:** give the reviewer a packet of the change ([313f00b](https://github.com/bluegardenproject/tracks/commit/313f00ba5b5415e9d46678e1c724c1ad2e3fb72c))
* **review:** orchestrators review through the track's reviewer pane ([92dc519](https://github.com/bluegardenproject/tracks/commit/92dc519e205dfb5fc1049ad281e1aec392e3f99c))
* **review:** rate each finding's confidence and likelihood ([aaf8c65](https://github.com/bluegardenproject/tracks/commit/aaf8c65b9e3fb88efe3fd0237470890b274e8212))
* **review:** review only a code owner's part ([c0091b3](https://github.com/bluegardenproject/tracks/commit/c0091b3853ea0980ef1f566ce556095f7493211f))
* **review:** run the reviewer in a hidden pane of the track ([50fbb8e](https://github.com/bluegardenproject/tracks/commit/50fbb8e0518356631cd8678ca78919cefab19aef))
* **review:** run tracks review on any engine and model ([ed122f0](https://github.com/bluegardenproject/tracks/commit/ed122f06463fb7a8e3a647142f62dc459a549c7c))
* **review:** show a Claude reviewer stuck on its trust question ([eaded6d](https://github.com/bluegardenproject/tracks/commit/eaded6dfaccb539c83a222ad71d3e04ad17a87bd))
* **tracksview:** pick the reviewer's agent and model in Settings → Agents ([67276ac](https://github.com/bluegardenproject/tracks/commit/67276acd3aa279a71307abfe601ffc2dc14c1239))
* **trackwin:** keep a track's panes hidden, and show them on demand ([0d973da](https://github.com/bluegardenproject/tracks/commit/0d973da727e09fccc0fbe29b12efce9273c0ab22))


### Bug Fixes

* **review:** check the whole worktree, and hash files as streams ([738d284](https://github.com/bluegardenproject/tracks/commit/738d284a69fc6601b825880bbf05510f799533c2))
* **review:** measure the trust window on the real clock ([77f1d1c](https://github.com/bluegardenproject/tracks/commit/77f1d1c8ae7aba6d88caefe391ad43bcd51a5473))
* **review:** survive untracked symlinks and an unknown track engine ([ac3ddf4](https://github.com/bluegardenproject/tracks/commit/ac3ddf45c17037df3cb708db96106e8cd7adb20c))
* **trackwin:** end hidden panes with their track, and the hidden session with them ([3c0c35d](https://github.com/bluegardenproject/tracks/commit/3c0c35d613a56b14ed5c74ee8265ac66507d7170))


### Documentation

* add the reviews design ([ec7242b](https://github.com/bluegardenproject/tracks/commit/ec7242b12f358e7902f49dc96deda44c44ce811c))
* describe the Claude reviewer as built ([51119a5](https://github.com/bluegardenproject/tracks/commit/51119a5de0051de2780589ecfcc4a5eaf243f672))
* move the reviewer into a hidden pane of its own ([cce999b](https://github.com/bluegardenproject/tracks/commit/cce999b16f591a1ce1c44f1981c60e1c71b20524))
* say what the reviewer and each orchestrator may do ([9745d78](https://github.com/bluegardenproject/tracks/commit/9745d78d2b376922586c05422d1b086000d45b99))
* settle follow-ups and local checks in the reviews design ([515f51d](https://github.com/bluegardenproject/tracks/commit/515f51d6caea3980953bdcb7d3808fb30ec70b5f))


### Miscellaneous

* **review:** small clean-ups after the reviewer steps ([8a99725](https://github.com/bluegardenproject/tracks/commit/8a997250e8980964e93b080944159911eebb46fc))

## [3.3.0](https://github.com/bluegardenproject/tracks/compare/v3.2.0...v3.3.0) (2026-11-18)


### Features

* **cli:** let agents list and close the panes beside them ([87c5e52](https://github.com/bluegardenproject/tracks/commit/87c5e529cf60a05c9799d0e1e4b68a1190d3a5f1))


### Bug Fixes

* **agents:** keep Review tracks from changing, committing or pushing ([b4f7b8b](https://github.com/bluegardenproject/tracks/commit/b4f7b8b3604932a4f8388275fc872c24831e6c3e))
* **agents:** put an empty line between the code reviewer's findings ([f9adb64](https://github.com/bluegardenproject/tracks/commit/f9adb648e2410a8f6e0d86b50302a3f6441db08e))
* **cli:** spare the caller and the pane's shell when closing panes ([ce2f3d7](https://github.com/bluegardenproject/tracks/commit/ce2f3d749412f08c7d00bba5d703656f9bb3f483))

## [3.2.0](https://github.com/bluegardenproject/tracks/compare/v3.1.1...v3.2.0) (2026-11-09)


### Features

* **agents:** group review findings by file ([9a602f6](https://github.com/bluegardenproject/tracks/commit/9a602f612c3b74e02fb5cdbbfb2f5e3bdd9dc5cd))
* **agents:** sharpen the code reviewer's instructions ([f62bfa3](https://github.com/bluegardenproject/tracks/commit/f62bfa365959ed2c35dc682ca549621e25f4793e))


### Bug Fixes

* **agents:** honour a named base and match the layout example to its rules ([c8b2c61](https://github.com/bluegardenproject/tracks/commit/c8b2c617bc37132ef28902d2a66a29d5a9643695))
* **trackwin:** even out the column when one of its panes closed ([811ca1d](https://github.com/bluegardenproject/tracks/commit/811ca1d620761515eddceb87e262c6e2c6257c45))
* **trackwin:** split again when the column's last pane closed ([55cba7b](https://github.com/bluegardenproject/tracks/commit/55cba7bd09490a2625e8bc7b8c89b6477f1217cb))


### Documentation

* add Scala field test findings to the backends plan ([aedf4c9](https://github.com/bluegardenproject/tracks/commit/aedf4c9451f250e364d8fcc8f6fe17f8aa73917d))
* plan backends, repo config and services ([75644ff](https://github.com/bluegardenproject/tracks/commit/75644ff2737cdac62afb2efa4916cee573bc5202))

## [3.1.1](https://github.com/bluegardenproject/tracks/compare/v3.1.0...v3.1.1) (2026-10-14)


### Bug Fixes

* **footer:** colour PR buttons in turn so neighbours never match ([6895920](https://github.com/bluegardenproject/tracks/commit/68959204eaa1fcea488ee3bdf447129501685865))

## [3.1.0](https://github.com/bluegardenproject/tracks/compare/v3.0.0...v3.1.0) (2026-10-14)


### Features

* **footer:** a button per PR with open comments, in four colour variants ([761e905](https://github.com/bluegardenproject/tracks/commit/761e905f39d18b97bbf4fd2c39c11a80b4a40670))
* **footer:** show the track's name, status and agent in the empty top row ([976686a](https://github.com/bluegardenproject/tracks/commit/976686acffe1fd08ea6e577b7b8079ecb0e03636))

## [3.0.0](https://github.com/bluegardenproject/tracks/compare/v2.2.1...v3.0.0) (2026-10-14)


### ⚠ BREAKING CHANGES

* **tmux:** Tracks needs tmux 3.4 or newer and refuses to start on older versions. Ubuntu 22.04 (3.2a) and Debian 12 (3.3a) need a newer tmux.

### Features

* **agents:** amend review fixes and force-push with lease, without citing hashes ([081bfdd](https://github.com/bluegardenproject/tracks/commit/081bfdd327e9ba76703bd5e3e92791564a19d99c))
* **footer:** add track actions, starting with solving open PR comments ([723208c](https://github.com/bluegardenproject/tracks/commit/723208c30d7267d13bc3d03616a0ab6b0c93e05f))
* **footer:** centre the track actions above the track list ([421ac3a](https://github.com/bluegardenproject/tracks/commit/421ac3a2822786d01631549beacfe6aff3be19c7))
* **tmux:** require tmux 3.4 or newer ([ac0cad3](https://github.com/bluegardenproject/tracks/commit/ac0cad3d3fab7729b64acaf264a9699c95b73b07))

## [2.2.1](https://github.com/bluegardenproject/tracks/compare/v2.2.0...v2.2.1) (2026-10-13)


### Bug Fixes

* **agents:** ask which dev servers to start when a track has several ([8fb8382](https://github.com/bluegardenproject/tracks/commit/8fb838231c47dca8252e39edb6e99d810698c4ab))

## [2.2.0](https://github.com/bluegardenproject/tracks/compare/v2.1.1...v2.2.0) (2026-10-13)


### Features

* **addtrack:** make the review prompt optional ([692bd5d](https://github.com/bluegardenproject/tracks/commit/692bd5d6a3fe6a21092ae1106fa6ea2e95586a8c))
* **tracksview:** frame the setup and each dev server in the repo form ([b657f3b](https://github.com/bluegardenproject/tracks/commit/b657f3bf1985f03877081bae82a6630330ccace8))
* **tracksview:** rename a track from its details ([5e5e5b0](https://github.com/bluegardenproject/tracks/commit/5e5e5b08ce5b765630876c601e5d14bb3cd1bc96))

## [2.1.1](https://github.com/bluegardenproject/tracks/compare/v2.1.0...v2.1.1) (2026-10-06)


### Bug Fixes

* **agents:** start dev servers only when the user asks ([9174ff6](https://github.com/bluegardenproject/tracks/commit/9174ff686567822487538889a184b963ff3eb49c))
* **hooks:** let Claude's sandbox reach the daemon socket ([1c0fd88](https://github.com/bluegardenproject/tracks/commit/1c0fd889e87351eaf325b8bcd12b3142f620e01c))

## [2.1.0](https://github.com/bluegardenproject/tracks/compare/v2.0.1...v2.1.0) (2026-10-06)


### Features

* **agents:** the work and review prompts know the dev servers ([6d8d4bd](https://github.com/bluegardenproject/tracks/commit/6d8d4bdc373e896427f180b0f85a65b030688337))
* **proxy:** the daemon forwards output ports to dev servers ([988d5e9](https://github.com/bluegardenproject/tracks/commit/988d5e990a910a45f7d7d3a67b662c8f3ea354be))
* **repos:** setup command and dev servers per repo ([8cf6bdf](https://github.com/bluegardenproject/tracks/commit/8cf6bdf146241a375653310153ba7230a0de56cc))
* **tracks:** find what listens in a track's panes ([d441f5b](https://github.com/bluegardenproject/tracks/commit/d441f5bc9e96291a8d351d958bc1b8092e48055c))
* **tracks:** run each repo's setup in a pane, and copy .env files ([1cc7c20](https://github.com/bluegardenproject/tracks/commit/1cc7c20a9687e7a8dca835765870c95576e7fa4e))
* **tracks:** server and setup errors on Station ([8c1b824](https://github.com/bluegardenproject/tracks/commit/8c1b824fa180c6771069a37572cf02671e35ce66))
* **tracks:** tracks up, down and logs run dev servers in panes ([140a338](https://github.com/bluegardenproject/tracks/commit/140a338b08bb1147f71a5f3c58ff5b44cea7ab51))
* **tracksview:** the Proxy tab ([0c0cdee](https://github.com/bluegardenproject/tracks/commit/0c0cdee5586e29b70be7084fcbaca0d4312edc01))


### Bug Fixes

* **tracks:** stopping a dev server doesn't wait on zombies ([3fc9515](https://github.com/bluegardenproject/tracks/commit/3fc9515437e5f8cbc475179d6254fdc43f4561b9))
* **trackwin:** a setup that finishes before its pane is labelled isn't an error ([fbadd27](https://github.com/bluegardenproject/tracks/commit/fbadd279e1193b11a25b066eacac3b890e863117))

## [2.0.1](https://github.com/bluegardenproject/tracks/compare/v2.0.0...v2.0.1) (2026-10-02)


### Bug Fixes

* **install:** replace the binary atomically in make install ([11b768c](https://github.com/bluegardenproject/tracks/commit/11b768cfb53f15e9a344bf52e02c34b340e6d284))

## [2.0.0](https://github.com/bluegardenproject/tracks/compare/v1.3.1...v2.0.0) (2026-10-02)


### ⚠ BREAKING CHANGES

* v1 is gone. Finish v1's tracks and stop v1 before installing; its worktrees stay in ~/.local/state/tracks/worktrees but no binary resumes them. Dev servers and the proxy (`tracks up`, `down`, `services`, `url`) are not in 2.0.0.

### Features

* Tracks v2 replaces v1 ([a8a2602](https://github.com/bluegardenproject/tracks/commit/a8a2602f03b23b43aaa465a1a1d09f31140f5d65))


### Miscellaneous

* **v2:** AGENTS.md describes one app ([3228bfb](https://github.com/bluegardenproject/tracks/commit/3228bfbd84b2e5b8436647838079567e1e0dc511))
* **v2:** build, CI and scripts for tracks without v1 ([ec229b3](https://github.com/bluegardenproject/tracks/commit/ec229b33c0200dc0af00d3f000e26052f6337486))
* **v2:** CI and releases build with Go 1.27 ([3bd1c2c](https://github.com/bluegardenproject/tracks/commit/3bd1c2c230c532b44250715f3c47e8de725916d2))
* **v2:** delete v1; tracks runs v2 ([88ea517](https://github.com/bluegardenproject/tracks/commit/88ea517af2098d902359b87d6aac7c004b62e2ac))
* **v2:** golden files keep the prompts, texts and helpers ([d8ec973](https://github.com/bluegardenproject/tracks/commit/d8ec97380ed1aafa287a5cb979fbed95223f559a))
* **v2:** install.sh --local installs a binary from a checkout ([dc8d9fe](https://github.com/bluegardenproject/tracks/commit/dc8d9fe913675a294205d2d65c87d83d417d7307))
* **v2:** internal/v2 moves up to internal ([b760a4b](https://github.com/bluegardenproject/tracks/commit/b760a4b746da109db2085582a99cbba90d94c639))
* **v2:** plain names and paths; no --new-app ([e3a5f49](https://github.com/bluegardenproject/tracks/commit/e3a5f4926bd4ced1ff94b87a4a8d789c062f01b5))
* **v2:** the golden files replace the comparisons with v1 ([c59aebf](https://github.com/bluegardenproject/tracks/commit/c59aebf4fe5eb4b2efb9810fc24dc621fc66d86f))
* **v2:** the README describes v2, with a glossary ([42ac566](https://github.com/bluegardenproject/tracks/commit/42ac5661117f4d18d6da27cc74f611cc81252fd4))
* **v2:** the ROADMAP lists v2's open items ([1136117](https://github.com/bluegardenproject/tracks/commit/11361178e1aa235e674c29e84ecaef96dbf95c6e))
* **v2:** tracks update ([2d810bb](https://github.com/bluegardenproject/tracks/commit/2d810bb94070e32e03d23ad15cb0d6d6671932b7))
* **v2:** tracks version ([6edd470](https://github.com/bluegardenproject/tracks/commit/6edd470985524369faa58d69eeaf64a036e32ed5))
* **v2:** usage owns its Usage type ([d1a7a16](https://github.com/bluegardenproject/tracks/commit/d1a7a16cf44e6ab7b013c79b84b517e5a6e0c8e7))

## [1.3.1](https://github.com/bluegardenproject/tracks/compare/v1.3.0...v1.3.1) (2026-10-01)


### Miscellaneous

* **v2:** a hidden hook command that reports what the agent does ([8a48df0](https://github.com/bluegardenproject/tracks/commit/8a48df0d8798587bf090006826b8b41b91fc898d))
* **v2:** a report method in the daemon for track events ([328cff6](https://github.com/bluegardenproject/tracks/commit/328cff6a330de1f185a388ad72e1cb3c79f9e461))
* **v2:** a track's pull requests and their status ([f45017f](https://github.com/bluegardenproject/tracks/commit/f45017fea8f26c9ac803f24e10330e277986bb0a))
* **v2:** add a data source for screens, with fake details for demo tracks ([1e4acbc](https://github.com/bluegardenproject/tracks/commit/1e4acbc9f7894c99750d4d95dffc34f12394388d))
* **v2:** add a Track placeholder to Settings ([a719487](https://github.com/bluegardenproject/tracks/commit/a71948751c138a616a019be5fe089fad8a48325d))
* **v2:** add agents to the code map ([1ce5987](https://github.com/bluegardenproject/tracks/commit/1ce59874a20437c65635edd573a6a9612f3094c4))
* **v2:** add repo rules checked against git ([d42ca14](https://github.com/bluegardenproject/tracks/commit/d42ca14a0a7a612d260c7912ea72702f5150e711))
* **v2:** add table and accent border colour tokens ([55c8a9a](https://github.com/bluegardenproject/tracks/commit/55c8a9a001acfd8ab8a552073c50c0e2dc622480))
* **v2:** add the daemon and its protocol ([6eb7b94](https://github.com/bluegardenproject/tracks/commit/6eb7b943a063e889dfaee54d1856d27d02ce18dd))
* **v2:** add the New track form ([8c0f510](https://github.com/bluegardenproject/tracks/commit/8c0f5107965e7ea95d1826ed624c9811f7b9e13f))
* **v2:** add the settings file and the themes folder ([752c22f](https://github.com/bluegardenproject/tracks/commit/752c22fdfd5f8121a67f74bb771e86e507cfe66c))
* **v2:** add the SQLite store with forward migrations ([ac14f2a](https://github.com/bluegardenproject/tracks/commit/ac14f2a471d34c99d5f7952bd6c229d786d5be47))
* **v2:** add tracks to the domain and the store ([1ac1a05](https://github.com/bluegardenproject/tracks/commit/1ac1a05320b2b7923bcec9f982c668be4060e257))
* **v2:** agents stop and ask when a link can't be read ([7ebcbd8](https://github.com/bluegardenproject/tracks/commit/7ebcbd8a5a7c15a0f1fa606d64dad92a55d4c360))
* **v2:** archive and auto-archive ended tracks ([1573e2b](https://github.com/bluegardenproject/tracks/commit/1573e2bbf4503cb523a12116c8be9cbf0d688a4a))
* **v2:** archive button in the track details ([d396701](https://github.com/bluegardenproject/tracks/commit/d396701011bb3e4f04bc91206cb7a29333779899))
* **v2:** archive method, hourly auto-archive and a 1-minute PR poll ([162aa30](https://github.com/bluegardenproject/tracks/commit/162aa302788d383e4ef856032ba70a0284f657af))
* **v2:** Archive removes the branches too, and checks what would be lost ([a69ffb7](https://github.com/bluegardenproject/tracks/commit/a69ffb711e9a83a3a3fef26ac114047bd75fa78e))
* **v2:** archived tracks, left out of Station's list ([69e16e1](https://github.com/bluegardenproject/tracks/commit/69e16e132470774a9d63d41059cd7421eba13e6d))
* **v2:** ask to reopen the interrupted tracks at start ([ea1d32b](https://github.com/bluegardenproject/tracks/commit/ea1d32b9e3cb143cab9feae7717ccbe9145211b1))
* **v2:** auto-archive's keep leaves the branches too ([75963a5](https://github.com/bluegardenproject/tracks/commit/75963a5ee7a6f9b43e02585585bf7665596e92c7))
* **v2:** build agent command lines with v1's prompts ([a779f5d](https://github.com/bluegardenproject/tracks/commit/a779f5d8534ffdfae25290885bad9a7d27605274))
* **v2:** build the Engines tab ([a4318fc](https://github.com/bluegardenproject/tracks/commit/a4318fc5f37d7f92ad791c616250444c38317d22))
* **v2:** build the Repositories tab ([167bdc0](https://github.com/bluegardenproject/tracks/commit/167bdc0073debc2b5a11a36b28c0de318535c167))
* **v2:** build the Settings tab with theme files ([d12d9d9](https://github.com/bluegardenproject/tracks/commit/d12d9d9beec656034f1972b1a384911b7e626cf1))
* **v2:** check a track's worktrees before cleaning it ([ea09ce8](https://github.com/bluegardenproject/tracks/commit/ea09ce8404053f1ef8658a20ac05c4b1cb5ad78e))
* **v2:** chunk 4 is done, its plans go ([b92836b](https://github.com/bluegardenproject/tracks/commit/b92836bb8fd6ca04ff9c8c8bf7b2059513508060))
* **v2:** clean and re-create track worktrees ([b620211](https://github.com/bluegardenproject/tracks/commit/b620211e282cbb75ca62751e05d82a7f733a66a6))
* **v2:** clear action required when a Claude dialog closes without a hook ([81c0d98](https://github.com/bluegardenproject/tracks/commit/81c0d988f1052d5c3ce97ef9e34d0a167646e11c))
* **v2:** Close Tracks in Quick Access ([f215c6b](https://github.com/bluegardenproject/tracks/commit/f215c6be3fe1ddef76ec8db9abb17eb2de1838f9))
* **v2:** closed means archived, and an unarchived track is done ([da9d46a](https://github.com/bluegardenproject/tracks/commit/da9d46a91f9869a3aca4a0dcf9a89fefc20d7694))
* **v2:** closing Tracks and reopening are built ([fbe05bb](https://github.com/bluegardenproject/tracks/commit/fbe05bb09bc6a6ec4e9ba769e43f009691f5028b))
* **v2:** Create runs on the agent and model a request picks ([a46ea91](https://github.com/bluegardenproject/tracks/commit/a46ea911c93d70a6071cd6c4ba6e368348c5c817))
* **v2:** create tracks from the New track form ([cfbf6bf](https://github.com/bluegardenproject/tracks/commit/cfbf6bfaac79e5565511b41fda69c71ca338511f))
* **v2:** create, list and end tracks ([4d9244a](https://github.com/bluegardenproject/tracks/commit/4d9244a0ccecc165b4b485d9a46b73e171a2ee09))
* **v2:** Cursor's create-chat under XDG_CONFIG_HOME is a follow-up ([dad3316](https://github.com/bluegardenproject/tracks/commit/dad331672358f6b065d2c6acd0d8e5eda2f930a1))
* **v2:** Cursor's plan approval and mode switch mean action required ([8c16da8](https://github.com/bluegardenproject/tracks/commit/8c16da810e89e99bcb34e3977db33f8bd11e1442))
* **v2:** Cursor's questions are told by their count, not their title ([b74f333](https://github.com/bluegardenproject/tracks/commit/b74f333cf008b6d735043282118b02e762cbe895))
* **v2:** daemon sends notices ([a2e0e3d](https://github.com/bluegardenproject/tracks/commit/a2e0e3d2a0193ee1bb6a1a357f26db0dbfff76cf))
* **v2:** default agent and model per track type in settings ([ae09173](https://github.com/bluegardenproject/tracks/commit/ae091732a0ab099c6802c3f6059ced47990e0863))
* **v2:** derail a track through the daemon ([0ac1ae2](https://github.com/bluegardenproject/tracks/commit/0ac1ae2e02151a138e1fb8c5e8c74c17da9fadee))
* **v2:** Derail in Station ([cb69a5a](https://github.com/bluegardenproject/tracks/commit/cb69a5a32dc87669d667c76688ea47083b03e3dc))
* **v2:** Derail is built, chunk 4 is done ([e670eef](https://github.com/bluegardenproject/tracks/commit/e670eef07472d71f2af9db65c5291aa0f52f743e))
* **v2:** document creating tracks ([d97a4f3](https://github.com/bluegardenproject/tracks/commit/d97a4f3cb12037aaa75870c96dbc916b7a809a6f))
* **v2:** document Quick Access and the form in the plans ([4acec29](https://github.com/bluegardenproject/tracks/commit/4acec29a544217314a979a780f3e0981084b1064))
* **v2:** document resuming and cleaning tracks ([e8845e4](https://github.com/bluegardenproject/tracks/commit/e8845e46d68cae0b040d401adb47a00d796ca112))
* **v2:** document the form's Runs on field ([33c5649](https://github.com/bluegardenproject/tracks/commit/33c5649b2314e86c3d2f4952b0666d1821991959))
* **v2:** document the Repositories tab and storage ([ba4f02a](https://github.com/bluegardenproject/tracks/commit/ba4f02adcebbcc8950849c7d1f79911c8583138b))
* **v2:** document the Settings tab ([51b8af2](https://github.com/bluegardenproject/tracks/commit/51b8af29f38bc3c644a9249848b142d3da6f1026))
* **v2:** document the Station tab ([55eb6e2](https://github.com/bluegardenproject/tracks/commit/55eb6e257fc29ba64a243c16dfb1112fbce350e2))
* **v2:** document the Track section, overlay tokens and repo select list ([0a141f8](https://github.com/bluegardenproject/tracks/commit/0a141f8be62188d3fc53f23853909c33ad3e2d83))
* **v2:** draft and discard-draft calls ([eeb7df8](https://github.com/bluegardenproject/tracks/commit/eeb7df848025a2fd0cac7914a65077d1ab66ab2c))
* **v2:** draft status and store ([a9f17f2](https://github.com/bluegardenproject/tracks/commit/a9f17f22cef92beda4e600946d3eaa3e7b403a68))
* **v2:** drafts are built ([720eeec](https://github.com/bluegardenproject/tracks/commit/720eeecd29c76133e588caab2697479aed663b84))
* **v2:** drafts in Station ([bd7d816](https://github.com/bluegardenproject/tracks/commit/bd7d81631eaaef3f931ff3e422ca1741733e6e70))
* **v2:** drop Clean; Archive asks what would be lost ([ed93ea1](https://github.com/bluegardenproject/tracks/commit/ed93ea1b896d02ca8fa8cf88161ab455546074d1))
* **v2:** drop Make default until track types get their own ([c3d49b4](https://github.com/bluegardenproject/tracks/commit/c3d49b4b61c5fb7bfdc74a9faae78ec4deb626d2))
* **v2:** failed creations kept as drafts ([6a48e61](https://github.com/bluegardenproject/tracks/commit/6a48e61a0c556c274fb40d9c34bdee802be3f28c))
* **v2:** filter and unarchive methods, station list call ([2dcce34](https://github.com/bluegardenproject/tracks/commit/2dcce340cdbc442d15d723a003de3cc1ce5d44b0))
* **v2:** filter the picker as you type ([afde2a4](https://github.com/bluegardenproject/tracks/commit/afde2a4bf78b3de25cd96f7c01254884abf1cdd7))
* **v2:** filtered line, clear filter and unarchive in Station ([f450513](https://github.com/bluegardenproject/tracks/commit/f450513da0ea9704667946c621cc590588dfe087))
* **v2:** find the agent CLIs, their models and MCP servers ([c5c485f](https://github.com/bluegardenproject/tracks/commit/c5c485fed607a00ecc8e66e276931c215971fd2d))
* **v2:** footer refreshes every 15 seconds ([b2261d8](https://github.com/bluegardenproject/tracks/commit/b2261d88a97f91fcf9f59676f0529fd80d23b03e))
* **v2:** give overlays their own tokens ([20b9415](https://github.com/bluegardenproject/tracks/commit/20b941536c9291692659588e71f58f08d67f3e89))
* **v2:** install the Cursor rule once Cursor is added ([95e9446](https://github.com/bluegardenproject/tracks/commit/95e9446c575102745a8848967ea22a0efbdb9b49))
* **v2:** interrupted and reopen calls ([d78cfce](https://github.com/bluegardenproject/tracks/commit/d78cfce3bc0c48be281f89c03a5d982b7b4510ad))
* **v2:** keep a work track's renamed branch when cleaning it ([dc7ccb7](https://github.com/bluegardenproject/tracks/commit/dc7ccb7e3114dbd5af5501484d3fe1d250533c84))
* **v2:** keep the creator's scroll on the first click ([1fc90be](https://github.com/bluegardenproject/tracks/commit/1fc90be1089d0ab9fc458569763e990a1e4f7846))
* **v2:** keep the engines in settings.yaml ([a904c62](https://github.com/bluegardenproject/tracks/commit/a904c62c6668122cd125ae2e67f913d1cf69c703))
* **v2:** keep v1's agent prompts ([380d430](https://github.com/bluegardenproject/tracks/commit/380d430c0e98f66e4084b2f4c76bcf509ecb65ce))
* **v2:** list the tmux prefix keys in one place ([171f519](https://github.com/bluegardenproject/tracks/commit/171f519ff6009db5b18d985e26952a1c09a40d70))
* **v2:** list track windows with their kind, repo and directory ([817e607](https://github.com/bluegardenproject/tracks/commit/817e607c15f41aa8248cfb98e8cf46215bdf8748))
* **v2:** list tracks from the daemon and pick the default engine ([25a8061](https://github.com/bluegardenproject/tracks/commit/25a806181e53fc953d83f527c8886aa6be4bd9f4))
* **v2:** make a track's worktrees ([8483164](https://github.com/bluegardenproject/tracks/commit/84831640dea08b7d3976e1d5a59f634e58a784f5))
* **v2:** map the agents' hooks to track events, and write their per-track files ([5b2d1d3](https://github.com/bluegardenproject/tracks/commit/5b2d1d396aea1eedc23c4f4be240f0d2bdd3462a))
* **v2:** mark a respawned window only once its agent restarted ([4b23334](https://github.com/bluegardenproject/tracks/commit/4b233343e91bd0143d6eb8177001327d6aa28a5e))
* **v2:** mark a track that needs you in the footer ([17ff69b](https://github.com/bluegardenproject/tracks/commit/17ff69b3875fa9bfaa1fd89d951c3497d0dd5153))
* **v2:** New track form starts a draft again ([11c6cc3](https://github.com/bluegardenproject/tracks/commit/11c6cc35c8f7d21dbf60588634791da94b994d13))
* **v2:** new tracks run on their type's agent and model ([dbcb91b](https://github.com/bluegardenproject/tracks/commit/dbcb91b638b73c57622f06fa4003d0a185212933))
* **v2:** no Proxy tab until the redesign ([fe1197a](https://github.com/bluegardenproject/tracks/commit/fe1197a66c7697f1653a239c60d2c959c6d1518c))
* **v2:** no Resume after Clean, and ask before re-creating a missing worktree ([33062b6](https://github.com/bluegardenproject/tracks/commit/33062b6be1b318198d9cb37012b98488f86b1aed))
* **v2:** note how the pane check tells a dialog ([387a243](https://github.com/bluegardenproject/tracks/commit/387a243dccce5fd10e30614724d4dc8422eb17bd))
* **v2:** notices for status and PR changes ([37e6c64](https://github.com/bluegardenproject/tracks/commit/37e6c6465d07b8fd150036e821954121d2f4b612))
* **v2:** notices that report something done go after 5 seconds, with a ✕ ([70fe867](https://github.com/bluegardenproject/tracks/commit/70fe867973d051106964f34874f80f3fd43be031))
* **v2:** notification settings ([2bb0740](https://github.com/bluegardenproject/tracks/commit/2bb0740c99a96c576cc0b4d43b73040390cbb499))
* **v2:** notification toggles in Settings → General ([4e3cac2](https://github.com/bluegardenproject/tracks/commit/4e3cac2d8797573f4f7106f2ba656b718f34b26c))
* **v2:** notifications are built ([62486d8](https://github.com/bluegardenproject/tracks/commit/62486d82f71e4b373a297a4767c22b11badb2b16))
* **v2:** notifier for macOS and the bell ([c4d3ca8](https://github.com/bluegardenproject/tracks/commit/c4d3ca8c18def37297fac12ce902f068d5ecc7c2))
* **v2:** offer Add new Track on an empty Station ([d1fee13](https://github.com/bluegardenproject/tracks/commit/d1fee135911e3fff5ecb02b6e9ce5af945303570))
* **v2:** open popups on a tmux client ([a145f99](https://github.com/bluegardenproject/tracks/commit/a145f996c431bb2e63bcbe904d4c1dfecd7ace39))
* **v2:** open Quick Access on Ctrl+b q ([b1bc63b](https://github.com/bluegardenproject/tracks/commit/b1bc63bda3017761543a40ae665ea6bdfbd8e59d))
* **v2:** pick the agent and model in the New track form ([5cc18c0](https://github.com/bluegardenproject/tracks/commit/5cc18c0eb56e6cb59300a985b3e104e5fcbab040))
* **v2:** pick the form's repos from a select list ([857a69b](https://github.com/bluegardenproject/tracks/commit/857a69b06eea61454333d1e23e3c39cefa0695d1))
* **v2:** plan 09 is built ([c76e5dd](https://github.com/bluegardenproject/tracks/commit/c76e5ddbeb30e8f6c173fb00ca68e2400fb03700))
* **v2:** plan 10 is built ([3c547d7](https://github.com/bluegardenproject/tracks/commit/3c547d7f18e7211d7abb75d36af9885cb8bd3ef0))
* **v2:** plan 11 is built ([fa64c80](https://github.com/bluegardenproject/tracks/commit/fa64c80ed6ff6993e906985e35b2cdd25bfb0b94))
* **v2:** plan 13, Archive replaces Clean ([70e17ee](https://github.com/bluegardenproject/tracks/commit/70e17eeaa29a52ad441af03054362a8c8f344c3e))
* **v2:** plan 14 is built ([0d27d3a](https://github.com/bluegardenproject/tracks/commit/0d27d3a02857fe6d9291faf6a4b535843984e3be))
* **v2:** plan 15 is built ([c93553a](https://github.com/bluegardenproject/tracks/commit/c93553a0f6401e725fd2eea5dc6e57f15cae1665))
* **v2:** plan archive and filters ([d4efd25](https://github.com/bluegardenproject/tracks/commit/d4efd255992b67e7608f0e57359ce8be46b8b59d))
* **v2:** plan change stream and derail ([dafb00d](https://github.com/bluegardenproject/tracks/commit/dafb00df61c5e0475d2b0a203492a1e093f4422b))
* **v2:** plan closing Tracks and reopening its tracks ([5823bcf](https://github.com/bluegardenproject/tracks/commit/5823bcf35c16454805ff3c0e252ee26d38bf04e6))
* **v2:** plan creating tracks ([a341b9f](https://github.com/bluegardenproject/tracks/commit/a341b9fce91789e40567a70325ef44ca4e1d152c))
* **v2:** plan default agents and models per track type ([9f0ac21](https://github.com/bluegardenproject/tracks/commit/9f0ac213f8770e22e3772e85ab7ae81eb7dac221))
* **v2:** plan drafts ([47b0c49](https://github.com/bluegardenproject/tracks/commit/47b0c49760dc0ab2b45a1d6655b042164158844f))
* **v2:** plan notifications ([57327c8](https://github.com/bluegardenproject/tracks/commit/57327c8a025ffe74c519e0745dc1fb7508e83ef5))
* **v2:** plan Quick Access and the New track form ([3fa8c5c](https://github.com/bluegardenproject/tracks/commit/3fa8c5c3ea96d3c58ee2c2f4424215abe69b87d3))
* **v2:** plan resuming and cleaning tracks ([2d331a8](https://github.com/bluegardenproject/tracks/commit/2d331a89d3ab1f790a96681416cccfb30e93f4d2))
* **v2:** plan supervision ([3e52fae](https://github.com/bluegardenproject/tracks/commit/3e52fae3b6ee457b44dc0a67ed278e62fc788dff))
* **v2:** plan the Engines tab ([1deae60](https://github.com/bluegardenproject/tracks/commit/1deae60b59ba369f6429416f8c59cb9d443946e7))
* **v2:** plan the Homebrew install ([566deb2](https://github.com/bluegardenproject/tracks/commit/566deb22173aef976749afb16f6dbf36719b2959))
* **v2:** plan the tracks commands ([d2ced26](https://github.com/bluegardenproject/tracks/commit/d2ced26196e1b2562fa633427a09ff392a840563))
* **v2:** plan track status ([6acb003](https://github.com/bluegardenproject/tracks/commit/6acb00346de17bd4a5d98cafbd4a61c64d29620a))
* **v2:** poll GitHub for the tracks' pull requests every 2 minutes ([866669f](https://github.com/bluegardenproject/tracks/commit/866669f16bee82d55afdaf94a07e4bf6fbb42da6))
* **v2:** promote an Ask or Plan track to a Work track ([e07c6aa](https://github.com/bluegardenproject/tracks/commit/e07c6aaf5e03b24f27f6eb5092a346fe52cfd0ee))
* **v2:** promote from Station ([1a8e87a](https://github.com/bluegardenproject/tracks/commit/1a8e87aea7b3434a2bbef7bf3b3c3cffc8980851))
* **v2:** prompts leave out dev servers until the proxy redesign ([94953fe](https://github.com/bluegardenproject/tracks/commit/94953fe97b933b58a904648d0aa8cdea2ba08e34))
* **v2:** questions asked in plain text are a follow-up ([44b5962](https://github.com/bluegardenproject/tracks/commit/44b59629d9e244b2168a925a1297647f0b3c3174))
* **v2:** record ended tracks' cleaning and reopening ([f416ac7](https://github.com/bluegardenproject/tracks/commit/f416ac7e2b63f662b5736cf28addb774e3977ca0))
* **v2:** record the agents that exit ([e1a88b8](https://github.com/bluegardenproject/tracks/commit/e1a88b84e992f1ec71bf011cdf8ccdbd1fef7c8c))
* **v2:** record the pull requests the agents' hooks report ([3bd4b66](https://github.com/bluegardenproject/tracks/commit/3bd4b66987537ebb3d034326ceff9127a262a51b))
* **v2:** reflow the status comment ([62c4b13](https://github.com/bluegardenproject/tracks/commit/62c4b1330016534cff89d3aad509998dd323ef16))
* **v2:** remove the playground ([5db65b2](https://github.com/bluegardenproject/tracks/commit/5db65b2e026432eb5e828ae07a6497e798d3e670))
* **v2:** respawn a track window's agent in place ([ac149bc](https://github.com/bluegardenproject/tracks/commit/ac149bc29601eea91e053d7242c8e8887cc1f041))
* **v2:** restart a track's agent in its pane ([6fcf6e0](https://github.com/bluegardenproject/tracks/commit/6fcf6e0e1a4afb5f3f616d05ebb39b38a0e63c8f))
* **v2:** restart from Station ([32fb2c9](https://github.com/bluegardenproject/tracks/commit/32fb2c9f99bd5b06424880418f98028a50d8d35c))
* **v2:** resume and clean ended tracks ([84f32d0](https://github.com/bluegardenproject/tracks/commit/84f32d0639db5fdcdef428b7c3745e6e168f9745))
* **v2:** resume and clean ended tracks in Station ([188577a](https://github.com/bluegardenproject/tracks/commit/188577ab26d9cd2be00677abd01cfc6723c7ef31))
* **v2:** resume and clean methods in the daemon ([908d017](https://github.com/bluegardenproject/tracks/commit/908d0170754247a94466834d20578f5b746fda01))
* **v2:** resume command lines for Claude and Cursor ([f09bab6](https://github.com/bluegardenproject/tracks/commit/f09bab611388a8013c4720c7fc09d09d8f899849))
* **v2:** Resume re-creates a deleted branch from origin or the base ([fd8b277](https://github.com/bluegardenproject/tracks/commit/fd8b27726d15a49cac9e5fc454dd0bda1500ed89))
* **v2:** save a promoted track, and read a Claude session's last reply ([4613202](https://github.com/bluegardenproject/tracks/commit/4613202ae2f5a00a57a26d8d7f8bcf3fb2fb2130))
* **v2:** save the agent's exit code in its window ([60d862b](https://github.com/bluegardenproject/tracks/commit/60d862bcdd2d76cc8ad548728b1c184ce301d688))
* **v2:** Select engine sits below Name ([b6e885a](https://github.com/bluegardenproject/tracks/commit/b6e885acce7f3f618077d53ac770535560ca1503))
* **v2:** Settings → Tracks sets each track type's agent and model ([a7233aa](https://github.com/bluegardenproject/tracks/commit/a7233aac754fb749d26bba2657cc7fe35edb7338))
* **v2:** Settings frames start with a blank line, engine frames don't light up ([042b639](https://github.com/bluegardenproject/tracks/commit/042b6395e3d4f69bd37fa236b3d5d5a6b8db4038))
* **v2:** share the table and text input between screens ([93ea96b](https://github.com/bluegardenproject/tracks/commit/93ea96bb43f4f93070c66e8a9694ec3358eb99e1))
* **v2:** show each track's status in Station, in its colour ([571926a](https://github.com/bluegardenproject/tracks/commit/571926aeb457c4e0f3f0686ef7595710232428a8))
* **v2:** show statuses as badges ([4fd54e8](https://github.com/bluegardenproject/tracks/commit/4fd54e87aad6c9bbd1bcc1b32ba395a5bf4e992e))
* **v2:** show the PR status in Station and the details ([83df881](https://github.com/bluegardenproject/tracks/commit/83df881d0d8816f05c1b182d5131142717058d20))
* **v2:** show the track list, details and Fast Track placeholder on Station ([82acf19](https://github.com/bluegardenproject/tracks/commit/82acf1946a6dfa7694494a57823aa5d8387400c3))
* **v2:** show when a track was created in its details ([1b7ff2a](https://github.com/bluegardenproject/tracks/commit/1b7ff2acc6d624a2b87cfe074923184de725972b))
* **v2:** sort theme files by file name and fix creator hover ([01cdee7](https://github.com/bluegardenproject/tracks/commit/01cdee7beae24f89d95b6158caa33c7a53534298))
* **v2:** start each track's agent with its hooks ([3ed8bda](https://github.com/bluegardenproject/tracks/commit/3ed8bda75af94bd0d59804c31392eb0fca7a3284))
* **v2:** station filter stored, and the filtered tracks query ([0413bd5](https://github.com/bluegardenproject/tracks/commit/0413bd5549254ba9059cf0218664369963f045e3))
* **v2:** Station follows the change stream ([cb4371f](https://github.com/bluegardenproject/tracks/commit/cb4371f67d5aa330a58da799b008a604ca097dba))
* **v2:** station list under the stored filter ([014de15](https://github.com/bluegardenproject/tracks/commit/014de154cebae162c95b88584ace4088a868966d))
* **v2:** Station lists tracks in the order they were created ([2b45f56](https://github.com/bluegardenproject/tracks/commit/2b45f56d411d6bf213ea1538071ffa016780f0dd))
* **v2:** Station shows the name typed, and the slug in the details ([e9e0b49](https://github.com/bluegardenproject/tracks/commit/e9e0b49d211fe9dd5cd9efdbf3edc0efbb27bfa7))
* **v2:** Station's cost column, read from Claude's transcripts ([7ba913d](https://github.com/bluegardenproject/tracks/commit/7ba913d8b74a823bf9d5de21d5497e2907e83540))
* **v2:** Station's model column, the model picked at creation ([824188a](https://github.com/bluegardenproject/tracks/commit/824188aeefafdc68424aab0b2fe6c101e5731d60))
* **v2:** store the tracks' pull requests ([f242c06](https://github.com/bluegardenproject/tracks/commit/f242c062e437e51b41f5f198fc41c8876b5250eb))
* **v2:** store: delete a track ([852bf68](https://github.com/bluegardenproject/tracks/commit/852bf689540f63524b4d6f3dab2c9286477fe1db))
* **v2:** stream track changes from the daemon ([123e90f](https://github.com/bluegardenproject/tracks/commit/123e90fec8e6a0d3cce4c27203a73e838ee63f97))
* **v2:** tell Cursor's dialogs from its pane ([cf89b59](https://github.com/bluegardenproject/tracks/commit/cf89b59c956a41c8c9f1a77fa5f5b8df22349168))
* **v2:** tell when tracks change ([7839f80](https://github.com/bluegardenproject/tracks/commit/7839f80909a1057eaf3e3aea1315671c4d3a7c17))
* **v2:** the change stream is built ([9bb13e5](https://github.com/bluegardenproject/tracks/commit/9bb13e5f152557709f33cc16aab4aae746b17674))
* **v2:** the daemon exits when the tmux server restarts ([0ef892f](https://github.com/bluegardenproject/tracks/commit/0ef892f13d05b6c53dcd584efef26318f5b9696c))
* **v2:** the daemon interrupts the tracks left without a window ([6653441](https://github.com/bluegardenproject/tracks/commit/665344133c7f5367dbd860f1c331cab796855ffa))
* **v2:** the default theme's overlay and focus colours ([1ae37a3](https://github.com/bluegardenproject/tracks/commit/1ae37a3e0de41be9706e639ba22a0147c3b7cee8))
* **v2:** the details drop the Open PR button ([ec7f001](https://github.com/bluegardenproject/tracks/commit/ec7f0011b29f784cfb92340186e9cf65fed01bed))
* **v2:** the error and agent exited statuses ([dd8f927](https://github.com/bluegardenproject/tracks/commit/dd8f927d741a09adece24149a64fdf4f24f69527))
* **v2:** the filter popup leaves out closed, which Archived only picks ([82db5ad](https://github.com/bluegardenproject/tracks/commit/82db5adcc330159f90f19aca03fdef15fe4641d7))
* **v2:** the folder trust prompt is a follow-up ([ac5a65f](https://github.com/bluegardenproject/tracks/commit/ac5a65fb66a38e669b86e5c3f804242bb1ad417f))
* **v2:** the New track form says what each type runs on ([9933bb1](https://github.com/bluegardenproject/tracks/commit/9933bb13c79601d77e81e9f71f21e9eb2fd0aa9e))
* **v2:** the v2.0.0 scope, proxy after the release ([632e5f3](https://github.com/bluegardenproject/tracks/commit/632e5f391b3453210af0e56305477c1c77ec6fa0))
* **v2:** the version shows only in About ([98f7b1e](https://github.com/bluegardenproject/tracks/commit/98f7b1e33a4bc5c8c1b797a8385cf136dd1c1549))
* **v2:** track filter and its matching ([1659d5b](https://github.com/bluegardenproject/tracks/commit/1659d5be4b98b4df8c2ac519ae09b8e5f1e0990f))
* **v2:** track status from one state, changed only by reported events ([02c8ec4](https://github.com/bluegardenproject/tracks/commit/02c8ec4cf8098fde8eabd549e7909fe33faa7faf))
* **v2:** tracks add-repo and the add-repo skill ([a27d3fb](https://github.com/bluegardenproject/tracks/commit/a27d3fbc054ae0d6088f1395052d754a75721d78))
* **v2:** tracks filter in Quick Access ([ee5cc88](https://github.com/bluegardenproject/tracks/commit/ee5cc88c6e88d2d0a3d9a3e78e101789e301def7))
* **v2:** tracks filter popup ([fc5c408](https://github.com/bluegardenproject/tracks/commit/fc5c408d5ad6b9891a938bb8324c4c490318f174))
* **v2:** tracks history group in Settings → Tracks ([96980f9](https://github.com/bluegardenproject/tracks/commit/96980f9d9a9da611c5c83e7b113dd1a766b8a5b6))
* **v2:** tracks history settings ([2a4ffec](https://github.com/bluegardenproject/tracks/commit/2a4ffeccbfc2f7395639ee98f89d5ef673a2dff1))
* **v2:** tracks interrupted when Tracks closes ([1c3b916](https://github.com/bluegardenproject/tracks/commit/1c3b91659ea96436b75c1e3216b82dcbdfc926bd))
* **v2:** tracks promote ([154f47d](https://github.com/bluegardenproject/tracks/commit/154f47dc6c4689d5ab73bba9d6e3e25d42e7468d))
* **v2:** tracks restart ([97632fc](https://github.com/bluegardenproject/tracks/commit/97632fc37fdfa37840d46413604971a7b58115ab))
* **v2:** tracks review runs the reviewer as a second Cursor agent ([6b55e12](https://github.com/bluegardenproject/tracks/commit/6b55e1226e32862b5c1398a8a34b7e041470476c))
* **v2:** tracks terminal opens a terminal in the track's window ([d88f597](https://github.com/bluegardenproject/tracks/commit/d88f597b6afa1853056483d476fb24694d76e6f9))
* **v2:** workspace: what derailing loses, and derailing ([2fb3071](https://github.com/bluegardenproject/tracks/commit/2fb3071f3d0d83d53b974d98a8251612f924959c))

## [1.3.0](https://github.com/bluegardenproject/tracks/compare/v1.2.0...v1.3.0) (2026-09-25)


### Features

* **tui:** share one palette and form theme across screens ([38909e0](https://github.com/bluegardenproject/tracks/commit/38909e0b8fd6d776de9353f5f6248fcf20d902c1))


### Bug Fixes

* **bootstrap:** don't restart a daemon started from another binary ([a9ebf01](https://github.com/bluegardenproject/tracks/commit/a9ebf016592cf98ec0431f280b0a6fb48abcc451))


### Documentation

* add Tracks v2 masterplan and first feature plans ([1dd0515](https://github.com/bluegardenproject/tracks/commit/1dd0515a1fff03c5a723527f7fa86d4879ae3f7f))


### Miscellaneous

* **deps:** bump bubbles to v1.0.0 and bubbletea to v1.3.10 ([2d16cbc](https://github.com/bluegardenproject/tracks/commit/2d16cbc48285e2a13591783a6dd7b2b88c831a61))
* **v2:** add AGENTS.md and v2 paths ([850dfea](https://github.com/bluegardenproject/tracks/commit/850dfeacdfef6825a5da409e8d3b19b2de5cf30f))
* **v2:** add design tokens and a first Tracks window ([0f6b39b](https://github.com/bluegardenproject/tracks/commit/0f6b39b9250183ad4701b7f6af40ebaf49ae8e34))
* **v2:** demo playground with fake tracks ([5af802f](https://github.com/bluegardenproject/tracks/commit/5af802f43935e2587e6d5a646401078cffff321c))
* **v2:** four-row footer with track navigation and system info ([de890cc](https://github.com/bluegardenproject/tracks/commit/de890cc6bf2ec9fc9177487dc7a9b674d3067805))
* **v2:** run v2 on its own tmux server ([61c3a38](https://github.com/bluegardenproject/tracks/commit/61c3a3844b7724a410a37625522860de3071a60c))
* **v2:** theme creator in the Tracks window ([ca8cb90](https://github.com/bluegardenproject/tracks/commit/ca8cb906e42e706dd2d3b84b529192201118c763))
* **v2:** Tracks keys behind the tmux prefix ([a812788](https://github.com/bluegardenproject/tracks/commit/a812788e50da2dfbaf419a7e41ec2f18b660a035))
* **v2:** trackwin builds track windows ([c199619](https://github.com/bluegardenproject/tracks/commit/c199619ab568ae98d778832991d0982a8c9675a9))
* **v2:** update plans for the footer and theme creator ([91ef18c](https://github.com/bluegardenproject/tracks/commit/91ef18c659079e01344d5ab7fbb220b3947510cf))

## [1.2.0](https://github.com/bluegardenproject/tracks/compare/v1.1.1...v1.2.0) (2026-09-22)


### Features

* add worktree terminal panes ([12eae54](https://github.com/bluegardenproject/tracks/commit/12eae5419f4f3bba3ac6b7cf4113f584fcef1e08))


### Bug Fixes

* **install:** refuse a download SHA256SUMS can't vouch for ([d651273](https://github.com/bluegardenproject/tracks/commit/d65127344cfeaa2d9d0a96a3563013defbd51ac0))
* use portable tmux split sizing ([4bc8577](https://github.com/bluegardenproject/tracks/commit/4bc857740609b7182e2dfba8f2a4e0d4d29c454d))

## [1.1.1](https://github.com/bluegardenproject/tracks/compare/v1.1.0...v1.1.1) (2026-09-07)


### Bug Fixes

* **daemon:** only adopt GitHub URLs from the PR marker ([37bc7f1](https://github.com/bluegardenproject/tracks/commit/37bc7f12f01312013ca0494acef12d35bc574f69))
* **dashboard:** strip control characters from externally-supplied text ([d2e5b20](https://github.com/bluegardenproject/tracks/commit/d2e5b201dcbd211945f717fb633d7f25997089b9))
* **notify:** escape backslashes before quotes in AppleScript strings ([36d5980](https://github.com/bluegardenproject/tracks/commit/36d59801d63dbf330a270bf3e2e7db6408bf01fe))
* **update:** finish the de-branding pass and the verify story ([edd40b9](https://github.com/bluegardenproject/tracks/commit/edd40b92bf3fe31115e295526a9b918991588208))
* **update:** verify a release download before running it ([77668c1](https://github.com/bluegardenproject/tracks/commit/77668c1ba115bd21c6198e7a2f4aad3135b1018a))


### Miscellaneous

* drop project-specific references from docs and fixtures ([53b4e13](https://github.com/bluegardenproject/tracks/commit/53b4e1353a5933ed1b6069006f0029191cb100e5))

## [1.1.0](https://github.com/bluegardenproject/tracks/compare/v1.0.1...v1.1.0) (2026-09-02)


### Features

* **cursor:** don't cost a Cursor track against Anthropic rates ([3a69492](https://github.com/bluegardenproject/tracks/commit/3a6949228722c7c58395f67128159a1f3325cfb9))
* **cursor:** install the tracks rule into ~/.cursor/rules ([ef1a6ce](https://github.com/bluegardenproject/tracks/commit/ef1a6cee9a9f41d1942b4541309982c30e0b601e))
* **cursor:** launch Cursor Agent as a track's provider ([ed272f6](https://github.com/bluegardenproject/tracks/commit/ed272f60f89efd0d3551a8faee91367b673b24fe))
* **cursor:** review with a second agent, not with itself ([f1f1bea](https://github.com/bluegardenproject/tracks/commit/f1f1bead04ea5887a8dc4f078ba9726206628572))
* **tracks:** carry a provider on every track ([b2ccf2c](https://github.com/bluegardenproject/tracks/commit/b2ccf2ca85b431f8e4eda56fbca3cc26e558cb70))
* **tracks:** launch the provider the track was created with ([f3a6ecf](https://github.com/bluegardenproject/tracks/commit/f3a6ecfe66fdbe87ba3ea67c51028b73f2ca0327))
* **tracks:** pick a provider when creating a track ([b2e3955](https://github.com/bluegardenproject/tracks/commit/b2e395562292e756f6c92f57499220fb1bdee750))
* **tracks:** reopen every track you had open, not just the running ones ([4940eaa](https://github.com/bluegardenproject/tracks/commit/4940eaae77b47281ed7bf495de1fc27c289e7e6f))


### Bug Fixes

* **cursor:** rune-safe truncation, and drop a constant nothing reads ([936b1a3](https://github.com/bluegardenproject/tracks/commit/936b1a369638263da343d8844760e40ef01c92a9))
* **daemon:** never overwrite a home-directory file tracks doesn't own ([9ab3d20](https://github.com/bluegardenproject/tracks/commit/9ab3d209c6572e9532cea102bfa888e7496eda33))
* **tracks:** diff the changed-file list from the merge-base ([fbbf16f](https://github.com/bluegardenproject/tracks/commit/fbbf16fbad9e3922713709e8922722e480084a67))
* **tracks:** keep a PR-open track reachable across a restart ([8221e4e](https://github.com/bluegardenproject/tracks/commit/8221e4e3cb7d077be2fe08572d9672fb404b0389))
* **tracks:** say when the detail panel couldn't read a repo ([62c06bf](https://github.com/bluegardenproject/tracks/commit/62c06bf5025ef7b4da6b1b6b15fb62a5d543227b))


### Performance Improvements

* **tracks:** rate-limit the git polling behind the dashboard ([94259fd](https://github.com/bluegardenproject/tracks/commit/94259fdb6c0f44a09f82a7f3d055aa210d28bbbd))


### Code Refactoring

* **agent:** share the pane scaffolding between providers ([6a3bdcd](https://github.com/bluegardenproject/tracks/commit/6a3bdcdd2ea11a6ae4e2e129715e2417a2ccd3eb))
* **shellx:** one shell-quoting implementation, two named behaviours ([d9867cb](https://github.com/bluegardenproject/tracks/commit/d9867cbd660ad3a666f36124089da76c1a0f025b))
* **shellx:** quote globs, and stop the test passing by accident ([73ed28f](https://github.com/bluegardenproject/tracks/commit/73ed28fce09fb6fe4c9bdf2942a31056e134af3b))
* **tracks:** clean up the diffstat leftovers ([621e196](https://github.com/bluegardenproject/tracks/commit/621e196ef106f8b9affa315c78f9d62c3d2c73ee))
* **tracks:** drop the per-tick diffstat ([d770f13](https://github.com/bluegardenproject/tracks/commit/d770f138e807973cd837aa4770a429e074bfe056))


### Documentation

* **roadmap:** the shellQuote half of "shared helpers" is done ([5f54d1e](https://github.com/bluegardenproject/tracks/commit/5f54d1e672b604085cc2e7fe7af27b0cb799fb9b))

## [1.0.1](https://github.com/bluegardenproject/tracks/compare/v1.0.0...v1.0.1) (2026-08-27)


### Documentation

* **design:** Cursor CLI integration research and design ([89a1e9d](https://github.com/bluegardenproject/tracks/commit/89a1e9de5eb2d7771d2dff977c073c500d54af80))

## [1.0.0](https://github.com/bluegardenproject/tracks/compare/v0.7.0...v1.0.0) (2026-08-27)


### ⚠ BREAKING CHANGES

* **state:** state.json is written as schema_version 5. An older tracks binary refuses to load it ("schema_version 5 newer than supported") and will not start against a state file this version has written. Downgrading means restoring a backup of state.json.

### Features

* **dashboard:** drop the CHANGES column from the track table ([a90c21c](https://github.com/bluegardenproject/tracks/commit/a90c21c2583ca084ce6f8b05077da08a5665265c))
* **dashboard:** report a track's sub-agent model alongside its own ([d25e43c](https://github.com/bluegardenproject/tracks/commit/d25e43c1b1278b2a35fec08d63b0eaf25ee979ea))
* **dashboard:** show each track's model, and size the table to the terminal ([2919eb2](https://github.com/bluegardenproject/tracks/commit/2919eb296508df15634c893fe4b51f0f3000e9a3))
* **settings:** add a Models section ([8ec3ba0](https://github.com/bluegardenproject/tracks/commit/8ec3ba0c926f96cc7d89d542b8a174114190ccd9))
* **tracks:** choose a model when creating a track ([522ee3c](https://github.com/bluegardenproject/tracks/commit/522ee3c68ab330e04c745621e9b20fbea0397646))
* **tracks:** name tmux tabs after the track, not the track id ([115f6a1](https://github.com/bluegardenproject/tracks/commit/115f6a1f989ab9165a3625c5fe9e8d832ebf1252))


### Bug Fixes

* **usage:** price each model version, not each family ([c4207ad](https://github.com/bluegardenproject/tracks/commit/c4207ad3d9014c4df3716ad927837e63c563fe2f))


### Code Refactoring

* **state:** move review/doc fields into sub-structs, drop LogPath ([f577705](https://github.com/bluegardenproject/tracks/commit/f577705196b8b93f27f942fdc2d864e4fdbb602e))
* **state:** name the derived model ObservedModel ([270d079](https://github.com/bluegardenproject/tracks/commit/270d07900dd9521fab062dd066ffe7820ad35938))


### Documentation

* **roadmap:** record the open 1.0 review backlog ([bc9a2af](https://github.com/bluegardenproject/tracks/commit/bc9a2af2e448c8f25d80c244e733e00dca2850d2))
* **roadmap:** record the proxy review findings ([6fa324d](https://github.com/bluegardenproject/tracks/commit/6fa324dedffe7bf680b5d1b4a7dd15abe99738ba))

## [0.7.0](https://github.com/bluegardenproject/tracks/compare/v0.6.0...v0.7.0) (2026-08-18)


### Features

* **proxy:** user-defined stable ports, decoupled from service config ([c5a8fdb](https://github.com/bluegardenproject/tracks/commit/c5a8fdb5d848622cf70a5296d24384eeb9cc1d55))
* **review:** sharpen the doc reviewer's opinions and findings ([f27d0d8](https://github.com/bluegardenproject/tracks/commit/f27d0d87cb046b774d88b080b0ea9edcac3428b9))

## [0.6.0](https://github.com/bluegardenproject/tracks/compare/v0.5.0...v0.6.0) (2026-08-14)


### Features

* **daemon:** write the daemon log to a file ([5be2459](https://github.com/bluegardenproject/tracks/commit/5be2459b097d2e84e573d08aed10a44c98b0b224))
* **menu:** check for updates and self-install a newer release ([a2c246d](https://github.com/bluegardenproject/tracks/commit/a2c246d495d710c3cc67877aa2bcee3e28930fa0))
* **services:** make the ready probe and post_start hooks real ([64fe38b](https://github.com/bluegardenproject/tracks/commit/64fe38b83db9f41727e2f6091e0778086fad91ad))


### Bug Fixes

* **daemon:** guard the supervisor's observation state with its own lock ([5032f81](https://github.com/bluegardenproject/tracks/commit/5032f815a6483fb1fb820e0bcdf4a5e5daaaf963))
* **daemon:** log the state writes that used to fail silently ([21602c2](https://github.com/bluegardenproject/tracks/commit/21602c2e092b6f57e97e7b305d179f2b07a863e0))
* **proxy:** bind stable ports to loopback, and follow config reloads ([a842810](https://github.com/bluegardenproject/tracks/commit/a842810974bd99125a86ca84c278acc7839f727f))
* remove the permission-prompt path that nothing fed ([160c5f0](https://github.com/bluegardenproject/tracks/commit/160c5f06c89ff21b789c57eab4226fd97b08f815))
* **update:** count only the tracks the restart actually interrupts ([faf9081](https://github.com/bluegardenproject/tracks/commit/faf9081364c2d5d2b9cdb3cf534382fd1683c514))
* **update:** state the real cost of the next tracks run ([e521a50](https://github.com/bluegardenproject/tracks/commit/e521a50eff0e55f4bae3a447cc9b0a174b8ae0de))


### Code Refactoring

* drop code left dead by earlier rewrites ([bf25d2f](https://github.com/bluegardenproject/tracks/commit/bf25d2fad6f3bfaf49fced21a6a518c05262a974))


### Miscellaneous

* add MIT LICENSE ([cace206](https://github.com/bluegardenproject/tracks/commit/cace206076344fedec9a1d79e4f97d1ded15a4ff))

## [0.5.0](https://github.com/bluegardenproject/tracks/compare/v0.4.1...v0.5.0) (2026-08-07)


### Features

* **review:** candor dial, optional claim check, opinion section ([0d29f66](https://github.com/bluegardenproject/tracks/commit/0d29f6650a84838114bd40d5500c333dbd0ae0f2))
* **state:** per-PR track state with pr open / pr merged statuses ([7f3f332](https://github.com/bluegardenproject/tracks/commit/7f3f332df6a3410e7b5b3b75406224d9d8d13f11))


### Bug Fixes

* **services:** stop the runner tests racing the shell and the kernel ([4156bfe](https://github.com/bluegardenproject/tracks/commit/4156bfe85e6b18194c853420e087b79489918290))

## [0.4.1](https://github.com/bluegardenproject/tracks/compare/v0.4.0...v0.4.1) (2026-08-06)


### Bug Fixes

* **release:** drop the windows build that blocked binary uploads ([69d857b](https://github.com/bluegardenproject/tracks/commit/69d857b41719d6e408ec16c5bdf186f083fbc843))

## [0.4.0](https://github.com/bluegardenproject/tracks/compare/v0.3.1...v0.4.0) (2026-08-05)


### Features

* **claude:** skip pre-push review for docs-only diffs ([adc019d](https://github.com/bluegardenproject/tracks/commit/adc019dae9a60c259e86b94dd840bb1cce9dcaf8))
* **cmd:** reopen the tracks interrupted by the last shutdown ([db6936c](https://github.com/bluegardenproject/tracks/commit/db6936cc6c213eeed4b7baec54f0dffb9851967c))
* **daemon:** record interrupted tracks instead of erroring them ([3a711d6](https://github.com/bluegardenproject/tracks/commit/3a711d68518957596b000c74488c96462cf56c7b))
* **newtrack:** add doc-review track type ([866df94](https://github.com/bluegardenproject/tracks/commit/866df94bbc4f087c37509830113bbf6e310ae194))


### Documentation

* **roadmap:** log the test-spawns-into-live-tmux bug as high prio ([1d0bb67](https://github.com/bluegardenproject/tracks/commit/1d0bb671fe35b957dc8244c6d7d9a853badac103))

## [0.3.1](https://github.com/bluegardenproject/tracks/compare/v0.3.0...v0.3.1) (2026-07-21)


### Miscellaneous

* **main:** release 0.3.0 ([5cabeba](https://github.com/bluegardenproject/tracks/commit/5cabebaf50d614507f7095769d50c7a9e4635943))

## [0.3.0](https://github.com/bluegardenproject/tracks/compare/v0.2.0...v0.3.0) (2026-07-21)


### Features

* **claude:** add response-style and code-comment guidance to task prompt ([3022ceb](https://github.com/bluegardenproject/tracks/commit/3022ceb10d01fe905923360b45ab59db4ab6aa68))
* save a failed track creation as a draft ([793a777](https://github.com/bluegardenproject/tracks/commit/793a7771e7112b9b74c1696fc24dc46f284ff49d))
* **services:** run dev servers in a pane that owns the process ([466e05d](https://github.com/bluegardenproject/tracks/commit/466e05d58f9fc3eda5ad46b52f5ced8a92c2d611))
* **services:** start-all `tracks up` + live Proxy dashboard tab ([459281a](https://github.com/bluegardenproject/tracks/commit/459281aba51d4ddbea8555c9ca275a38b7de2cd1))


### Bug Fixes

* **dashboard:** keep track selection visible and stable ([487f703](https://github.com/bluegardenproject/tracks/commit/487f70376b12cfbc993b83ba8d087799f2fbffbc))
* **draft:** don't let End/Kill destroy a saved draft ([e5aa8de](https://github.com/bluegardenproject/tracks/commit/e5aa8de1aaef5ef5815b32cd29189459b611e2b8))
* never GC a worktree with unsaved work ([d551f80](https://github.com/bluegardenproject/tracks/commit/d551f800ed53e7adf50beefad25de287678920c5))
* **proxy:** bind stable-port proxy lazily so idle daemon frees the port ([3850624](https://github.com/bluegardenproject/tracks/commit/38506240fd9ed810c682b5ccd7be9a28767cb5b6))
* **services:** make the dev-server trigger reliable from inside a track ([b518a3a](https://github.com/bluegardenproject/tracks/commit/b518a3a7e6e22e9ac65502cebf819f31a21c1689))
* **test:** isolate StateDir in daemon server tests ([b3488e7](https://github.com/bluegardenproject/tracks/commit/b3488e7a0b5de95c1524facf991cb2f7b1267366))


### Documentation

* **roadmap:** reconcile with shipped work; record draft-on-failure ([88f2722](https://github.com/bluegardenproject/tracks/commit/88f27228edf25ffbc489c573911139f5aee5a90b))

## [0.2.0](https://github.com/bluegardenproject/tracks/compare/v0.1.0...v0.2.0) (2026-07-11)


### Features

* add install and uninstall scripts ([90df79d](https://github.com/bluegardenproject/tracks/commit/90df79d4814c33b2dec5855ad30b78386400ea64))
* **dashboard:** replace IDLE column with SVC, shrink BRANCH ([5aa0aef](https://github.com/bluegardenproject/tracks/commit/5aa0aef8b3f82ff44f8b5b1efc3c89d73a79ec92))
* resume finished tracks from their Claude session ([ac7ed74](https://github.com/bluegardenproject/tracks/commit/ac7ed74b8698024481df2b4fa0ba7b66fb59eb9f))
* **settings:** add per-repo submenu and service CRUD ([8622d01](https://github.com/bluegardenproject/tracks/commit/8622d014160728182d77fc565a6f850309d3466a))
* **status:** flip to PR as soon as PR URL appears in pane ([ddfe201](https://github.com/bluegardenproject/tracks/commit/ddfe20175b483d373190520f5d985a583f88ad79))


### Bug Fixes

* **dashboard:** make R (resume) keybinding async ([b68bdfd](https://github.com/bluegardenproject/tracks/commit/b68bdfd61dade2a7223a1e74acf8cc989094f496))
* resolve tmux pane, proxy menu, dep timing, and SVC column bugs ([b86548a](https://github.com/bluegardenproject/tracks/commit/b86548ae5441f845c5a5bc38f460431c6e259976))


### Documentation

* document curl install and tick roadmap distribution items ([eff7c80](https://github.com/bluegardenproject/tracks/commit/eff7c805d4981d494e96e1a1fab55a46c7278e19))
