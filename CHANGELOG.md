# Changelog

## [0.12.0](https://github.com/petauron/catalog/compare/v0.11.0...v0.12.0) (2026-12-29)


### ⚠ BREAKING CHANGES

* **catalog:** remove retired legacy official TUF and schema 3/5 APIs ([#323](https://github.com/petauron/catalog/issues/323))

### Features

* add ConfigField.Options and sync sites options from sites.json ([#307](https://github.com/petauron/catalog/issues/307)) ([1d6e179](https://github.com/petauron/catalog/commit/1d6e17995ad39a1330cdb1a98f84ad06a98411fe))
* **catalog:** support dual-native .vast staging for Senlun ([#324](https://github.com/petauron/catalog/issues/324)) ([6b0d9e8](https://github.com/petauron/catalog/commit/6b0d9e8b9ddd08a35b5bc2bc689c0e2c674e7847))
* **daylight:** allow zero-service static native packages and remove Daylight Caddy dependency ([#300](https://github.com/petauron/catalog/issues/300)) ([d1e4758](https://github.com/petauron/catalog/commit/d1e4758ae66568a5bd3e2db31ec8d875a349770a))
* **daylight:** slim reviewed recipe to 0.5.0[#3](https://github.com/petauron/catalog/issues/3) and verify static-only Daylight archives ([#296](https://github.com/petauron/catalog/issues/296)) ([9557364](https://github.com/petauron/catalog/commit/95573645d2a958c8a8ea3afb18548547d8ffedda))
* pin vastora consumer and declare sites config options ([#310](https://github.com/petauron/catalog/issues/310)) ([156020f](https://github.com/petauron/catalog/commit/156020f17e149f4b3a3506be3640f36e34e2a838))
* **sites:** add parallel multi-site static bundle source support ([#303](https://github.com/petauron/catalog/issues/303)) ([297d3ac](https://github.com/petauron/catalog/commit/297d3acc6ede303c8fd7809d4d652586eb194097))
* **sites:** add sites 0.1.0[#1](https://github.com/petauron/catalog/issues/1) multi-site static bundle recipe ([#305](https://github.com/petauron/catalog/issues/305)) ([84d9716](https://github.com/petauron/catalog/commit/84d9716abdd9109724269d6841247ec1ae7fb2c2))


### Bug Fixes

* **catalog:** restore Stable update checks for Vastora 0.18.0 ([#315](https://github.com/petauron/catalog/issues/315)) ([6616532](https://github.com/petauron/catalog/commit/6616532595e4b5ca8d444157cdb7f7647ca41ed0))
* check the production staging switch inside its environment ([#298](https://github.com/petauron/catalog/issues/298)) ([ca4dff3](https://github.com/petauron/catalog/commit/ca4dff3b0cf4d9d80b93977fde518755d86c62f8)), closes [#290](https://github.com/petauron/catalog/issues/290)
* keep Go 1.26 compatibility for Vastora consumers ([#308](https://github.com/petauron/catalog/issues/308)) ([e4f4204](https://github.com/petauron/catalog/commit/e4f42041839f826bc1b77c06e32e43e423465d2a))


### Code Refactoring

* **catalog:** remove retired legacy official TUF and schema 3/5 APIs ([#323](https://github.com/petauron/catalog/issues/323)) ([410c7a8](https://github.com/petauron/catalog/commit/410c7a8af8f73d06ad7951ad070bd3fc0cbe9f70))

## [0.11.0](https://github.com/petauron/catalog/compare/v0.10.0...v0.11.0) (2026-12-02)


### Features

* add content-addressed distribution ([#293](https://github.com/petauron/catalog/issues/293)) ([3cee54d](https://github.com/petauron/catalog/commit/3cee54d10f378299b5253298e730b54b745e2bdd)), closes [#290](https://github.com/petauron/catalog/issues/290)

## [0.10.0](https://github.com/petauron/catalog/compare/v0.9.0...v0.10.0) (2026-12-02)


### Features

* **catalog:** compile and validate the schema v5 directory ([#288](https://github.com/petauron/catalog/issues/288)) ([fa2fd1c](https://github.com/petauron/catalog/commit/fa2fd1ce38dd47a4e9fd776137911f8d26d4ea79))
* publish the official v5 directory with protected deployment history ([#289](https://github.com/petauron/catalog/issues/289)) ([56c95cf](https://github.com/petauron/catalog/commit/56c95cf27dee5708131a7c13c7b3e3630740b927))
* **publish:** mirror independently versioned Senlun Agent packages ([e4f1afe](https://github.com/petauron/catalog/commit/e4f1afe509775e7d5344c32b1bd8a11173a69990))
* **publish:** prepare verified official storage cutover ([aa77ae2](https://github.com/petauron/catalog/commit/aa77ae23161d14389b6fcb1a6a154dcb7e4288a4))
* **publish:** verify and mirror split Glivela packages ([b28db34](https://github.com/petauron/catalog/commit/b28db348a0718dcbbff6b3aabc5839c24bce05c4)), closes [#276](https://github.com/petauron/catalog/issues/276)
* **publish:** verify split Daylight and Caddy archives ([adbf5e2](https://github.com/petauron/catalog/commit/adbf5e20b95e0022b3160e83445b5918f1100847)), closes [#276](https://github.com/petauron/catalog/issues/276)


### Bug Fixes

* **publish:** advance an existing unified Catalog copy ([ff82fe4](https://github.com/petauron/catalog/commit/ff82fe45648b7080a4fe0a9942c8a105cd5a164b))
* **publish:** bound-parallelize historical catalog storage copy ([#284](https://github.com/petauron/catalog/issues/284)) ([2787370](https://github.com/petauron/catalog/commit/2787370aaa64ec039d82d09b17817d15d7f0bc1a))

## [0.9.0](https://github.com/petauron/catalog/compare/v0.8.0...v0.9.0) (2026-12-01)


### Features

* **catalog:** cut over Glivela controller recipe identity from meridian to glivela ([#271](https://github.com/petauron/catalog/issues/271)) ([e0fbad4](https://github.com/petauron/catalog/commit/e0fbad40a6382613d5df37903239ffd24b15f987))
* **catalog:** cut over Keeper recipe identity to cpa-usage-keeper ([#275](https://github.com/petauron/catalog/issues/275)) ([c737caa](https://github.com/petauron/catalog/commit/c737caafab006771c902ee5793d2aa80d69e3c22))
* **catalog:** reconcile stable Daylight releases ([#262](https://github.com/petauron/catalog/issues/262)) ([22e3b35](https://github.com/petauron/catalog/commit/22e3b358f6df58e40632d14f51967ae181a69003)), closes [#261](https://github.com/petauron/catalog/issues/261)
* **catalog:** support native packages with pinned dependencies ([77055c7](https://github.com/petauron/catalog/commit/77055c7a72c0420277e0ff4a372335fd937eddb9)), closes [#276](https://github.com/petauron/catalog/issues/276)
* **catalog:** verify and publish the Daylight static tree ([#263](https://github.com/petauron/catalog/issues/263)) ([2169c79](https://github.com/petauron/catalog/commit/2169c79c3dcd90cfe69b3ab3b23f4877209addd8))
* **catalog:** verify the canonical Glivela UI identity ([050f8cd](https://github.com/petauron/catalog/commit/050f8cdbe62221c68e4a87fa9c642790cb3ca47b))
* **publisher:** add optional shared-443 proxy service to glivela-agent ([#267](https://github.com/petauron/catalog/issues/267)) ([a38263e](https://github.com/petauron/catalog/commit/a38263ebdb8247512560beec1d7b9e458ffb7742))
* **publisher:** publish unified Glivela node recipe as glivela-agent ([#266](https://github.com/petauron/catalog/issues/266)) ([1d5ced5](https://github.com/petauron/catalog/commit/1d5ced5ea1d2240a43a8c8410b3c605b6744d76d))


### Bug Fixes

* **catalog:** use the common output budget for Daylight extraction ([#260](https://github.com/petauron/catalog/issues/260)) ([f5e8d3f](https://github.com/petauron/catalog/commit/f5e8d3f0af86dbd537c6415c4cb43a112a3340c9))

## [0.8.0](https://github.com/petauron/catalog/compare/v0.7.0...v0.8.0) (2026-11-29)


### Features

* **publisher:** publish the unified Glivela node recipe ([f1c90c3](https://github.com/petauron/catalog/commit/f1c90c33a989317b5fecb0992b2c40c70b82e064))
* **publish:** mirror Senlun native agent bundles to downloads.petauron.com ([#255](https://github.com/petauron/catalog/issues/255)) ([fab909b](https://github.com/petauron/catalog/commit/fab909b6cdc9856d9d586d83a0cb5855e383ec50))

## [0.7.0](https://github.com/petauron/catalog/compare/v0.6.1...v0.7.0) (2026-11-25)


### Features

* **publish:** add automatic verified publication for Glivela ([#246](https://github.com/petauron/catalog/issues/246)) ([8ee6d05](https://github.com/petauron/catalog/commit/8ee6d05cfc3694928cc48cf9757536fac081aa73))
* **publish:** add manual reconcile dispatch and off-peak cron offset ([#243](https://github.com/petauron/catalog/issues/243)) ([bf188b6](https://github.com/petauron/catalog/commit/bf188b63d92a2d7ef406264ae71ba149dae472b7))
* **publish:** add pull-only catalog reconciler with instant wakeup ([#240](https://github.com/petauron/catalog/issues/240)) ([02561d8](https://github.com/petauron/catalog/commit/02561d8f88bb8abcbd631b2a44b87193f9d477c4))


### Bug Fixes

* **catalog:** publish Glivela 0.1.0 ([#235](https://github.com/petauron/catalog/issues/235)) ([b73812f](https://github.com/petauron/catalog/commit/b73812fca832bb4f2111f58b1e311567832aba5e))
* **catalog:** publish Glivela 0.1.1 ([#244](https://github.com/petauron/catalog/issues/244)) ([333e09a](https://github.com/petauron/catalog/commit/333e09a446e227eafd97092584464e6dd5742a7d))
* **catalog:** publish Glivela startup recovery ([e232406](https://github.com/petauron/catalog/commit/e232406b610788984f9b332300e68f71e3808909))
* **catalog:** update CPA to 8.0.79 ([d9a5485](https://github.com/petauron/catalog/commit/d9a5485debaaf98de57eaf80966c1ea38609cc65))
* **check:** authenticate api.github.com artifact lookups and surface catalog-check diagnostics ([#237](https://github.com/petauron/catalog/issues/237)) ([f3ea4bd](https://github.com/petauron/catalog/commit/f3ea4bd1608c6ea3ebc36fb63e98f63832b550c8))
* **cpa:** declare trusted Tunnel client IP recipes for CPA and Keeper ([#232](https://github.com/petauron/catalog/issues/232)) ([0fde6bb](https://github.com/petauron/catalog/commit/0fde6bbae7fc9a473c1636fa0afeff2eea4951d1))

## [0.6.1](https://github.com/petauron/catalog/compare/v0.6.0...v0.6.1) (2026-11-16)


### Bug Fixes

* **catalog:** publish Glivela 0.1.0-alpha.163 ([dcb944f](https://github.com/petauron/catalog/commit/dcb944f2d8d2683cd2ba5453439edb05b201b09a))
* sign exact application version equivalences ([1a0779e](https://github.com/petauron/catalog/commit/1a0779eb909328fa6e68411bef9e0d62d26e9cce))

## [0.6.0](https://github.com/petauron/catalog/compare/v0.5.1...v0.6.0) (2026-11-16)


### Features

* publish Senlun Agent versions independently ([13e9c81](https://github.com/petauron/catalog/commit/13e9c814c6cc0b82c6555fbc08abf9660786a28d))


### Bug Fixes

* **catalog:** normalize entry recipe indentation ([245a186](https://github.com/petauron/catalog/commit/245a1869fe55828b83ffd7ae79d38a8ca8ce34af))

## [0.5.1](https://github.com/petauron/catalog/compare/v0.5.0...v0.5.1) (2026-11-16)


### Bug Fixes

* **release:** separate catalog inputs from source releases ([6a69242](https://github.com/petauron/catalog/commit/6a69242a1904902e723926a28a8b8b7485e2b7bc)), closes [#216](https://github.com/petauron/catalog/issues/216)

## [0.5.0](https://github.com/petauron/catalog/compare/v0.4.0...v0.5.0) (2026-11-15)


### Features

* add isolated client landing with Glivela alpha.120 ([#174](https://github.com/petauron/catalog/issues/174)) ([b1dda04](https://github.com/petauron/catalog/commit/b1dda046e841290deaf1b6d1c6768f6fec8c935b))
* add managed native static website recipes ([#126](https://github.com/petauron/catalog/issues/126)) ([b5b0244](https://github.com/petauron/catalog/commit/b5b0244a682853f53e46a12ae8a8301f3d621756))
* **catalog:** publish Glivela alpha.160 with scoped host TCP budgets ([#212](https://github.com/petauron/catalog/issues/212)) ([93647e3](https://github.com/petauron/catalog/commit/93647e35337815cef2943fcff59b55bb242456f8))
* **catalog:** publish Glivela alpha.161 UDP capability ([#213](https://github.com/petauron/catalog/issues/213)) ([a25b917](https://github.com/petauron/catalog/commit/a25b91712aa87ada5e875b7c6fac1e7c42cde0f9))
* **catalog:** publish Glivela alpha.162 LXC TCP buffers ([#214](https://github.com/petauron/catalog/issues/214)) ([e5cacb4](https://github.com/petauron/catalog/commit/e5cacb4fa40b3e816dff4c7b8be2512f4d9882ba))
* **catalog:** request TCP budget access only for matching native bundles ([#211](https://github.com/petauron/catalog/issues/211)) ([8ab6ae4](https://github.com/petauron/catalog/commit/8ab6ae42ce0495bc64382d8de6d6b3b62431d0a9))
* **catalog:** support portable native v2 runtimes ([#160](https://github.com/petauron/catalog/issues/160)) ([53f84d1](https://github.com/petauron/catalog/commit/53f84d1b49690a81f64010f1a235f159b89d7a0f))
* **glivela:** deliver verified native bundles over the official IPv6 origin ([#186](https://github.com/petauron/catalog/issues/186)) ([b1934d3](https://github.com/petauron/catalog/commit/b1934d37341dc8278892bc35c36e0657f283ad2e))
* **glivela:** publish alpha.138 three-hop server forwarding ([#189](https://github.com/petauron/catalog/issues/189)) ([41961a5](https://github.com/petauron/catalog/commit/41961a5f9614ca88889098dfb8f619c78816834c))
* **glivela:** publish controller and native node handover recipes ([#57](https://github.com/petauron/catalog/issues/57)) ([9a61154](https://github.com/petauron/catalog/commit/9a611542b9afa793612ed2310c50155e127bc626))
* prepare Daylight shared Caddy content recipes ([#139](https://github.com/petauron/catalog/issues/139)) ([6766a7a](https://github.com/petauron/catalog/commit/6766a7afcfe05849c67204d304e3d90360a2dbea))
* prepare verified iperf3 node recipes ([c41fed6](https://github.com/petauron/catalog/commit/c41fed6206cf5b09c780813568950b8a0e171ac9))
* publish Daylight 0.2.0 shared Caddy recipes ([#140](https://github.com/petauron/catalog/issues/140)) ([2a87700](https://github.com/petauron/catalog/commit/2a877008846eccc2874d18c00fe2abd2baf96152))
* publish Glivela alpha.83 managed TLS origins ([#127](https://github.com/petauron/catalog/issues/127)) ([1d88f1b](https://github.com/petauron/catalog/commit/1d88f1bcb3f5d8685fcebdcdfe2ad28159a4566a))
* publish Glivela alpha.87 dual-role node profile ([#130](https://github.com/petauron/catalog/issues/130)) ([909c1d8](https://github.com/petauron/catalog/commit/909c1d8f0ecd1154c5d249240ff27e2d966dbcdf))
* publish Glivela alpha.96 speed layout ([#141](https://github.com/petauron/catalog/issues/141)) ([7f0e217](https://github.com/petauron/catalog/commit/7f0e217e74313796cfb230c7fce7e3da5ffc221c))
* publish independent Daylight 0.1.0 website packages ([#133](https://github.com/petauron/catalog/issues/133)) ([57bcf81](https://github.com/petauron/catalog/commit/57bcf814097b2878930d68d659619bce380c60b4))
* publish Senlun package identities ([08f8876](https://github.com/petauron/catalog/commit/08f8876c4a1b1b2ce46a8c2882bf8c323cbae540))
* publish single-instance V4/V6 exits with Glivela alpha.121 ([#175](https://github.com/petauron/catalog/issues/175)) ([b3fe392](https://github.com/petauron/catalog/commit/b3fe39292a512701df3335bafd8d37bcbebcc865))
* reserve isolated companion resources for native roles ([#167](https://github.com/petauron/catalog/issues/167)) ([4acf62f](https://github.com/petauron/catalog/commit/4acf62f0847252c515c35c00ba4abba1c4359e9e))
* **runtime:** declare readable native services and unified Glivela nodes ([736a826](https://github.com/petauron/catalog/commit/736a826713876e6a43b51290c029f8649bb3fdba))
* verify Senlun releases and migrate new catalog recipes ([#113](https://github.com/petauron/catalog/issues/113)) ([5bd89e6](https://github.com/petauron/catalog/commit/5bd89e68d1885276129f607c24fd026c305bc68d))


### Bug Fixes

* adapt Senlun Agent to the owned native recipe ([#149](https://github.com/petauron/catalog/issues/149)) ([8a07a48](https://github.com/petauron/catalog/commit/8a07a48a7750bfa7a02e3a9bf2e29d1b9a72dfbe))
* advance Glivela to alpha.118 ([7d5c02e](https://github.com/petauron/catalog/commit/7d5c02e5a002c529c12ab2a90dd4e6431038e16c))
* advance Glivela to alpha.119 ([2b54ca8](https://github.com/petauron/catalog/commit/2b54ca8003eebbb3cceaf0cfbd9ca90ba719abec))
* bound catalog ledger confirmation and prepare reviewed release handoff ([4343228](https://github.com/petauron/catalog/commit/434322859b64dcae1fdf298afc04192fa8fa8ed5))
* **catalog:** bind managed Glivela panel credentials ([#102](https://github.com/petauron/catalog/issues/102)) ([3c8d0d5](https://github.com/petauron/catalog/commit/3c8d0d5b189cb8f74432ceae44c4f3ec21461965))
* **catalog:** deliver Glivela alpha.110 initial target recovery ([#161](https://github.com/petauron/catalog/issues/161)) ([d81d92e](https://github.com/petauron/catalog/commit/d81d92ed5b8ce0641ba8f56a08f048e99150ad37))
* **catalog:** deliver Glivela network-preserving enrollment update ([f96bb32](https://github.com/petauron/catalog/commit/f96bb321b8d1528498bbee79966c54d9ae44a19c))
* **catalog:** deliver Glivela subscription presentation ([795a47c](https://github.com/petauron/catalog/commit/795a47ce9083bd0a57f1e3b6178ae40251c329d2))
* **catalog:** deliver IPv6-only entry DNS release ([#163](https://github.com/petauron/catalog/issues/163)) ([d91c7d2](https://github.com/petauron/catalog/commit/d91c7d26bd475f5c9a2b5042996f7cf8e870701d))
* **catalog:** emit canonical publication timestamps ([#82](https://github.com/petauron/catalog/issues/82)) ([fc5af12](https://github.com/petauron/catalog/commit/fc5af12f0ad8a87eb82061ce028b621d20e4e024))
* **catalog:** pin Glivela alpha.58 route latency release ([#94](https://github.com/petauron/catalog/issues/94)) ([43be272](https://github.com/petauron/catalog/commit/43be272f975b7415969bd32c211ecb5eae391bb6))
* **catalog:** publish bounded Glivela health recovery release ([#62](https://github.com/petauron/catalog/issues/62)) ([f7fcba5](https://github.com/petauron/catalog/commit/f7fcba5d4c9d5e6950d98bc47279b27d0b835de2))
* **catalog:** publish coordinated Glivela alpha.65 update ([#101](https://github.com/petauron/catalog/issues/101)) ([1fc3fd4](https://github.com/petauron/catalog/commit/1fc3fd46f0eeb716f6337ca16e0a5d662a2b1ad1))
* **catalog:** publish Glivela alpha.107 handover repair ([b670b47](https://github.com/petauron/catalog/commit/b670b47743f2ae1c4b6c760036172e56ec1a060a))
* **catalog:** publish Glivela alpha.108 startup recovery ([#158](https://github.com/petauron/catalog/issues/158)) ([5dc554d](https://github.com/petauron/catalog/commit/5dc554d60da11d79e2bb314acdc5bfd42b5ff8f3))
* **catalog:** publish Glivela alpha.109 endpoint activation ([#159](https://github.com/petauron/catalog/issues/159)) ([bdc8b17](https://github.com/petauron/catalog/commit/bdc8b17e0123cfbb092ead536ae6890377263744))
* **catalog:** publish Glivela alpha.117 userspace control transport ([#170](https://github.com/petauron/catalog/issues/170)) ([3aaab49](https://github.com/petauron/catalog/commit/3aaab49b1a9e12650343f9ae10f4e381ef0c0afa))
* **catalog:** publish Glivela alpha.150 withdrawn-route cleanup ([#202](https://github.com/petauron/catalog/issues/202)) ([4b9ba55](https://github.com/petauron/catalog/commit/4b9ba553143e4c57e5c8454e5bbdd579db363e52))
* **catalog:** publish Glivela alpha.151 ledger-only deletion ([#203](https://github.com/petauron/catalog/issues/203)) ([a7287ba](https://github.com/petauron/catalog/commit/a7287ba3884505a8bb7ce1d8199e5a784c4c811f))
* **catalog:** publish Glivela alpha.152 independent server resources ([#204](https://github.com/petauron/catalog/issues/204)) ([e5ad401](https://github.com/petauron/catalog/commit/e5ad401e9ddd69ef14e516ef162ad82b9b644897))
* **catalog:** publish Glivela alpha.153 native ownership migration ([#205](https://github.com/petauron/catalog/issues/205)) ([98fe2af](https://github.com/petauron/catalog/commit/98fe2af3844956cf123c1f54a8d8bd835a6f2757))
* **catalog:** publish Glivela alpha.154 backup and current names ([#206](https://github.com/petauron/catalog/issues/206)) ([3efb794](https://github.com/petauron/catalog/commit/3efb794b9a154c9c9a2aafca101f56bab23fe074))
* **catalog:** publish Glivela alpha.155 public 443 ingress ([#207](https://github.com/petauron/catalog/issues/207)) ([d120b08](https://github.com/petauron/catalog/commit/d120b0899912103b78cde273770de1316b7d142d))
* **catalog:** publish Glivela alpha.157 returned entry cleanup ([#208](https://github.com/petauron/catalog/issues/208)) ([c189f69](https://github.com/petauron/catalog/commit/c189f698b8749bc153d04e8eddedd04cebf0c383))
* **catalog:** publish Glivela alpha.159 ledger optimization ([#210](https://github.com/petauron/catalog/issues/210)) ([338a9d7](https://github.com/petauron/catalog/commit/338a9d7fe1be3402e8325b1a80df2d4a977fff77))
* **catalog:** publish Glivela alpha.27 receipt freshness fix ([b9cdc23](https://github.com/petauron/catalog/commit/b9cdc2349abd085ff757e8aedde997dfd2f02008))
* **catalog:** publish Glivela alpha.33 mount-order repair ([#69](https://github.com/petauron/catalog/issues/69)) ([fdd1db8](https://github.com/petauron/catalog/commit/fdd1db864624c35280f7241afda844103194a239))
* **catalog:** publish Glivela alpha.35 domain target validation ([#70](https://github.com/petauron/catalog/issues/70)) ([082bad3](https://github.com/petauron/catalog/commit/082bad311594544d361343b13d74066623a9d0c2))
* **catalog:** publish Glivela alpha.36 resolver compatibility ([#71](https://github.com/petauron/catalog/issues/71)) ([8518ff0](https://github.com/petauron/catalog/commit/8518ff0178b1c89400ba0fc482058799c0fe91b2))
* **catalog:** publish Glivela alpha.40 temporary availability ([59fd8ca](https://github.com/petauron/catalog/commit/59fd8cab1a171606393042fd7e1b43b721455dbf))
* **catalog:** publish Glivela alpha.41 private SS2022 transport ([#76](https://github.com/petauron/catalog/issues/76)) ([d56a4c5](https://github.com/petauron/catalog/commit/d56a4c550c58f74f529f9060cd34fd358b3032d8))
* **catalog:** publish Glivela alpha.59 compact chain names ([#95](https://github.com/petauron/catalog/issues/95)) ([83e10a0](https://github.com/petauron/catalog/commit/83e10a0aaa43b0771c2ad8237612172de085ce16))
* **catalog:** publish Glivela alpha.60 entry recovery ([#96](https://github.com/petauron/catalog/issues/96)) ([a20a4db](https://github.com/petauron/catalog/commit/a20a4db275a215d8afdcca6d953bd4939bad8ff4))
* **catalog:** publish Glivela alpha.61 link speed tests ([#97](https://github.com/petauron/catalog/issues/97)) ([47568d5](https://github.com/petauron/catalog/commit/47568d5da490188b33007ea9c8faa97e8f79c2c5))
* **catalog:** publish Glivela alpha.62 with Xray 26.10.21 ([#98](https://github.com/petauron/catalog/issues/98)) ([d40ab9f](https://github.com/petauron/catalog/commit/d40ab9fa519487bebdbc4be03316148f13d7a1cf))
* **catalog:** publish Glivela alpha.63 with JSON worker credentials ([#99](https://github.com/petauron/catalog/issues/99)) ([0f356b5](https://github.com/petauron/catalog/commit/0f356b55e5593f7012341fbac20498ef485298cf))
* **catalog:** publish Glivela alpha.64 REALITY subscriptions ([#100](https://github.com/petauron/catalog/issues/100)) ([06c50d3](https://github.com/petauron/catalog/commit/06c50d3062c0e2b7853d0430b6896f72f1523527))
* **catalog:** publish Glivela alpha.76 ([c169274](https://github.com/petauron/catalog/commit/c1692749692359870d98c512a95a4c8e4d20f626))
* **catalog:** publish Glivela alpha.80 ([8aed0ef](https://github.com/petauron/catalog/commit/8aed0ef04b07be0cb939b913ab13d81a94a5e3b7))
* **catalog:** publish Glivela alpha.81 ([216b161](https://github.com/petauron/catalog/commit/216b161173c9342404c210d37096086e77fe7945))
* **catalog:** publish Glivela alpha.82 ([1f0fcd5](https://github.com/petauron/catalog/commit/1f0fcd5342402b2bec117d0572f192fdc8d28c3d))
* **catalog:** publish Glivela alpha66 panel contrast fix ([#103](https://github.com/petauron/catalog/issues/103)) ([ab25a07](https://github.com/petauron/catalog/commit/ab25a0784fc987f424311e26eb7e4b2766483045))
* **catalog:** publish Glivela alpha67 task workspace UI ([189f3cd](https://github.com/petauron/catalog/commit/189f3cd970319cb5fa85670d40a295002b19de27))
* **catalog:** publish Glivela alpha68 host name fix ([b98d5a3](https://github.com/petauron/catalog/commit/b98d5a3a0b204dc52697cbb2af2e2d7810bf97e6))
* **catalog:** publish Glivela alpha69 host identity mapping ([a32621a](https://github.com/petauron/catalog/commit/a32621a4c0663cd71af2b7d93867d9c1aec4cfbb))
* **catalog:** publish Glivela alpha70 subscription continuity ([7cc6209](https://github.com/petauron/catalog/commit/7cc620989cb324d7f62af0e93835f88494a9bb82))
* **catalog:** publish Glivela alpha71 responsive panel ([#108](https://github.com/petauron/catalog/issues/108)) ([1d3ba4b](https://github.com/petauron/catalog/commit/1d3ba4b4169db1c8bad6b7667ff19ca02035e448))
* **catalog:** publish Glivela alpha72 independent diagnostics ([c62e32c](https://github.com/petauron/catalog/commit/c62e32ceac0e5276436424e9d2eba9893c214cd6))
* **catalog:** publish Glivela alpha73 entry diagnostics ([08a1a5d](https://github.com/petauron/catalog/commit/08a1a5d2952d2430bcd2a562b48b58114ba086a8))
* **catalog:** publish Glivela alpha74 startup recovery ([#111](https://github.com/petauron/catalog/issues/111)) ([2465c42](https://github.com/petauron/catalog/commit/2465c428daa2f459a4d6b2b881b2421e4fa97d45))
* **catalog:** publish Glivela alpha75 pending recovery ([#112](https://github.com/petauron/catalog/issues/112)) ([f02e7de](https://github.com/petauron/catalog/commit/f02e7de9e7979844e633ebf81310c5add4b2886b))
* **catalog:** publish reviewed Glivela alpha.125 identity fix ([8531b68](https://github.com/petauron/catalog/commit/8531b6875aa5b13c9628ec20fe028abafe95468e))
* **catalog:** simplify Senlun display name ([6927c66](https://github.com/petauron/catalog/commit/6927c66d8c6b49172ca150e788ffde00cd915791))
* **catalog:** update Telegram Bot to alpha.5 ([#59](https://github.com/petauron/catalog/issues/59)) ([6e3ef0c](https://github.com/petauron/catalog/commit/6e3ef0cf06cbdadc889e3494c402b08e6227fda7))
* **catalog:** update Telegram Bot to alpha.6 ([#60](https://github.com/petauron/catalog/issues/60)) ([2a78227](https://github.com/petauron/catalog/commit/2a78227cee8798365db2eb34da6e0dcf12035f48))
* **catalog:** 更新 Glivela alpha.106 发布坐标 ([7657733](https://github.com/petauron/catalog/commit/7657733b0bb2fbab2a1842da8746723e9707554b))
* **catalog:** 更新 Telegram Bot 至 alpha.7 ([a364f6e](https://github.com/petauron/catalog/commit/a364f6edb93e765eb53d834487850a97a501ed40))
* **glivela:** deliver independent ingress resource provisioning ([#195](https://github.com/petauron/catalog/issues/195)) ([bc44a3f](https://github.com/petauron/catalog/commit/bc44a3f695994c6a05bc9e8c5f2a2d080a2b3a96))
* **glivela:** deliver IPv6 landing policy cleanup release ([#194](https://github.com/petauron/catalog/issues/194)) ([51ace8b](https://github.com/petauron/catalog/commit/51ace8bc3b4ca59f2711b913f447a8a673ae1507))
* **glivela:** publish alpha.137 startup identity retry ([#188](https://github.com/petauron/catalog/issues/188)) ([208f057](https://github.com/petauron/catalog/commit/208f057f4466c09190f871fca0f70ad91cd45f71))
* **glivela:** publish alpha.26 migration-capable packages ([ed4adfa](https://github.com/petauron/catalog/commit/ed4adfa9ce4a2e05cd71a0d358447215ea8f24d7))
* **glivela:** publish alpha.42 retained policy digest fix ([#77](https://github.com/petauron/catalog/issues/77)) ([231086f](https://github.com/petauron/catalog/commit/231086ffd468d91be78643e0019a7e0632504d65))
* **glivela:** publish alpha.43 recovery compatibility ([#78](https://github.com/petauron/catalog/issues/78)) ([128c5b6](https://github.com/petauron/catalog/commit/128c5b68ad9a92398ab9310e7041d0a27b67d909))
* **glivela:** publish bound routes with verified IPv6 native delivery ([#187](https://github.com/petauron/catalog/issues/187)) ([f1086b6](https://github.com/petauron/catalog/commit/f1086b65ceea4578cf527607ecef065f3dd36b84))
* **glivela:** publish destination-port gate isolation in alpha.139 ([a2fdf58](https://github.com/petauron/catalog/commit/a2fdf5890834b5af3e2be06f88445177d6e6b079))
* **glivela:** publish enrolled SS2022 forwarding support ([#184](https://github.com/petauron/catalog/issues/184)) ([df8ddfc](https://github.com/petauron/catalog/commit/df8ddfcd832bdbde0cc1b880be562851679b9533))
* **glivela:** publish IPv6 entry peer validation ([#185](https://github.com/petauron/catalog/issues/185)) ([87feef9](https://github.com/petauron/catalog/commit/87feef95541b7705e6ff5222db10dde9f2801a98))
* keep reviewed Glivela brand baseline in release handoff ([3d0e4f9](https://github.com/petauron/catalog/commit/3d0e4f93d21a2dc8501d9177c48a27040561d53c))
* **keeper:** run the official application as its image user ([633588d](https://github.com/petauron/catalog/commit/633588dd576a437dd844be17c95f103e914c824b))
* pin Glivela alpha.56 subscription name compatibility ([#92](https://github.com/petauron/catalog/issues/92)) ([ec51b64](https://github.com/petauron/catalog/commit/ec51b647dea6ccf21228e2a28721f4ae1a7c6c79))
* pin reviewed Glivela alpha.55 performance release ([#91](https://github.com/petauron/catalog/issues/91)) ([4213e5c](https://github.com/petauron/catalog/commit/4213e5cec6dd0a781250a1d1b5249c17ed7cad43))
* publish Glivela alpha.100 subscription ordering ([#145](https://github.com/petauron/catalog/issues/145)) ([aaa066d](https://github.com/petauron/catalog/commit/aaa066d9243096e8154237f7e1d762314a63e6c8))
* publish Glivela alpha.101 controller recovery ([#146](https://github.com/petauron/catalog/issues/146)) ([6fb3df8](https://github.com/petauron/catalog/commit/6fb3df8164b494b8679bdc3d5c147899d762fc0d))
* publish Glivela alpha.102 path MTU controls ([#147](https://github.com/petauron/catalog/issues/147)) ([1aab970](https://github.com/petauron/catalog/commit/1aab97024a4848bfcca71740b8bf104103a84553))
* publish Glivela alpha.116 landing subscription labels ([#168](https://github.com/petauron/catalog/issues/168)) ([717eb8a](https://github.com/petauron/catalog/commit/717eb8ae6e98246e2126e5c9c65f49ff90c03d9e))
* publish Glivela alpha.122 startup recovery ([#176](https://github.com/petauron/catalog/issues/176)) ([d5b39bb](https://github.com/petauron/catalog/commit/d5b39bb9473cf1de145e2b1572e460b0ad710909))
* publish Glivela alpha.123 public SS2022 server forwarding ([#177](https://github.com/petauron/catalog/issues/177)) ([4569b19](https://github.com/petauron/catalog/commit/4569b19fd4529940abdc37a25d49db8317688510))
* publish Glivela alpha.140 Taiwan flag and role staging ([#191](https://github.com/petauron/catalog/issues/191)) ([73452bd](https://github.com/petauron/catalog/commit/73452bde357fe396a50533d86f52f882417bc839))
* publish Glivela alpha.141 private client links ([#192](https://github.com/petauron/catalog/issues/192)) ([10b2274](https://github.com/petauron/catalog/commit/10b22741a9539b2c1035dbe0821706060437c1b8))
* publish Glivela alpha.142 UDP capability alignment ([#193](https://github.com/petauron/catalog/issues/193)) ([babdef9](https://github.com/petauron/catalog/commit/babdef99b3f702adb237db0dd7a838a7483c08d4))
* publish Glivela alpha.144 bounded startup probes ([#196](https://github.com/petauron/catalog/issues/196)) ([b96f442](https://github.com/petauron/catalog/commit/b96f442ef114db138d16ffa45d09c94926b335ab))
* publish Glivela alpha.145 subscription profiles ([#197](https://github.com/petauron/catalog/issues/197)) ([1e70f53](https://github.com/petauron/catalog/commit/1e70f53747357bab40f67456e86c929d7db4bfdc))
* publish Glivela alpha.146 native Shadowrocket profile ([#198](https://github.com/petauron/catalog/issues/198)) ([ff14d49](https://github.com/petauron/catalog/commit/ff14d49c801e23842670a527fe799f7f23d0f8f0))
* publish Glivela alpha.147 native Shadowrocket nodes ([#199](https://github.com/petauron/catalog/issues/199)) ([b780bed](https://github.com/petauron/catalog/commit/b780bed38cf5ae9f2f8553909aad882f62846e19))
* publish Glivela alpha.148 peer startup recovery ([#200](https://github.com/petauron/catalog/issues/200)) ([342d91a](https://github.com/petauron/catalog/commit/342d91af53c3a63dbc98f7361ae91b4e91f5f936))
* publish Glivela alpha.149 dedicated private server forwarding ([#201](https://github.com/petauron/catalog/issues/201)) ([9f80c39](https://github.com/petauron/catalog/commit/9f80c39fd5a8f73a9ff4ea27d3f0d2bd54e62144))
* publish Glivela alpha.29 historical health loading ([#63](https://github.com/petauron/catalog/issues/63)) ([880442a](https://github.com/petauron/catalog/commit/880442abda86b916c299bf0f460cd9a3d352a12c))
* publish Glivela alpha.30 retained quota enforcement ([#64](https://github.com/petauron/catalog/issues/64)) ([870e1a1](https://github.com/petauron/catalog/commit/870e1a15e65425ecde06438f62cb67127cc9ebec))
* publish Glivela alpha.37 existing DNS compatibility ([bc474f8](https://github.com/petauron/catalog/commit/bc474f8b4276210ddcae7a238229a7181852b2ad))
* publish Glivela alpha.38 native handover recovery ([#73](https://github.com/petauron/catalog/issues/73)) ([08005f7](https://github.com/petauron/catalog/commit/08005f74577dd06ffb9abe9a5933c51b63ec100b))
* publish Glivela alpha.39 retained landing handover ([#74](https://github.com/petauron/catalog/issues/74)) ([11e41fd](https://github.com/petauron/catalog/commit/11e41fdba6a85e9dceb675c4f7e4c6d4a958f9a9))
* publish Glivela alpha.44 live maintenance release ([#79](https://github.com/petauron/catalog/issues/79)) ([6bd7a69](https://github.com/petauron/catalog/commit/6bd7a69cfe6cc7d00ffecf43b53a0824c05c22ae))
* publish Glivela alpha.45 public transport release ([#80](https://github.com/petauron/catalog/issues/80)) ([389ffd7](https://github.com/petauron/catalog/commit/389ffd71079b7571427fac4c4b988cde09700035))
* publish Glivela alpha.46 native IPv6 entry release ([#81](https://github.com/petauron/catalog/issues/81)) ([11c228f](https://github.com/petauron/catalog/commit/11c228fa2cd2ab40610d623c89f13be94757e3e6))
* publish Glivela alpha.47 firewall compatibility ([#83](https://github.com/petauron/catalog/issues/83)) ([a05df25](https://github.com/petauron/catalog/commit/a05df25a283f6dcc7ec741224e0872613724fda7))
* publish Glivela alpha.48 startup-only readiness ([#84](https://github.com/petauron/catalog/issues/84)) ([937b9c6](https://github.com/petauron/catalog/commit/937b9c69565478d8fa15417a2e89d70db8106e33))
* publish Glivela alpha.49 native startup warmup ([#85](https://github.com/petauron/catalog/issues/85)) ([188ccb4](https://github.com/petauron/catalog/commit/188ccb4c5c1ee2f8ccb19a1952766daa38fb4fa7))
* publish Glivela alpha.51 native idle CPU optimization ([#86](https://github.com/petauron/catalog/issues/86)) ([9af686a](https://github.com/petauron/catalog/commit/9af686afba75da6a0ea31a645775398a92a04bca))
* publish Glivela alpha.52 controller handover recipe ([#87](https://github.com/petauron/catalog/issues/87)) ([28bd590](https://github.com/petauron/catalog/commit/28bd590f5c6527ce17c2ee69209e871e7fc995ce))
* publish Glivela alpha.53 maintenance warmup repair ([#88](https://github.com/petauron/catalog/issues/88)) ([d3456a8](https://github.com/petauron/catalog/commit/d3456a83d7c3753614f8564f31aca431be428ca7))
* publish Glivela alpha.54 client-chain subscription ([#89](https://github.com/petauron/catalog/issues/89)) ([a9ab8bc](https://github.com/petauron/catalog/commit/a9ab8bcebd5c71f972760a1f546bca7fae9f0075))
* publish Glivela alpha.57 readable subscription names ([#93](https://github.com/petauron/catalog/issues/93)) ([86b34b9](https://github.com/petauron/catalog/commit/86b34b91367e70bc3b11e2824910c35cae504c48))
* publish Glivela alpha.79 ([566bc8e](https://github.com/petauron/catalog/commit/566bc8e740653c852f7a920f224ff08fba5cf8a4))
* publish Glivela alpha.84 public egress policy ([#128](https://github.com/petauron/catalog/issues/128)) ([653e2a9](https://github.com/petauron/catalog/commit/653e2a911f241312bae8ba69745e56e2725c8fc7))
* publish Glivela alpha.85 nft readback fix ([#129](https://github.com/petauron/catalog/issues/129)) ([02087ab](https://github.com/petauron/catalog/commit/02087ab58f88f269cf1d8a2eb8a1f989cb66f2a3))
* publish Glivela alpha.88 subscription naming correction ([#131](https://github.com/petauron/catalog/issues/131)) ([8838538](https://github.com/petauron/catalog/commit/8838538bf27cf8668f86c9c1ada29469276c7438))
* publish Glivela alpha.93 node overview ([#137](https://github.com/petauron/catalog/issues/137)) ([a0e79f3](https://github.com/petauron/catalog/commit/a0e79f39e9112567099b4c7770d9458a8fcae5fa))
* publish Glivela alpha.94 single-row overview ([#138](https://github.com/petauron/catalog/issues/138)) ([0076a40](https://github.com/petauron/catalog/commit/0076a40d62ad13722d40932b4b00563779f03883))
* publish Glivela alpha.97 entry startup isolation ([2ae06c4](https://github.com/petauron/catalog/commit/2ae06c464a3c3146a484399a2b79d15d463d3c39))
* publish Glivela alpha.99 shared client landing release ([#144](https://github.com/petauron/catalog/issues/144)) ([56c57f1](https://github.com/petauron/catalog/commit/56c57f1171e4331b41ba636195ed7463d3ca3854))
* publish reviewed Glivela alpha.113 coordinates ([482c9f2](https://github.com/petauron/catalog/commit/482c9f2ef6896ddd9f9b3bd4e6841edb31f1d4c9))
* publish reviewed Glivela alpha.115 coordinates ([#165](https://github.com/petauron/catalog/issues/165)) ([df2de82](https://github.com/petauron/catalog/commit/df2de820159b9af9f4ce1d61fa0120fdb5c7d86c))
* publish verified Glivela alpha.31 handover repair ([#66](https://github.com/petauron/catalog/issues/66)) ([ce557d2](https://github.com/petauron/catalog/commit/ce557d209d053dcf8d2849f58397253876242bcd))
* publish verified Glivela alpha.32 handover compatibility ([#68](https://github.com/petauron/catalog/issues/68)) ([6e67aa8](https://github.com/petauron/catalog/commit/6e67aa8a3f75281505fca30274a16cbf5524bd22))
* **recipes:** enable portable Alpine entry and monitoring installs ([#169](https://github.com/petauron/catalog/issues/169)) ([8eb33c0](https://github.com/petauron/catalog/commit/8eb33c02df8e8490eda76dc4733efdf962b94e5d))
* **senlun:** allow explicit no-TUN management proxy ([#171](https://github.com/petauron/catalog/issues/171)) ([846a882](https://github.com/petauron/catalog/commit/846a8826b64c38ae8edbe54d74d1f5dd1d21eb6d))
* **senlun:** declare ICMP permission in the native probe recipe ([#150](https://github.com/petauron/catalog/issues/150)) ([54a76e2](https://github.com/petauron/catalog/commit/54a76e2462421a3f2fb288476d087d655c96c32d))
* **senlun:** keep the ICMP recipe compatible with existing Centers ([#151](https://github.com/petauron/catalog/issues/151)) ([f5d076e](https://github.com/petauron/catalog/commit/f5d076ebc9df90354a685e5a07d6ee6838e9e45e))
* update Glivela alpha.104 catalog ([483bec3](https://github.com/petauron/catalog/commit/483bec3e4de18514ca2cdb73d45aa97385547e19))
* update Glivela to alpha.77 ([74cfa77](https://github.com/petauron/catalog/commit/74cfa7714a52c07f1785296bab0247c45cb8ad65))
* update Glivela to alpha.78 ([4dab231](https://github.com/petauron/catalog/commit/4dab2314dc05c356e40e5723da5dfb471e51c737))
* update Glivela to alpha.90 ([690ef19](https://github.com/petauron/catalog/commit/690ef197bd4db929432ab99bbb33edda9af80e53))
* update Glivela to alpha.91 ([aa91a20](https://github.com/petauron/catalog/commit/aa91a203aa51c68cc14e90595b979fd27321fd4c))
* update Glivela to alpha.92 ([6956916](https://github.com/petauron/catalog/commit/6956916ac1e18b59eabbe73ce1ae129bb8a582c2))
* verify GitHub release assets through their official API ([#166](https://github.com/petauron/catalog/issues/166)) ([3ca7aa8](https://github.com/petauron/catalog/commit/3ca7aa876ed5978ab164539a616f963bdc00e610))
* 同步 Glivela alpha.89 ([7fcee07](https://github.com/petauron/catalog/commit/7fcee077791fb5beef12baafdaed45cc46a2c23f))

## [0.4.0](https://github.com/petauron/catalog/compare/v0.3.2...v0.4.0) (2026-10-19)


### Features

* **catalog:** declare Docker controller and generic TCP forwarding ([10d7ff4](https://github.com/petauron/catalog/commit/10d7ff40bc13a645103fa3b36ac0e292edeb8d6a))
* **runtime:** declare owned native services and Glivela runtime roles ([a307407](https://github.com/petauron/catalog/commit/a3074074177910d5a1b4a86b454017ca62c2f154))

## [0.3.2](https://github.com/petauron/catalog/compare/v0.3.1...v0.3.2) (2026-10-18)


### Bug Fixes

* **catalog:** honor Glivela reviewed platform source pin ([#47](https://github.com/petauron/catalog/issues/47)) ([aa96f0f](https://github.com/petauron/catalog/commit/aa96f0f0251dcc450b2f2adc725d4db0b0589aec))
* **catalog:** make Senulun enrollment administrator configured ([5041c64](https://github.com/petauron/catalog/commit/5041c642661aabe04d98ab93b5b79c8e079d27b0))
* **catalog:** preserve accepted Senulun runtime in reviewed publications ([#49](https://github.com/petauron/catalog/issues/49)) ([371f800](https://github.com/petauron/catalog/commit/371f800d4ee334c7e868be3edc64685c6f9b105e))
* **catalog:** publish canonical Glivela alpha.22 bundle ([#45](https://github.com/petauron/catalog/issues/45)) ([740eee7](https://github.com/petauron/catalog/commit/740eee7321b21766826b1d0ed26c85d72f44ed79))
* **catalog:** publish Glivela SSE latency recovery UI ([#48](https://github.com/petauron/catalog/issues/48)) ([54e5fad](https://github.com/petauron/catalog/commit/54e5fad69851725586fd0ac18429247f318a90bc))
* **catalog:** publish independent Glivela alpha.24 UI ([#50](https://github.com/petauron/catalog/issues/50)) ([c5b9b02](https://github.com/petauron/catalog/commit/c5b9b02ca7ea97afd9c07b27ef983ddcbf8a2318))

## [0.3.1](https://github.com/petauron/catalog/compare/v0.3.0...v0.3.1) (2026-10-17)


### Bug Fixes

* **catalog:** adopt Senulun runtime and versioned Glivela UI names ([#44](https://github.com/petauron/catalog/issues/44)) ([e8cb384](https://github.com/petauron/catalog/commit/e8cb384a338b987b5f8d78e8029ee612b4c4ec25))
* **catalog:** deliver Glivela alpha.20 with complete dialog styles ([#42](https://github.com/petauron/catalog/issues/42)) ([e241b2e](https://github.com/petauron/catalog/commit/e241b2ee4834e2fe14497f34a3d907b028f6fb9c))
* **catalog:** deliver Glivela alpha.21 sorting and scrolling fixes ([#43](https://github.com/petauron/catalog/issues/43)) ([68910ca](https://github.com/petauron/catalog/commit/68910ca3bc5c64e168e2b67ff43d459357d7f68e))
* **catalog:** publish reviewed Glivela alpha.16 UI ([b024d90](https://github.com/petauron/catalog/commit/b024d90af1819df0426be599bfb3c15e4260eb8e))
* **catalog:** publish Telegram Bot source-quality alpha.4 ([#37](https://github.com/petauron/catalog/issues/37)) ([6114b34](https://github.com/petauron/catalog/commit/6114b34b5a28313c08dc35ff7b394bcd8d3ef12e))
* **catalog:** update Glivela to alpha.19 ([a48ae4e](https://github.com/petauron/catalog/commit/a48ae4e69bddfcfcd62a8ac4ff6788ad4e556d60))
* **catalog:** version Glivela UI names without rewriting signed history ([a896f24](https://github.com/petauron/catalog/commit/a896f24d7577f517901e22a81da87e0f53b1b10f))
* **cpa:** retain management panel across container upgrades ([f90e4dc](https://github.com/petauron/catalog/commit/f90e4dc17deed97c9e923abd4707e442978ef20f))
* **cpa:** upgrade to v8 and disable independent panel updates ([bf43967](https://github.com/petauron/catalog/commit/bf4396775cfce0eea74e2cc6575d09100a063817))
* publish official-Xray Glivela alpha.17 workspace ([0fcd6b2](https://github.com/petauron/catalog/commit/0fcd6b25fdd87011acfdc4088af2d1ae17043b4b))
* **senulun:** materialize canonical runtime recipes for verified releases ([85250d1](https://github.com/petauron/catalog/commit/85250d1547c5598b3731aa11bc2b60d37eca463e))

## [0.3.0](https://github.com/petauron/catalog/compare/v0.2.0...v0.3.0) (2026-10-12)


### Features

* add Telegram Bot managed application ([#27](https://github.com/petauron/catalog/issues/27)) ([a3f9096](https://github.com/petauron/catalog/commit/a3f9096afd41f6637bc40964975e1ebbdf53e1f8))
* **catalog:** publish Meridian link tests alpha.6 ([#13](https://github.com/petauron/catalog/issues/13)) ([198b950](https://github.com/petauron/catalog/commit/198b950cef2282035f85db4bd2bd08a4da4ccb77))
* **catalog:** publish Meridian selection UI alpha.9 ([#16](https://github.com/petauron/catalog/issues/16)) ([e2eb4f2](https://github.com/petauron/catalog/commit/e2eb4f26bdb0a9613d6b1bf25184c1433fdb269e))
* **catalog:** publish Meridian traffic UI alpha.14 ([#22](https://github.com/petauron/catalog/issues/22)) ([87c4ba2](https://github.com/petauron/catalog/commit/87c4ba2ba0ebbe33c78d2aaea7f7ce1dac8f50f3))
* prepare schema 4 publication for Vastora runtime ([#23](https://github.com/petauron/catalog/issues/23)) ([56c2215](https://github.com/petauron/catalog/commit/56c22150cef6ab6f8e5ad9d562ae2df1365a3da3))
* publish Glivela and Senulun metadata under stable app identities ([#31](https://github.com/petauron/catalog/issues/31)) ([1f02dff](https://github.com/petauron/catalog/commit/1f02dfff35f36bbcad68187ece3f98ca6930cf71))
* publish Meridian landing suffix UI alpha.15 ([#25](https://github.com/petauron/catalog/issues/25)) ([b61a2a6](https://github.com/petauron/catalog/commit/b61a2a67e77a3c4384e724aa48e25deb7c9842b2))


### Bug Fixes

* advance active Meridian recipe to alpha.15 ([#26](https://github.com/petauron/catalog/issues/26)) ([9362983](https://github.com/petauron/catalog/commit/93629836fc7b8c286d2cd148b38be118c06b6e2c))
* bind product sources to glivela and senulun repositories ([1a23e00](https://github.com/petauron/catalog/commit/1a23e003398a2d2b30912b1537112b427a06a71a))
* **catalog:** deliver Meridian identity recovery UI alpha.12 ([#19](https://github.com/petauron/catalog/issues/19)) ([9dc45e8](https://github.com/petauron/catalog/commit/9dc45e8684ea95b5898495bc4088a7ae0a76f077))
* **catalog:** deliver Meridian usability UI alpha.11 ([#18](https://github.com/petauron/catalog/issues/18)) ([96c2199](https://github.com/petauron/catalog/commit/96c2199016c7f12eda44a3ffca09b4b2a562955a))
* **catalog:** match the upstream required CI job identity ([20a1b88](https://github.com/petauron/catalog/commit/20a1b88aaa14fa5338b4c3067b144582e0287c85))
* **catalog:** publish Meridian bandwidth evidence UI alpha.13 ([#21](https://github.com/petauron/catalog/issues/21)) ([dbe9ff1](https://github.com/petauron/catalog/commit/dbe9ff19837bd2e4df77d94fbc2553b9129692ca))
* **catalog:** publish Meridian diagnostics alpha.5 ([#12](https://github.com/petauron/catalog/issues/12)) ([10f5e76](https://github.com/petauron/catalog/commit/10f5e7679773ddccb41a97774ec5f6cc8f941e7f))
* **catalog:** publish Meridian responsive link tests alpha.7 ([#14](https://github.com/petauron/catalog/issues/14)) ([b2c94dc](https://github.com/petauron/catalog/commit/b2c94dc117ebb825d9db1889e3182a576fc209c7))
* **catalog:** publish Meridian status columns alpha.10 ([#17](https://github.com/petauron/catalog/issues/17)) ([a93962c](https://github.com/petauron/catalog/commit/a93962c5bb5f8cf988b365953a6eaf01ac59bf9a))
* **catalog:** publish Meridian UI alpha.4 with provider risk display ([#11](https://github.com/petauron/catalog/issues/11)) ([7527131](https://github.com/petauron/catalog/commit/752713156bfa51a3a82626c29915b670a58db434))
* **catalog:** verify protected recovery release provenance ([92cc571](https://github.com/petauron/catalog/commit/92cc5712d14774b51b8b960ad707a1cabefb77d3))
* preserve immutable Meridian UI build dependency ([#24](https://github.com/petauron/catalog/issues/24)) ([398a942](https://github.com/petauron/catalog/commit/398a9425215f826cc66b9c9f119ddf0757eca194))
