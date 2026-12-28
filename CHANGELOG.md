# Changelog

## [0.6.45](https://github.com/nimble-giant/ailloy/compare/v0.6.44...v0.6.45) (2026-12-28)


### Bug Fixes

* apply a transitive dep's ores on cast as recast does ([214de75](https://github.com/nimble-giant/ailloy/commit/214de759c72743684e627fa63450667f3df7729d))
* expand `targets:` entries for the requested harnesses in serve ([76cc356](https://github.com/nimble-giant/ailloy/commit/76cc356734a4ead94f9c7416e19a42f308066808))
* expand ore targets entries for the requested harnesses only ([ed5cc80](https://github.com/nimble-giant/ailloy/commit/ed5cc801fb55e17f92c9954f67af7c9153342a6c))
* keep a mold's inline flux schema once an ore is installed ([aef533c](https://github.com/nimble-giant/ailloy/commit/aef533c1265bbad2688e9f7c1a8959201edbfcb1))
* let an ore's built-in harness files skip the workflow gate ([911c407](https://github.com/nimble-giant/ailloy/commit/911c407fc2897865d9e7e49a81ea5ff600ba3c08))
* lift the workflow gate only for built-in harness files (review ai-oedpo) ([c9ee3a9](https://github.com/nimble-giant/ailloy/commit/c9ee3a9233867d6035238d2d7cfa62670fc103af))
* stop the workflow gate from dropping Copilot's .github/ files ([5460b84](https://github.com/nimble-giant/ailloy/commit/5460b8455a8535e3deae344e2dd7b7c6e8993ca7))

## [0.6.44](https://github.com/nimble-giant/ailloy/compare/v0.6.43...v0.6.44) (2026-12-28)


### Features

* add `ailloy serve`, an HTTP foundry API that casts without the CLI ([6c65bbf](https://github.com/nimble-giant/ailloy/commit/6c65bbf56dcf59e67326f93035f0d5296a5b85b8))
* add TOML MCP targets for Codex, Grok and Mistral Vibe ([70f0ace](https://github.com/nimble-giant/ailloy/commit/70f0ace569fb7a60e689ad9a74158caf3ede0148))
* deep-merge TOML destinations with strategy: merge ([#274](https://github.com/nimble-giant/ailloy/issues/274)) ([09057dc](https://github.com/nimble-giant/ailloy/commit/09057dccb91a1bbe41181c898f3a17c82a375731))
* fan out `targets:` output entries to every agent harness ([159a120](https://github.com/nimble-giant/ailloy/commit/159a120c432f3f09fa1d805e3cb6521f586a59f9))
* register 65 agent harnesses in the agent_targets ore ([83960d5](https://github.com/nimble-giant/ailloy/commit/83960d5db105b8040fd9b198ed89ce4b04b3c79b))


### Bug Fixes

* **assay:** skip fenced code blocks when scanning [@imports](https://github.com/imports) ([#280](https://github.com/nimble-giant/ailloy/issues/280)) ([06888a6](https://github.com/nimble-giant/ailloy/commit/06888a640c777c7fe5bfd78aceac20ffb8e30cba))
* hide internal serve errors and refuse colon output paths ([dd0fed8](https://github.com/nimble-giant/ailloy/commit/dd0fed8d74b702cfaa89a8555d9cca7929341237))
* lock the foundry cache per repo and write snapshots atomically ([c16df2f](https://github.com/nimble-giant/ailloy/commit/c16df2fb334b05d24f0ab3ba9d501ba1dc75cf44))
* redact server paths and urls from serve 5xx errors ([b676acb](https://github.com/nimble-giant/ailloy/commit/b676acbdd3b5949c1227ce5093f14d654062cf88))
* require a serve source policy, honor disconnects, trim formats ([888fc8b](https://github.com/nimble-giant/ailloy/commit/888fc8b20e71c2da60e00a849e0022caf3614c99))
* resolve a mold's declared ingot dependencies in memory ([85f9863](https://github.com/nimble-giant/ailloy/commit/85f98638ffb2d7fcf94c7fdacd72810f0bb9f53b))


### Performance Improvements

* clone foundries blobless and extract only the cast subpath ([3bfd12d](https://github.com/nimble-giant/ailloy/commit/3bfd12d18aab697ccba1d094a14d8d7c17752a73))

## [0.6.43](https://github.com/nimble-giant/ailloy/compare/v0.6.42...v0.6.43) (2026-07-16)


### Bug Fixes

* embed each mold source file once across destinations ([b1d5397](https://github.com/nimble-giant/ailloy/commit/b1d5397fb2f090fa327a5b0be017ab4149e5e7af))
* resolve ingots from the mold filesystem during cast ([912b785](https://github.com/nimble-giant/ailloy/commit/912b785b02f9dd5cbf0ccfcaf422d00a280b3443))

## [0.6.42](https://github.com/nimble-giant/ailloy/compare/v0.6.41...v0.6.42) (2026-07-16)


### Bug Fixes

* keep target-gated output files that share a dest under different Set ([cbc6159](https://github.com/nimble-giant/ailloy/commit/cbc615937cd82c9f68fe727986712f81260aa3e5))

## [0.6.41](https://github.com/nimble-giant/ailloy/compare/v0.6.40...v0.6.41) (2026-07-15)


### Bug Fixes

* resolve ore and ingot dependency versions on prefixed-tag monorepos ([8b90ce3](https://github.com/nimble-giant/ailloy/commit/8b90ce386607fa7469479fb4ca463be3140566ab)), closes [#263](https://github.com/nimble-giant/ailloy/issues/263)

## [0.6.40](https://github.com/nimble-giant/ailloy/compare/v0.6.39...v0.6.40) (2026-06-23)


### Bug Fixes

* **assay:** stage embedded dep ingots/ to disk for offline IngotResolver ([dca85b5](https://github.com/nimble-giant/ailloy/commit/dca85b5bfb61922a17d0dc8b5e6697b4a9e4bb3c)), closes [#255](https://github.com/nimble-giant/ailloy/issues/255)

## [0.6.39](https://github.com/nimble-giant/ailloy/compare/v0.6.38...v0.6.39) (2026-06-23)


### Bug Fixes

* serve embedded mold deps offline via LookupEmbeddedArtifact ([821fdc0](https://github.com/nimble-giant/ailloy/commit/821fdc0fd810a5d7b1a73001e77407259c34f1db))

## [0.6.38](https://github.com/nimble-giant/ailloy/compare/v0.6.37...v0.6.38) (2026-06-23)


### Bug Fixes

* preserve mold version in embedded manifest for offline resolution ([7829595](https://github.com/nimble-giant/ailloy/commit/7829595ceae3d22fa2e816fe548d01cca045b7c0))

## [0.6.37](https://github.com/nimble-giant/ailloy/compare/v0.6.36...v0.6.37) (2026-06-23)


### Features

* embed full dep tree into smelted binary (ai-gnd) ([8c624f5](https://github.com/nimble-giant/ailloy/commit/8c624f52f7dc34b911b537b0bf0dfca9b4dcfbfa))
* serve embedded dep tree from smelted binary (ai-cs8) ([37c6df5](https://github.com/nimble-giant/ailloy/commit/37c6df57b3410e3ec65b2623ca737a548e1668b5))


### Bug Fixes

* exclude smelt dep tree from mold auto-discovery and update docs ([555c030](https://github.com/nimble-giant/ailloy/commit/555c030f046798f5da019a833fb46e188462d35f))
* gofmt pkg/smelt/deps_test.go ([b316f53](https://github.com/nimble-giant/ailloy/commit/b316f53be6920cf1f90adcd999db4d8125ae2b6f))
* remove component from release-please title pattern ([0b2d8bd](https://github.com/nimble-giant/ailloy/commit/0b2d8bd1f79279cc9089e41dc721f11d07253522))

## [0.6.36](https://github.com/nimble-giant/ailloy/compare/v0.6.35...v0.6.36) (2026-06-23)


### Features

* add --offline flag for air-gapped / no-egress builds ([#245](https://github.com/nimble-giant/ailloy/issues/245)) ([02df359](https://github.com/nimble-giant/ailloy/commit/02df359ad8bfbff88894a57ada876f067b7f7cc4))
* add optional license field to mold, ingot, and ore manifests ([79270f0](https://github.com/nimble-giant/ailloy/commit/79270f0082f3f00bc25400eb70e8389022c6aadc)), closes [#218](https://github.com/nimble-giant/ailloy/issues/218)
* **assay:** align skill lint rules with Anthropic's updated authoring best practices ([b5d2908](https://github.com/nimble-giant/ailloy/commit/b5d29086e06c8eb08a43fa92b695ddc649a64911))
* auto-enable offline mode for smelted binaries ([5baf220](https://github.com/nimble-giant/ailloy/commit/5baf220cb913c54e228e8c48d715a13e8f0b35db))
* prompt for HEAD when no semver tags (ai-h87) ([602f580](https://github.com/nimble-giant/ailloy/commit/602f580fca8756a50550a24fee241d6306552114))

## [0.6.35](https://github.com/nimble-giant/ailloy/compare/v0.6.34...v0.6.35) (2026-06-23)


### Features

* add OreOutputOverlay type and MergeFluxOutput (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([a7a723d](https://github.com/nimble-giant/ailloy/commit/a7a723ded3107db1fcfba217360f7fbec9fb7010))
* composite-fs ResolveFilesWithOreSources for ore overlays (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([370d16f](https://github.com/nimble-giant/ailloy/commit/370d16f2370914095c61fd740cffdf292ba22ebf))
* expose ore output overlays and source FS via EphemeralOreResolver ([81d5de6](https://github.com/nimble-giant/ailloy/commit/81d5de655ca6ffce12d66dfd6a564b25b25e4c04)), closes [#215](https://github.com/nimble-giant/ailloy/issues/215)
* forge ore overlays + --debug source provenance (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([5088ea2](https://github.com/nimble-giant/ailloy/commit/5088ea2b45434db64da1606da034bd63c5a76614))
* reserve ore output: and blanks/ keywords (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([3bfa858](https://github.com/nimble-giant/ailloy/commit/3bfa858e5a6789d6f00261d3087fea4cb882f0e1))
* temper validates ore output: and blanks/ (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([3d010b8](https://github.com/nimble-giant/ailloy/commit/3d010b8d6e542c2b6f2e424f946d95b2de1e26a5))
* wire ore output overlays + blanks into cast (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([dc35df1](https://github.com/nimble-giant/ailloy/commit/dc35df1e4e523662e55fce42727806888086703d))


### Bug Fixes

* bump go toolchain to 1.26.4 and golang.org/x/net to v0.55.0 ([3d6aa12](https://github.com/nimble-giant/ailloy/commit/3d6aa123ec8058484047c7a4911c5ec90d5fb39e))
* **cast:** resolve transitive mold deps for local-dir casts (refs ai-lce) ([1f97d28](https://github.com/nimble-giant/ailloy/commit/1f97d284490b9f467f504ece7254b0bb0ae50b72))
* errcheck on Fprintln/Fprintf in forge debug printer (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([6da30a5](https://github.com/nimble-giant/ailloy/commit/6da30a583890b6080a2cf5794027f99b2f938acf))
* gofmt two test files broken by ai-lce merge (ai-xlm) ([a982126](https://github.com/nimble-giant/ailloy/commit/a982126a358321afac4b169ec20201b5e075b0a6))
* ore from: edge cases caught by code review (refs [#215](https://github.com/nimble-giant/ailloy/issues/215)) ([c7aaa46](https://github.com/nimble-giant/ailloy/commit/c7aaa46623925e13c3f8e987a1c5bc8ca1740440))
* **pr-217:** wire MergeFluxOutput into ResolveFilesWithOreSources + DestPath deduplication (refs ai-9xw) ([27c1ad7](https://github.com/nimble-giant/ailloy/commit/27c1ad79edf4f963946d92675d75b265f315014d))

## [0.6.34](https://github.com/nimble-giant/ailloy/compare/v0.6.33...v0.6.34) (2026-05-18)


### Bug Fixes

* enforce requires.ailloy version constraint at cast time ([87d15ca](https://github.com/nimble-giant/ailloy/commit/87d15ca7b9fc7c283aa0775736071e39c64a9137)), closes [#229](https://github.com/nimble-giant/ailloy/issues/229)
* resolve mold dep constraints against dependency mold.yaml version ([bddc54f](https://github.com/nimble-giant/ailloy/commit/bddc54f880a99d3c3e2344557dcbe99c5851b0c1)), closes [#228](https://github.com/nimble-giant/ailloy/issues/228)

## [0.6.33](https://github.com/nimble-giant/ailloy/compare/v0.6.32...v0.6.33) (2026-05-18)


### Bug Fixes

* route mold: dependencies through the mold resolver in temper/forge ([0a13a92](https://github.com/nimble-giant/ailloy/commit/0a13a9236e93eefc24bc38d4e08cc9e4d3a38057)), closes [#225](https://github.com/nimble-giant/ailloy/issues/225)

## [0.6.32](https://github.com/nimble-giant/ailloy/compare/v0.6.31...v0.6.32) (2026-05-14)


### Features

* support top-level output: in mold.yaml for flux parity ([177cfc7](https://github.com/nimble-giant/ailloy/commit/177cfc74164b921a7f95c2b2f7300cd3bb773731))

## [0.6.31](https://github.com/nimble-giant/ailloy/compare/v0.6.30...v0.6.31) (2026-05-13)


### Features

* **cli:** multi-ingot package layout (parity with ore) ([67ce6be](https://github.com/nimble-giant/ailloy/commit/67ce6be0bc62f441a17ecc364ab09ae0e5410620))

## [0.6.30](https://github.com/nimble-giant/ailloy/compare/v0.6.29...v0.6.30) (2026-05-13)


### Features

* **assay:** add ore-shadowing lint for hand-rolled entries vs packaged ore ([6ee1743](https://github.com/nimble-giant/ailloy/commit/6ee1743eedac9d4617d1adc71d7ce2daa25e4f5f)), closes [#186](https://github.com/nimble-giant/ailloy/issues/186)
* transitive mold dependencies (refs [#193](https://github.com/nimble-giant/ailloy/issues/193)) ([a0b42b4](https://github.com/nimble-giant/ailloy/commit/a0b42b422291649d391d409ad3036229df19b05b))

## [0.6.29](https://github.com/nimble-giant/ailloy/compare/v0.6.28...v0.6.29) (2026-05-08)


### Features

* **cli:** ore packaging and delivery (closes [#178](https://github.com/nimble-giant/ailloy/issues/178)) ([6406865](https://github.com/nimble-giant/ailloy/commit/64068653ecbc37f402a33ac7db77388dcab11051))
* foundry-wide flux customization (cast rename + --set/-f flags + TUI picker) ([82eddae](https://github.com/nimble-giant/ailloy/commit/82eddae1a1037952503770d228e63e722f09386c))
* **recast:** re-render mold content and persist cast options ([c456266](https://github.com/nimble-giant/ailloy/commit/c456266063d567d40a28819391bc432e5daef191))


### Bug Fixes

* backfill Files for subpath molds so uninstall works ([f82ae33](https://github.com/nimble-giant/ailloy/commit/f82ae334cbeea725fac2fe02b3f1a6659a478a98))
* stop concurrent CastMolds racing on global silencing state ([85d5cb9](https://github.com/nimble-giant/ailloy/commit/85d5cb9abd77b8c6afdc92226dfb1db4383c2e0b))

## [0.6.28](https://github.com/nimble-giant/ailloy/compare/v0.6.27...v0.6.28) (2026-05-07)


### Bug Fixes

* patch govulncheck findings (x/net + Go 1.26.3 stdlib) ([7d75eba](https://github.com/nimble-giant/ailloy/commit/7d75eba09c9108f3107bf29cba7bd028c6e7c6eb))
* pin GOTOOLCHAIN so govulncheck sees Go 1.26.3 stdlib ([f078928](https://github.com/nimble-giant/ailloy/commit/f078928fadf76d1e7f638cf6f82528b0d0969c24))
* re-resolve "latest" and validate constraints against lock ([17eb2de](https://github.com/nimble-giant/ailloy/commit/17eb2de732c101f1fe1903f4a7bf6206a3714af4))

## [0.6.27](https://github.com/nimble-giant/ailloy/compare/v0.6.26...v0.6.27) (2026-05-04)


### Bug Fixes

* apply .ailloy/flux/ overrides for subpath molds during cast ([7b7a53c](https://github.com/nimble-giant/ailloy/commit/7b7a53c7d0c31fe180e03a8fa19e5b692dfc2dbe)), closes [#196](https://github.com/nimble-giant/ailloy/issues/196)
* clean up empty multi-dest dirs in CastMold path ([082671c](https://github.com/nimble-giant/ailloy/commit/082671c5b1e69cee8fa6c4b19f7a647ae2ab4ed9)), closes [#195](https://github.com/nimble-giant/ailloy/issues/195)

## [0.6.26](https://github.com/nimble-giant/ailloy/compare/v0.6.25...v0.6.26) (2026-05-03)


### Bug Fixes

* reflect cast state on Discover tab and detect updates ([563b0a5](https://github.com/nimble-giant/ailloy/commit/563b0a55dc67a81a25ae0e7dda21d89ccaf92f29))
* resolve monorepo-prefixed semver tags for subpath references ([d1ed0a3](https://github.com/nimble-giant/ailloy/commit/d1ed0a333d63b95e4f1db0f345e597ce29208e6b))
* skip docs extension in non-interactive contexts ([404ae8f](https://github.com/nimble-giant/ailloy/commit/404ae8f2d2bcbad10e41da821eade2c195286b72))

## [0.6.25](https://github.com/nimble-giant/ailloy/compare/v0.6.24...v0.6.25) (2026-05-03)


### Features

* extension subsystem; docs delegates to ailloy-embedded-docs ([e27413f](https://github.com/nimble-giant/ailloy/commit/e27413fbb16076442ae43702ca2c90a0b24b072d))
* full-width branded header + async render w/ spinner ([d82a667](https://github.com/nimble-giant/ailloy/commit/d82a667ba3506bf5fb37aa7615648803a5a2b9c1))
* in-cli documentation system with glamour rendering ([1d9aa45](https://github.com/nimble-giant/ailloy/commit/1d9aa450c4017e79e56dcb3e08a9a9b5bf0b7ee3)), closes [#29](https://github.com/nimble-giant/ailloy/issues/29)
* install integration and docs for the extension subsystem ([72f101d](https://github.com/nimble-giant/ailloy/commit/72f101d19ed838a5a082f01cd90e58e2462b16ba))
* navigable bubbletea TUI for `ailloy docs` ([5c8629f](https://github.com/nimble-giant/ailloy/commit/5c8629f927c23af83f1ff6a7e8e96c7e8dbf2127))
* recursive docs auto-discovery + tree TUI w/ brand chrome ([c881673](https://github.com/nimble-giant/ailloy/commit/c881673862ad0ca175fe8cd5448a39c6a5624b47))
* scrollbar on docs reading pane ([38127f2](https://github.com/nimble-giant/ailloy/commit/38127f2788c7052909b326ab7a123b3ea0193868))


### Bug Fixes

* make vim-style keys reliable in docs TUI ([4a4737a](https://github.com/nimble-giant/ailloy/commit/4a4737aee1d8dd0d7588df8087df436f155f3b91))
* visible 2-line header + clip tree rows to prevent wrapping ([afc7a48](https://github.com/nimble-giant/ailloy/commit/afc7a48b7c7571907b795d518494c270090d5b5b))

## [0.6.24](https://github.com/nimble-giant/ailloy/compare/v0.6.23...v0.6.24) (2026-05-03)


### Features

* **cast:** merge strategy for output files ([#171](https://github.com/nimble-giant/ailloy/issues/171)) ([24a3eec](https://github.com/nimble-giant/ailloy/commit/24a3eec87f63cd20713a301d169750eb541235d9))


### Bug Fixes

* surface inaccessible sub-foundry warnings on search and install ([1ac1540](https://github.com/nimble-giant/ailloy/commit/1ac15407cf9f185efef5ccd050414dcc9785a5bb))

## [0.6.23](https://github.com/nimble-giant/ailloy/compare/v0.6.22...v0.6.23) (2026-05-03)


### Features

* ceremony foundation + assay/temper cinematic stamps ([da971b4](https://github.com/nimble-giant/ailloy/commit/da971b4a05dacb64c6e9e899e176341567122145))
* cinematic evolution sequence for ailloy evolve ([b3acbbd](https://github.com/nimble-giant/ailloy/commit/b3acbbd9d7ad5e6c32dca0b7fa0538a15d933fc0))
* wire ceremony stamps into cast/recast/quench/smelt/forge ([6c9fa34](https://github.com/nimble-giant/ailloy/commit/6c9fa34fa7555beeaf3d59ce6c6187b81eee59c8))


### Bug Fixes

* cinematic plays on smaller terminals + add --demo + debug emit ([490ccce](https://github.com/nimble-giant/ailloy/commit/490ccce92b281695da8fec185191cb6ed0cb605e))
* foundries flux picker save/load and footer hints ([929166f](https://github.com/nimble-giant/ailloy/commit/929166ff5e431506df61af26c67dfd2b63dbefd2))

## [0.6.22](https://github.com/nimble-giant/ailloy/compare/v0.6.21...v0.6.22) (2026-05-03)


### Features

* cinematic splash for ailloy root help ([7417499](https://github.com/nimble-giant/ailloy/commit/74174994db4466b8806b0dc20204a01d7af8f061))


### Bug Fixes

* mask bytes before narrowing in parseHex ([444775d](https://github.com/nimble-giant/ailloy/commit/444775d18a572d06a804e169af5fb5b7a735fbb6))

## [0.6.21](https://github.com/nimble-giant/ailloy/compare/v0.6.20...v0.6.21) (2026-05-03)


### Bug Fixes

* temper skips template validation for process:false outputs ([d7deea1](https://github.com/nimble-giant/ailloy/commit/d7deea1144c5189c873a4b4e9de96de337908186)), closes [#165](https://github.com/nimble-giant/ailloy/issues/165)

## [0.6.20](https://github.com/nimble-giant/ailloy/compare/v0.6.19...v0.6.20) (2026-05-03)


### Features

* add ailloy self-upgrade command ([b9471d7](https://github.com/nimble-giant/ailloy/commit/b9471d7b7fe46d4db6053f4b891819f2dda7449e))
* add foundry temper command for index validation ([974e33d](https://github.com/nimble-giant/ailloy/commit/974e33d652b08ca924b806998c54f7ccb6dcbba7))
* add reinstall alias to evolve ([aa564b9](https://github.com/nimble-giant/ailloy/commit/aa564b9a1f011f6bc748eaef4d7874b11e996597))
* nested foundries — transitive mold aggregation across foundry indexes ([d1bdd54](https://github.com/nimble-giant/ailloy/commit/d1bdd548103e9341159d26265ff508930685540b))
* rename refine to evolve and add retro RPG-style TUI animation ([c1018a1](https://github.com/nimble-giant/ailloy/commit/c1018a16394e5200d959b7553e10183205cc578a))


### Bug Fixes

* identify installed molds by (source, subpath), not source alone ([5f6b13c](https://github.com/nimble-giant/ailloy/commit/5f6b13ce3cfc10c96042743b0ba3128addbf2f05))

## [0.6.19](https://github.com/nimble-giant/ailloy/compare/v0.6.18...v0.6.19) (2026-05-02)


### Features

* add --as-plugin flag to cast for claude code plugin output ([3964197](https://github.com/nimble-giant/ailloy/commit/3964197780c02c2a44e139e20089c2f2aeaac64d))
* add ailloy uninstall command ([7ec6f09](https://github.com/nimble-giant/ailloy/commit/7ec6f094b2b62cddfc287fe9feaf38246c760c80))
* add Files manifest to LockEntry ([210d82d](https://github.com/nimble-giant/ailloy/commit/210d82d7ded2ccfca359ad606965a0032e54c5d7))
* add FoundryForSource lookup helper ([fb29e1b](https://github.com/nimble-giant/ailloy/commit/fb29e1b9be12f0c65cccfe949072aa12e6281a55))
* add Homebrew installer ([a5af99d](https://github.com/nimble-giant/ailloy/commit/a5af99d0c4080f01f0de31b7e400c821bc37e79d))
* add installed manifest types and YAML I/O ([dcf85a7](https://github.com/nimble-giant/ailloy/commit/dcf85a73c273986d9f4fc60d1c89cbd3e938aa09))
* add interactive ailloy foundries TUI ([0b2e4c4](https://github.com/nimble-giant/ailloy/commit/0b2e4c4b662f17a6ae5e36c767a6f44559f3e0e9))
* add UninstallMold with manifest-based safe deletion ([356575a](https://github.com/nimble-giant/ailloy/commit/356575a29a2199c1b6547b45041833858a5e485b))
* add UpsertEntry/FindBySource/FindByName to manifest ([e3073eb](https://github.com/nimble-giant/ailloy/commit/e3073ebfa6f9515a71612ce426c8290b2371e0a6))
* brand the foundries TUI with Ailloy palette + vim h/l for tabs ([d4f9b2b](https://github.com/nimble-giant/ailloy/commit/d4f9b2b3f00e07122234363abddc9362585e6af4))
* default to https when adding a foundry without a protocol ([d9168b7](https://github.com/nimble-giant/ailloy/commit/d9168b7a4b9fd37f6fe5e339bcfab3cf084b972a))
* drive recast from installed manifest, update lock if present ([b5b6606](https://github.com/nimble-giant/ailloy/commit/b5b66066a49da6884c4c9a40bd54da740468ba06))
* install every mold in a foundry via CLI and TUI ([cbcc17b](https://github.com/nimble-giant/ailloy/commit/cbcc17b3221c358047512f07932e61f59474b939))
* record ingot installs in installed manifest ([4c924ed](https://github.com/nimble-giant/ailloy/commit/4c924ed1881ae62433e0d4018d925c0e60d06451))
* record installed files and hashes during cast ([184a0a5](https://github.com/nimble-giant/ailloy/commit/184a0a58609a8dfd54b76063b8798b570c4e407e))
* rewrite quench as opt-in pin/verify driven by installed manifest ([f616520](https://github.com/nimble-giant/ailloy/commit/f616520cef23e336cc1d4877f19322946305cb75))
* show installed badge on Discover rows ([1e2605d](https://github.com/nimble-giant/ailloy/commit/1e2605d75c7ef6170d221ed1c2959c0eaf096770))
* thread --claude-plugin through CastMold and foundry install ([2f86aa9](https://github.com/nimble-giant/ailloy/commit/2f86aa9ea18e6e688d40b7fd16b989f1faec6b71))
* write installed manifest after successful cast ([2950aed](https://github.com/nimble-giant/ailloy/commit/2950aed074c665947996aa8ea20385e06aa036f1))


### Bug Fixes

* adapt cast --as-plugin to buildIngotResolver(flux, root) signature ([7744364](https://github.com/nimble-giant/ailloy/commit/7744364b33a136fe0024d797e485a93be66c1cff))
* appease golangci-lint errcheck and staticcheck ([9d22274](https://github.com/nimble-giant/ailloy/commit/9d22274e661c1b450bd8df180640e29547f63beb))
* auto-fetch foundry indexes when Discover catalog is empty ([6546a39](https://github.com/nimble-giant/ailloy/commit/6546a39ec86e413b8aa6dbd9104b6c790b4fbe3a))
* broadcast non-key messages to all tabs ([41010c7](https://github.com/nimble-giant/ailloy/commit/41010c7485ff17cdd629b8770cb7eb41d359da21))
* clean up empty directories left by skipped renders ([1081164](https://github.com/nimble-giant/ailloy/commit/1081164c918ba8252fccce0dfdf0ec702050dcc4)), closes [#145](https://github.com/nimble-giant/ailloy/issues/145)
* fetch tags when refreshing the foundry bare clone ([dc92250](https://github.com/nimble-giant/ailloy/commit/dc922502d96387d8335d76fd1067ce15c5a90da2))
* globalLockPath returns empty when home is unresolvable ([53dbd07](https://github.com/nimble-giant/ailloy/commit/53dbd073815f85cbaf83653e7295ea60f0e21b07))
* include the verified default in foundry searches ([fa29d19](https://github.com/nimble-giant/ailloy/commit/fa29d1916638a77402417e36982033a620f167c6))
* log corrupt-manifest reset and clarify Metadata error contract ([7b13c7b](https://github.com/nimble-giant/ailloy/commit/7b13c7baf620b8c80dc7c58d3752260f796285b1))
* report scoped pin count and drop placeholder --rescan flag ([5d8baee](https://github.com/nimble-giant/ailloy/commit/5d8baeef569f71c999fa3242e4f31e9de4261937))
* require existing lock for scoped quench and stop double-reporting drift ([a4cf8b0](https://github.com/nimble-giant/ailloy/commit/a4cf8b007519a277a27976aabf4784e40cfecad5))
* silence cast output during TUI installs ([ba08742](https://github.com/nimble-giant/ailloy/commit/ba087424ca515ffc2253be187f26a8bacd3b67d3))
* skip recast manifest update when fetch fails ([c0dc828](https://github.com/nimble-giant/ailloy/commit/c0dc828f5aa58d9282d5a950a177f1852326994c))

## [0.6.18](https://github.com/nimble-giant/ailloy/compare/v0.6.17...v0.6.18) (2026-05-01)


### Features

* add foundry new command to scaffold foundry indexes ([4d275f5](https://github.com/nimble-giant/ailloy/commit/4d275f50b6ff686527f5d7dbcd5ded0862653530))
* add verified badge for molds from official nimble-giant foundry ([6c97f78](https://github.com/nimble-giant/ailloy/commit/6c97f78177ecb82dbef1939eb89f2e12b0e44cbc))
* implement foundry index system for SCM-agnostic mold discovery ([#77](https://github.com/nimble-giant/ailloy/issues/77)) ([6bc906c](https://github.com/nimble-giant/ailloy/commit/6bc906c6fb7fb9daa8a22e8dd373043ccfae7969))


### Bug Fixes

* include mold source root in ingot search path ([bc7f9d4](https://github.com/nimble-giant/ailloy/commit/bc7f9d488ae629f5c0d7b0faed8ec5607a428717)), closes [#140](https://github.com/nimble-giant/ailloy/issues/140)
* update CI to Go 1.26 and golangci-lint v2 for vulnerability fix ([85add44](https://github.com/nimble-giant/ailloy/commit/85add4401dfcaeeb698c067e1bdc4f1a04093095))
* use golangci-lint-action v7 for golangci-lint v2 support ([3557abe](https://github.com/nimble-giant/ailloy/commit/3557abea0ce71968be47edcdf4e2f26006219e21))

## [0.6.17](https://github.com/nimble-giant/ailloy/compare/v0.6.16...v0.6.17) (2026-05-01)


### Features

* multi-destination output mapping with per-dest context ([8fb2e98](https://github.com/nimble-giant/ailloy/commit/8fb2e98e0c534bfb64f595d4a7bdaed9fd45b1d4)), closes [#135](https://github.com/nimble-giant/ailloy/issues/135)

## [0.6.16](https://github.com/nimble-giant/ailloy/compare/v0.6.15...v0.6.16) (2026-05-01)


### Bug Fixes

* skip .md files outside output manifest during template parsing ([1f16073](https://github.com/nimble-giant/ailloy/commit/1f160733ea8b1fa4705783de7c1736e8387a5990)), closes [#126](https://github.com/nimble-giant/ailloy/issues/126)
* skip writing files that render to empty content ([81ad690](https://github.com/nimble-giant/ailloy/commit/81ad690c86308127d218776bc71593ba9a776d68)), closes [#130](https://github.com/nimble-giant/ailloy/issues/130)
* yaml-parse --set values to support array types ([26ba0bb](https://github.com/nimble-giant/ailloy/commit/26ba0bb2c5dd04d08c947beeb5e70c3d40d63a78)), closes [#129](https://github.com/nimble-giant/ailloy/issues/129)

## [0.6.15](https://github.com/nimble-giant/ailloy/compare/v0.6.14...v0.6.15) (2026-04-30)


### Bug Fixes

* **assay:** resolve staticcheck QF1012 issues surfaced by golangci-lint upgrade ([1ba792c](https://github.com/nimble-giant/ailloy/commit/1ba792c28d37c3bf66add90528881526d81e1a86))
* enhance foundry resolution and mold templates ([fa57ade](https://github.com/nimble-giant/ailloy/commit/fa57adeee3076ea56c709aff983c04ffe9beb76c))

## [0.6.14](https://github.com/nimble-giant/ailloy/compare/v0.6.13...v0.6.14) (2026-04-18)


### Features

* add --lint flag to temper command for assay linting ([6a44463](https://github.com/nimble-giant/ailloy/commit/6a444630236ffe4a710548e0be75854b3d8bf699))
* add 'has' template function ([a47fc61](https://github.com/nimble-giant/ailloy/commit/a47fc612136dcc638763b8c9809faa388daa0d4c))
* implements option to skip lock file resolution ([cda41e4](https://github.com/nimble-giant/ailloy/commit/cda41e41a7e947b2b5047f5a12d3c704f18b7285))


### Bug Fixes

* address lint issues in temper --lint implementation ([ee18fb1](https://github.com/nimble-giant/ailloy/commit/ee18fb1c0fa0731ae0e60a9273e64c413cff450d))

## [0.6.13](https://github.com/nimble-giant/ailloy/compare/v0.6.12...v0.6.13) (2026-04-01)


### Features

* add context-usage lint rule with token estimation and rollups ([0110c58](https://github.com/nimble-giant/ailloy/commit/0110c58bc560de6c9493afded6a74607ec6ca75f))

## [0.6.12](https://github.com/nimble-giant/ailloy/compare/v0.6.11...v0.6.12) (2026-03-24)


### Features

* add 'has' function to template engine ([0a25383](https://github.com/nimble-giant/ailloy/commit/0a2538384c2082342a812b243d3e7e0abc846b36))

## [0.6.11](https://github.com/nimble-giant/ailloy/compare/v0.6.10...v0.6.11) (2026-03-24)


### Features

* implement file ignoring mechanism with .ailloyignore support ([c75098d](https://github.com/nimble-giant/ailloy/commit/c75098dd720f05ce82634f877aaf71661278c99d))

## [0.6.10](https://github.com/nimble-giant/ailloy/compare/v0.6.9...v0.6.10) (2026-03-19)


### Features

* add 5 new skill lint rules and improve cross-platform support ([de5f5a8](https://github.com/nimble-giant/ailloy/commit/de5f5a83a7ee5a228d7a33a40e50324e60cdf7ef))
* add description-length lint rule ([b65d605](https://github.com/nimble-giant/ailloy/commit/b65d605788d896da913ae14820f888d0a652bcc2))

## [0.6.9](https://github.com/nimble-giant/ailloy/compare/v0.6.8...v0.6.9) (2026-03-18)


### Features

* add Claude plugin directory support to assay lint ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** agents-md tip, ailloy config allow-fields, lint --fix ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** group console output by rule with educational rationale headers ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** structured multi-line console output with first-class tips ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* extend plugin lint to cover skills, rules, and hooks ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* make plugin file collection recursive for marketplace support ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))


### Bug Fixes

* **assay:** collapse unknown-frontmatter warnings and add extra-allowed-fields ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** correct CI failures in formatter test and multiline detection ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** detect multiline frontmatter fields that Claude Code rejects ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** structure rule false positive on files with frontmatter ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** suggest [@filepath](https://github.com/filepath) syntax in duplicate-topics diagnostic ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))
* **assay:** suppress gosec G122 on existing nosec-annotated ReadFile calls ([ec38ed5](https://github.com/nimble-giant/ailloy/commit/ec38ed5118c2d7462594d42f4824f6fb88ee91cc))

## [0.6.8](https://github.com/nimble-giant/ailloy/compare/v0.6.7...v0.6.8) (2026-03-17)


### Features

* add assay command to lint AI instruction files ([d6b588b](https://github.com/nimble-giant/ailloy/commit/d6b588b8bfb1c360a3921852186ad64adf282ca3))


### Bug Fixes

* add WorkingBanner to forge command before processing ([eaea78d](https://github.com/nimble-giant/ailloy/commit/eaea78dd844f5728bea204533c994af9d668ae26)), closes [#88](https://github.com/nimble-giant/ailloy/issues/88)
* remove release-as pin to stop v0.6.7 re-release loop ([aa27597](https://github.com/nimble-giant/ailloy/commit/aa27597da27d812de152b76a58c322cc4cbb947c))
* replace ! warning icon with ⚠️ in recast command ([e9e63fd](https://github.com/nimble-giant/ailloy/commit/e9e63fdb3fa2de5cd55d7c663b7ccd8d72c57956)), closes [#86](https://github.com/nimble-giant/ailloy/issues/86)
* resolve CI failures from Go 1.25 upgrade ([0e25785](https://github.com/nimble-giant/ailloy/commit/0e25785fced65deeb8fd4339ea4848bfd41b6b06))
* title-case file-write confirmation in forge command ([b4b75d9](https://github.com/nimble-giant/ailloy/commit/b4b75d93f6d7510e1306c5874a917e56a44e811f)), closes [#89](https://github.com/nimble-giant/ailloy/issues/89)
* upgrade Go to 1.25.8 to resolve stdlib security vulnerabilities ([c42a5cf](https://github.com/nimble-giant/ailloy/commit/c42a5cf625bb2ee1f9c17f1e57e9cd0c905eaa52))
* use ErrorStyle for Execute() error output in root.go ([074fbf1](https://github.com/nimble-giant/ailloy/commit/074fbf1239af8b72b51baefd6bc91e99fd9fed23)), closes [#90](https://github.com/nimble-giant/ailloy/issues/90)
* wrap mold new next steps output in InfoBoxStyle border ([f84de57](https://github.com/nimble-giant/ailloy/commit/f84de57311dd82efd34f26a3ddfeda59d25a75ca)), closes [#87](https://github.com/nimble-giant/ailloy/issues/87)

## [0.6.7](https://github.com/nimble-giant/ailloy/compare/v0.6.6...v0.6.7) (2026-02-24)


### Features

* add --global flag to cast for user-level installs ([c162c3a](https://github.com/nimble-giant/ailloy/commit/c162c3a53d87d8a4c144ab8158e54f4b03c908c2))
* add AGENTS.md support to ailloy molds ([6f7a635](https://github.com/nimble-giant/ailloy/commit/6f7a63542fa230fbfcb541e56d0c0a2b4d763aae))
* add brainstorm command for structured idea analysis ([5dd7aba](https://github.com/nimble-giant/ailloy/commit/5dd7aba1efed41e0a6cb4402ab8956825e2a5e02))
* add Claude Code workflow template with --with-workflows flag ([5197c98](https://github.com/nimble-giant/ailloy/commit/5197c98cb19814f962a16d9b3e71bf5504debd98))
* add CODEOWNERS for nimble-giant/engineers ([0d4f3ec](https://github.com/nimble-giant/ailloy/commit/0d4f3ecbee4d1312e63daf0fda5881200aeeca91))
* add forge command for dry-run template rendering ([#42](https://github.com/nimble-giant/ailloy/issues/42)) ([3ed442b](https://github.com/nimble-giant/ailloy/commit/3ed442bd7da4ee215236ce499132df2e87003123))
* add foundry, mold get, and ingot get/add commands ([04b05a7](https://github.com/nimble-giant/ailloy/commit/04b05a716b60d01866486e99a9f9a93bf58d079c)), closes [#47](https://github.com/nimble-giant/ailloy/issues/47)
* add mold new command to scaffold mold directories ([e543e2d](https://github.com/nimble-giant/ailloy/commit/e543e2dc3f07ac4d88b28b8b5571cdc734d3cb9d))
* add recast and quench commands ([ae03379](https://github.com/nimble-giant/ailloy/commit/ae0337959e594ff11c839d5374a8c0b9b645dc96)), closes [#48](https://github.com/nimble-giant/ailloy/issues/48)
* add skill for creating new ailloy templates ([f797c87](https://github.com/nimble-giant/ailloy/commit/f797c87580b6a6d36cf8f3157545f6b8b811450a))
* add smelt command for mold packaging ([#45](https://github.com/nimble-giant/ailloy/issues/45)) ([78279de](https://github.com/nimble-giant/ailloy/commit/78279dea2a09acd00249c7694fd264ac84a63797))
* add temper command for mold/ingot validation ([bc2ac37](https://github.com/nimble-giant/ailloy/commit/bc2ac370fe6f0d0f8ac7495bfcc8ad5e2c06804a)), closes [#43](https://github.com/nimble-giant/ailloy/issues/43)
* adds ci, release, and security badges ([bcfc25a](https://github.com/nimble-giant/ailloy/commit/bcfc25a62574eb1457dc26c9f6c6a6e93d9d6fb0))
* allows ignoring templates ([a3cd65c](https://github.com/nimble-giant/ailloy/commit/a3cd65ca368a155bf701fe7f20ad365c6261a853))
* brainstorm skill ([2100774](https://github.com/nimble-giant/ailloy/commit/2100774e188f525826ef511f2d9642c16a1e614c))
* claude code review agent workflow for github ([e93cc91](https://github.com/nimble-giant/ailloy/commit/e93cc91acb4f29aadd507f81e88dc86ab582293e))
* convention-based mold structure with output path mappings ([bc1a460](https://github.com/nimble-giant/ailloy/commit/bc1a4608c9f501102aa9caecffe77d8e484e8eda))
* define mold.yaml and ingot.yaml manifest formats ([#40](https://github.com/nimble-giant/ailloy/issues/40)) ([12d48c4](https://github.com/nimble-giant/ailloy/commit/12d48c4ef920f6891c1fd6e95620877d1eeee48f))
* helm-style flux.yaml and optional flux.schema.yaml ([c217c02](https://github.com/nimble-giant/ailloy/commit/c217c028f61c611a69b8d3b252a873ac5d9738fa))
* implement brainstorm as embedded ailloy template ([d05d21f](https://github.com/nimble-giant/ailloy/commit/d05d21fad63bc565765181eb188f702fb77d6138))
* implement dynamic build information display in cli ([9f79c2f](https://github.com/nimble-giant/ailloy/commit/9f79c2f12ed9b2c288a0b6d3101b894ae362baf8))
* implement stuffbin-based binary output for smelt ([f834463](https://github.com/nimble-giant/ailloy/commit/f834463153b3af19ff211471e06f153c5bf99816))
* ingot template partials and flux schema validation ([#44](https://github.com/nimble-giant/ailloy/issues/44)) ([68bacff](https://github.com/nimble-giant/ailloy/commit/68bacff33fc8153d8ab7cd71835ee7ccf9083e85))
* introduce semantic model layer for generations ([a9b8769](https://github.com/nimble-giant/ailloy/commit/a9b8769b8aad47ae69315dfe0071678471875997))
* make ailloy tool-agnostic across AI coding tools ([e69b0e1](https://github.com/nimble-giant/ailloy/commit/e69b0e1a13e0228f3321959828c7abfc7850e356))
* rebuild interactive ux ([ba66237](https://github.com/nimble-giant/ailloy/commit/ba66237af120a53dacfee4c28108407f5d21b0bc))
* refactor anneal as dynamic mold-agnostic configuration wizard ([193251a](https://github.com/nimble-giant/ailloy/commit/193251a474edcb06da3e5201d9b9aa7ff7f6897e))
* scm-native foundry resolution and local cache for remote molds ([e2bc197](https://github.com/nimble-giant/ailloy/commit/e2bc1975eff4ff5ef9263cc26a45676563459101))
* ship it 🚀 — ailloy v0.0.0 ([0550117](https://github.com/nimble-giant/ailloy/commit/055011784e26333bbc1e2e15baf6770929698c75))
* surface command aliases in help text using lipgloss table ([8014da5](https://github.com/nimble-giant/ailloy/commit/8014da592e9537d973abf61cd1195507debaf0f5))
* upgrade template engine with conditionals and model rendering ([e5adcf0](https://github.com/nimble-giant/ailloy/commit/e5adcf06ea1d0102a3581510795eef209734d0c3)), closes [#26](https://github.com/nimble-giant/ailloy/issues/26)


### Bug Fixes

* add gosec G104 nosec directives to mergo.Merge calls ([7bab98c](https://github.com/nimble-giant/ailloy/commit/7bab98cb2400bbaaf22d67c9935e995e05339482))
* add nosec annotations for GoSec G304 in manifest loaders ([032ccba](https://github.com/nimble-giant/ailloy/commit/032ccba241222d8231eb986eac76c87ae6e47086))
* address errcheck lint issue in smelt binary packaging ([a428687](https://github.com/nimble-giant/ailloy/commit/a428687731c8d18dfab3f6f8941d4e7598f0c829))
* address errcheck lint issues in smelt package ([f22be39](https://github.com/nimble-giant/ailloy/commit/f22be39561490cc4362e217390114a49b6fad9bf))
* auto-discover root files in map output form ([0765de5](https://github.com/nimble-giant/ailloy/commit/0765de5e337e59321d4f805b9be436fa08d867b2))
* cast --global should install to ~/ not ~/.ailloy/ ([c162c3a](https://github.com/nimble-giant/ailloy/commit/c162c3a53d87d8a4c144ab8158e54f4b03c908c2))
* clarify brainstorm command produces reports, not implementation ([b6fa8df](https://github.com/nimble-giant/ailloy/commit/b6fa8df6315ad4d54321903e007b9e1d188707aa))
* clarify mold directories are flexible, not fixed ([27e548d](https://github.com/nimble-giant/ailloy/commit/27e548d9be8213fc8175d2c0d21c01a210a3d40d))
* convert docs/README.md to valid GitHub Flavored Markdown ([ff2166a](https://github.com/nimble-giant/ailloy/commit/ff2166a230703b501a5ab2e9e7d201200b1ac64d))
* gh deprecated projects api ([b1611a8](https://github.com/nimble-giant/ailloy/commit/b1611a8d5e8926485bc070aad2d466f464a9f70f))
* improve error handling and assertions in plugin validator tests ([71f8c26](https://github.com/nimble-giant/ailloy/commit/71f8c26af611ee18abb50088a640842556ab566d))
* sanitize file paths in manifest loaders (G304) ([0512278](https://github.com/nimble-giant/ailloy/commit/0512278b0734dc66ad53f05793644bb03468e204))
* start-issue no longer gets confused with sub-issues ([9cb5416](https://github.com/nimble-giant/ailloy/commit/9cb5416c73594cc85194b8de61d47f6371344426))
* use dotted paths in smelt and add root mold.yaml ([a5d9b38](https://github.com/nimble-giant/ailloy/commit/a5d9b382885007848b5983b13a127deb513d9f9d))
* use explicit error discard for mergo.Merge calls ([ab8f93c](https://github.com/nimble-giant/ailloy/commit/ab8f93c1205181add9cb48e9b6ec8c382c9532b4))

## [0.1.13](https://github.com/nimble-giant/ailloy/compare/v0.1.12...v0.1.13) (2026-02-23)


### Features

* make ailloy tool-agnostic across AI coding tools ([e69b0e1](https://github.com/nimble-giant/ailloy/commit/e69b0e1a13e0228f3321959828c7abfc7850e356))

## [0.1.12](https://github.com/nimble-giant/ailloy/compare/v0.1.11...v0.1.12) (2026-02-23)


### Features

* add foundry, mold get, and ingot get/add commands ([04b05a7](https://github.com/nimble-giant/ailloy/commit/04b05a716b60d01866486e99a9f9a93bf58d079c)), closes [#47](https://github.com/nimble-giant/ailloy/issues/47)
* add recast and quench commands ([ae03379](https://github.com/nimble-giant/ailloy/commit/ae0337959e594ff11c839d5374a8c0b9b645dc96)), closes [#48](https://github.com/nimble-giant/ailloy/issues/48)

## [0.1.11](https://github.com/nimble-giant/ailloy/compare/v0.1.10...v0.1.11) (2026-02-22)


### Features

* scm-native foundry resolution and local cache for remote molds ([e2bc197](https://github.com/nimble-giant/ailloy/commit/e2bc1975eff4ff5ef9263cc26a45676563459101))

## [0.1.10](https://github.com/nimble-giant/ailloy/compare/v0.1.9...v0.1.10) (2026-02-21)


### Features

* add --global flag to cast for user-level installs ([c162c3a](https://github.com/nimble-giant/ailloy/commit/c162c3a53d87d8a4c144ab8158e54f4b03c908c2))
* refactor anneal as dynamic mold-agnostic configuration wizard ([193251a](https://github.com/nimble-giant/ailloy/commit/193251a474edcb06da3e5201d9b9aa7ff7f6897e))


### Bug Fixes

* cast --global should install to ~/ not ~/.ailloy/ ([c162c3a](https://github.com/nimble-giant/ailloy/commit/c162c3a53d87d8a4c144ab8158e54f4b03c908c2))

## [0.1.9](https://github.com/nimble-giant/ailloy/compare/v0.1.8...v0.1.9) (2026-02-21)


### Features

* add temper command for mold/ingot validation ([bc2ac37](https://github.com/nimble-giant/ailloy/commit/bc2ac370fe6f0d0f8ac7495bfcc8ad5e2c06804a)), closes [#43](https://github.com/nimble-giant/ailloy/issues/43)

## [0.1.8](https://github.com/nimble-giant/ailloy/compare/v0.1.7...v0.1.8) (2026-02-21)


### Features

* add forge command for dry-run template rendering ([#42](https://github.com/nimble-giant/ailloy/issues/42)) ([3ed442b](https://github.com/nimble-giant/ailloy/commit/3ed442bd7da4ee215236ce499132df2e87003123))
* add smelt command for mold packaging ([#45](https://github.com/nimble-giant/ailloy/issues/45)) ([78279de](https://github.com/nimble-giant/ailloy/commit/78279dea2a09acd00249c7694fd264ac84a63797))
* convention-based mold structure with output path mappings ([bc1a460](https://github.com/nimble-giant/ailloy/commit/bc1a4608c9f501102aa9caecffe77d8e484e8eda))
* define mold.yaml and ingot.yaml manifest formats ([#40](https://github.com/nimble-giant/ailloy/issues/40)) ([12d48c4](https://github.com/nimble-giant/ailloy/commit/12d48c4ef920f6891c1fd6e95620877d1eeee48f))
* helm-style flux.yaml and optional flux.schema.yaml ([c217c02](https://github.com/nimble-giant/ailloy/commit/c217c028f61c611a69b8d3b252a873ac5d9738fa))
* implement stuffbin-based binary output for smelt ([f834463](https://github.com/nimble-giant/ailloy/commit/f834463153b3af19ff211471e06f153c5bf99816))
* ingot template partials and flux schema validation ([#44](https://github.com/nimble-giant/ailloy/issues/44)) ([68bacff](https://github.com/nimble-giant/ailloy/commit/68bacff33fc8153d8ab7cd71835ee7ccf9083e85))
* surface command aliases in help text using lipgloss table ([8014da5](https://github.com/nimble-giant/ailloy/commit/8014da592e9537d973abf61cd1195507debaf0f5))


### Bug Fixes

* add gosec G104 nosec directives to mergo.Merge calls ([7bab98c](https://github.com/nimble-giant/ailloy/commit/7bab98cb2400bbaaf22d67c9935e995e05339482))
* add nosec annotations for GoSec G304 in manifest loaders ([032ccba](https://github.com/nimble-giant/ailloy/commit/032ccba241222d8231eb986eac76c87ae6e47086))
* address errcheck lint issue in smelt binary packaging ([a428687](https://github.com/nimble-giant/ailloy/commit/a428687731c8d18dfab3f6f8941d4e7598f0c829))
* address errcheck lint issues in smelt package ([f22be39](https://github.com/nimble-giant/ailloy/commit/f22be39561490cc4362e217390114a49b6fad9bf))
* sanitize file paths in manifest loaders (G304) ([0512278](https://github.com/nimble-giant/ailloy/commit/0512278b0734dc66ad53f05793644bb03468e204))
* use dotted paths in smelt and add root mold.yaml ([a5d9b38](https://github.com/nimble-giant/ailloy/commit/a5d9b382885007848b5983b13a127deb513d9f9d))
* use explicit error discard for mergo.Merge calls ([ab8f93c](https://github.com/nimble-giant/ailloy/commit/ab8f93c1205181add9cb48e9b6ec8c382c9532b4))

## [0.1.7](https://github.com/nimble-giant/ailloy/compare/v0.1.6...v0.1.7) (2026-02-18)


### Features

* allows ignoring templates ([a3cd65c](https://github.com/nimble-giant/ailloy/commit/a3cd65ca368a155bf701fe7f20ad365c6261a853))
* rebuild interactive ux ([ba66237](https://github.com/nimble-giant/ailloy/commit/ba66237af120a53dacfee4c28108407f5d21b0bc))
* upgrade template engine with conditionals and model rendering ([e5adcf0](https://github.com/nimble-giant/ailloy/commit/e5adcf06ea1d0102a3581510795eef209734d0c3)), closes [#26](https://github.com/nimble-giant/ailloy/issues/26)

## [0.1.6](https://github.com/nimble-giant/ailloy/compare/v0.1.5...v0.1.6) (2026-02-17)


### Bug Fixes

* gh deprecated projects api ([b1611a8](https://github.com/nimble-giant/ailloy/commit/b1611a8d5e8926485bc070aad2d466f464a9f70f))

## [0.1.5](https://github.com/nimble-giant/ailloy/compare/v0.1.4...v0.1.5) (2026-02-17)


### Features

* introduce semantic model layer for generations ([a9b8769](https://github.com/nimble-giant/ailloy/commit/a9b8769b8aad47ae69315dfe0071678471875997))

## [0.1.4](https://github.com/nimble-giant/ailloy/compare/v0.1.3...v0.1.4) (2026-02-16)


### Bug Fixes

* start-issue no longer gets confused with sub-issues ([9cb5416](https://github.com/nimble-giant/ailloy/commit/9cb5416c73594cc85194b8de61d47f6371344426))

## [0.1.3](https://github.com/nimble-giant/ailloy/compare/v0.1.2...v0.1.3) (2026-02-16)


### Features

* add Claude Code workflow template with --with-workflows flag ([5197c98](https://github.com/nimble-giant/ailloy/commit/5197c98cb19814f962a16d9b3e71bf5504debd98))
* claude code review agent workflow for github ([e93cc91](https://github.com/nimble-giant/ailloy/commit/e93cc91acb4f29aadd507f81e88dc86ab582293e))

## [0.1.2](https://github.com/nimble-giant/ailloy/compare/v0.1.1...v0.1.2) (2026-02-15)


### Features

* add brainstorm command for structured idea analysis ([5dd7aba](https://github.com/nimble-giant/ailloy/commit/5dd7aba1efed41e0a6cb4402ab8956825e2a5e02))
* add skill for creating new ailloy templates ([f797c87](https://github.com/nimble-giant/ailloy/commit/f797c87580b6a6d36cf8f3157545f6b8b811450a))
* brainstorm skill ([2100774](https://github.com/nimble-giant/ailloy/commit/2100774e188f525826ef511f2d9642c16a1e614c))
* implement brainstorm as embedded ailloy template ([d05d21f](https://github.com/nimble-giant/ailloy/commit/d05d21fad63bc565765181eb188f702fb77d6138))
* implement dynamic build information display in cli ([9f79c2f](https://github.com/nimble-giant/ailloy/commit/9f79c2f12ed9b2c288a0b6d3101b894ae362baf8))


### Bug Fixes

* clarify brainstorm command produces reports, not implementation ([b6fa8df](https://github.com/nimble-giant/ailloy/commit/b6fa8df6315ad4d54321903e007b9e1d188707aa))
* improve error handling and assertions in plugin validator tests ([71f8c26](https://github.com/nimble-giant/ailloy/commit/71f8c26af611ee18abb50088a640842556ab566d))

## [0.1.1](https://github.com/nimble-giant/ailloy/compare/v0.1.0...v0.1.1) (2026-02-14)


### Features

* adds ci, release, and security badges ([bcfc25a](https://github.com/nimble-giant/ailloy/commit/bcfc25a62574eb1457dc26c9f6c6a6e93d9d6fb0))

## 0.1.0 (2026-02-13)


### Features

* ship it 🚀 — ailloy v0.0.0 ([0550117](https://github.com/nimble-giant/ailloy/commit/055011784e26333bbc1e2e15baf6770929698c75))

## Changelog
