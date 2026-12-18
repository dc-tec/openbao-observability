# Changelog

## [0.3.1](https://github.com/dc-tec/openbao-observability/compare/0.3.0...0.3.1) (2026-12-18)


### Bug fixes

* **deps:** update Go to 1.27.5 and x/net to v0.64.0 ([#106](https://github.com/dc-tec/openbao-observability/issues/106)) ([966aaac](https://github.com/dc-tec/openbao-observability/commit/966aaacc475958ba82145ccb56d83f5eb94dbdc7))


### Documentation

* expose Splunk guides in site navigation ([#83](https://github.com/dc-tec/openbao-observability/issues/83)) ([7d7d4d7](https://github.com/dc-tec/openbao-observability/commit/7d7d4d70324ded4e2cd85c9cd9423f345e8b0aae))

## [0.3.0](https://github.com/dc-tec/openbao-observability/compare/0.2.3...0.3.0) (2026-11-07)


### Features

* add native Splunk alerts and clean-install qualification ([#80](https://github.com/dc-tec/openbao-observability/issues/80)) ([7bb253f](https://github.com/dc-tec/openbao-observability/commit/7bb253fd7e1b554194fe61507e165ccecc350d5a))
* add native Splunk observability profile ([#77](https://github.com/dc-tec/openbao-observability/issues/77)) ([0584941](https://github.com/dc-tec/openbao-observability/commit/058494112b208ac9cc4970ef26f6fdc8e7d8cff8))
* expose expiration backlog and storage contention ([#75](https://github.com/dc-tec/openbao-observability/issues/75)) ([dce7e32](https://github.com/dc-tec/openbao-observability/commit/dce7e32d874569957137d44d20064f4e44262ae1))
* promote Splunk profile to reference maturity ([#81](https://github.com/dc-tec/openbao-observability/issues/81)) ([82558a0](https://github.com/dc-tec/openbao-observability/commit/82558a077f3cb7da3f8348c85fa8a6c23bba20cc))

## [0.2.3](https://github.com/dc-tec/openbao-observability/compare/0.2.2...0.2.3) (2026-10-20)


### Bug fixes

* **deps:** update Prometheus client and upgrade to Go 1.27.2 ([#66](https://github.com/dc-tec/openbao-observability/issues/66)) ([3f30e36](https://github.com/dc-tec/openbao-observability/commit/3f30e36d787a11f5cb42fc2647d185eedacdb863))
* **security:** reject compromised CA keys with Go 1.27.3 ([#70](https://github.com/dc-tec/openbao-observability/issues/70)) ([e40cea2](https://github.com/dc-tec/openbao-observability/commit/e40cea2be6a938f8bd0b8782f9171853c7c55a3e))

## [0.2.2](https://github.com/dc-tec/openbao-observability/compare/0.2.1...0.2.2) (2026-09-23)


### Bug fixes

* qualify OpenBao 2.7 observability and 2.6.3 compatibility ([#62](https://github.com/dc-tec/openbao-observability/issues/62)) ([c0bf612](https://github.com/dc-tec/openbao-observability/commit/c0bf61292689551b549fdbb3d347829f8e2322e9))

## [0.2.1](https://github.com/dc-tec/openbao-observability/compare/0.2.0...0.2.1) (2026-08-14)


### Bug fixes

* **alerts:** detect missing required signals ([#47](https://github.com/dc-tec/openbao-observability/issues/47)) ([51a6d25](https://github.com/dc-tec/openbao-observability/commit/51a6d25c024870707ec57a80c46fcaf707ddc2e0))
* **alerts:** scope OpenBao HA rules per namespace ([#44](https://github.com/dc-tec/openbao-observability/issues/44)) ([6048791](https://github.com/dc-tec/openbao-observability/commit/6048791aae8f8c630b0e8c2258b551a978f9dec2))
* **contracts:** enforce source authority ([#49](https://github.com/dc-tec/openbao-observability/issues/49)) ([9674c65](https://github.com/dc-tec/openbao-observability/commit/9674c65464149cf8bc938f4e7b522c19f3463a68))
* **dashboards:** show current signal state ([#48](https://github.com/dc-tec/openbao-observability/issues/48)) ([c0b1d12](https://github.com/dc-tec/openbao-observability/commit/c0b1d1205eb5b39f1d1c985c64d310739f461b34))
* **observability:** preserve signal identity ([#46](https://github.com/dc-tec/openbao-observability/issues/46)) ([14b9af8](https://github.com/dc-tec/openbao-observability/commit/14b9af85145c3fdf5ac8c52baca1dc716a7c2909))


### Documentation

* align documentation with writing guidelines ([#51](https://github.com/dc-tec/openbao-observability/issues/51)) ([e02f929](https://github.com/dc-tec/openbao-observability/commit/e02f929dbb22d0a00159b5e78e9ebeeb6fdce3a0))

## [0.2.0](https://github.com/dc-tec/openbao-observability/compare/0.1.0...0.2.0) (2026-07-05)


### Features

* add kv2 route observability ([#8](https://github.com/dc-tec/openbao-observability/issues/8)) ([042f1ac](https://github.com/dc-tec/openbao-observability/commit/042f1aca42476866e819d43df7a3bf80240e4a04))
* **contracts:** add maturity metadata ([#9](https://github.com/dc-tec/openbao-observability/issues/9)) ([f7a6479](https://github.com/dc-tec/openbao-observability/commit/f7a6479d8bf9cdb633e9620d97acdcda015a0b82))
* **dashboards:** support multi-instance namespace filtering ([#19](https://github.com/dc-tec/openbao-observability/issues/19)) ([9f6d2a8](https://github.com/dc-tec/openbao-observability/commit/9f6d2a834b94c89297cf6fa79e0889e164f73d43))
* expand secret engine observability ([b80abfd](https://github.com/dc-tec/openbao-observability/commit/b80abfd870427387be328666dcdda3a4636d36e1))
* **metrics:** add profile-aware fixture coverage ([#13](https://github.com/dc-tec/openbao-observability/issues/13)) ([c9aa9a1](https://github.com/dc-tec/openbao-observability/commit/c9aa9a1905ef42f307622ed8f06379bdfce2775c))


### Bug fixes

* **ci:** stabilize variable metric coverage ([#26](https://github.com/dc-tec/openbao-observability/issues/26)) ([a29f58f](https://github.com/dc-tec/openbao-observability/commit/a29f58fe55fbaf31f578afe43650d3ad4c03427a))


### Documentation

* **release:** add 0.2.0 release notes ([04cfc50](https://github.com/dc-tec/openbao-observability/commit/04cfc5084f960fabe810b89be3f83102182cb89c))
* shorten README ([#14](https://github.com/dc-tec/openbao-observability/issues/14)) ([17280ee](https://github.com/dc-tec/openbao-observability/commit/17280eef9a8d840326c86e15c0904aa4c0c4735d))

## 0.1.0 (2026-05-26)


### Features

* add audit archive degraded alert ([8b59ceb](https://github.com/dc-tec/openbao-observability/commit/8b59cebbfce48326ca17a7d6bf968c0fd4fb81f9))
* add audit archive health dashboard panels ([333d5c0](https://github.com/dc-tec/openbao-observability/commit/333d5c08d06cbc637f010167ea8828699304930b))
* add audit archive health deployment examples ([a6d596e](https://github.com/dc-tec/openbao-observability/commit/a6d596e0de70821b4603d2b7f1c812e08e557546))
* add audit archive health example ([d3155aa](https://github.com/dc-tec/openbao-observability/commit/d3155aa26b1f461c6a72c4e5cda64971407b6db3))
* add audit canary alert ([079a8ac](https://github.com/dc-tec/openbao-observability/commit/079a8ac282a36fc3cc597954104fc5c043920e06))
* add audit investigation dashboard ([0596ef9](https://github.com/dc-tec/openbao-observability/commit/0596ef91d67641fb1637444947a1ad1e30a3fe52))
* add audit overview dashboard ([baf7a73](https://github.com/dc-tec/openbao-observability/commit/baf7a73b361429088b7d2846d644c5f488b23b87))
* add auth identity dashboard ([74e2479](https://github.com/dc-tec/openbao-observability/commit/74e24793f76fc0a00ca04386387d7b822c2630b9))
* add database secrets dashboard ([c243971](https://github.com/dc-tec/openbao-observability/commit/c2439719eef7a7edb18a59714ba29d6dced77164))
* add docker compose reference stack ([4c6e2b4](https://github.com/dc-tec/openbao-observability/commit/4c6e2b4346584152a611b3002d976dcef7659cd0))
* add feature metrics to secret engines dashboard ([dccf140](https://github.com/dc-tec/openbao-observability/commit/dccf1402d24c76d16a1d5eb95036d060a317f944))
* add feature warning alerts ([6038d61](https://github.com/dc-tec/openbao-observability/commit/6038d61b07e394c3c1ca1bcce49ce647075eef8a))
* add fixture contract CLI ([2c2ecb8](https://github.com/dc-tec/openbao-observability/commit/2c2ecb8b507353254e79e7a821aa4a5d53c60a80))
* add HA Raft compose stack ([1a69583](https://github.com/dc-tec/openbao-observability/commit/1a69583633f5a4c125e74b69e04b29183e60331c))
* add HA Raft dashboard ([e511f06](https://github.com/dc-tec/openbao-observability/commit/e511f06d7a761e9184cde42977371e70bcc075ae))
* add irrevocable leases warning alert ([bbcd6a7](https://github.com/dc-tec/openbao-observability/commit/bbcd6a74c3401b52a4e04937ac258dab962dc814))
* add kubernetes platform observability ([a584111](https://github.com/dc-tec/openbao-observability/commit/a584111a2bd742872c6dd7157739ae6478eeba72))
* add namespace and scale dashboard ([35e62c5](https://github.com/dc-tec/openbao-observability/commit/35e62c5c8c1c394de172a1c83de4ea4d5e47c342))
* add namespace database lease drilldown ([998fd60](https://github.com/dc-tec/openbao-observability/commit/998fd60c70d7f3020fc82ab1833dccfff674d034))
* add operational logs dashboard and alerts ([0575a4e](https://github.com/dc-tec/openbao-observability/commit/0575a4e6166747fc30cf38a186c3cd083b9cf284))
* add operator kind validation profile ([7487847](https://github.com/dc-tec/openbao-observability/commit/74878474904f20677b3a809d4fcfef2980bf5a53))
* add overview request health row ([d4eab73](https://github.com/dc-tec/openbao-observability/commit/d4eab73e3bf6cd673a364d89096e50f50e0dcc35))
* add production-like fixture scenarios ([e93e3fc](https://github.com/dc-tec/openbao-observability/commit/e93e3fc1c9cac3e76b2518316dd90345d084e88d))
* add raft autopilot critical alerts ([61b2c7c](https://github.com/dc-tec/openbao-observability/commit/61b2c7c90842ce2b2640af061ea717567edb50a4))
* add raft overview dashboard panels ([8e451fc](https://github.com/dc-tec/openbao-observability/commit/8e451fccc5d712a2bdb34735921922b2ba7d4af7))
* add runtime storage dashboard ([3e3e0e1](https://github.com/dc-tec/openbao-observability/commit/3e3e0e19deb8388be971823bb14adf7c311ee5cc))
* add runtime storage warning alerts ([adb6cbf](https://github.com/dc-tec/openbao-observability/commit/adb6cbf27e69662579e95acbf8bc1f46a620440b))
* add secret engine mounts dashboard ([688eabf](https://github.com/dc-tec/openbao-observability/commit/688eabfd9a83c76b826131e0441f1a3a2aa10a9c))
* add security audit detections ([b15ec03](https://github.com/dc-tec/openbao-observability/commit/b15ec031859d9f22f8fa28dfd8fc36adae992294))
* add slo availability observability ([8d5c0c1](https://github.com/dc-tec/openbao-observability/commit/8d5c0c1e0449d0e097544877e83d8c07f1a14f91))
* add token lease lifecycle dashboard ([6873728](https://github.com/dc-tec/openbao-observability/commit/6873728591d8e8d27c340dc75b6cbbb729e5daf5))
* add transit and pki observability dashboards ([376bd19](https://github.com/dc-tec/openbao-observability/commit/376bd1956e628aec5babff6520b8ef197e79677b))
* enrich compose auth identity demo ([6c97cae](https://github.com/dc-tec/openbao-observability/commit/6c97cae406e896e223248ea3214f92456a61e000))
* expand critical alert coverage ([f2af3ed](https://github.com/dc-tec/openbao-observability/commit/f2af3edcfc63d29e211aa4b9333fdc24600f0e1c))
* expand feature metric contract ([16ca6e5](https://github.com/dc-tec/openbao-observability/commit/16ca6e5bd2359126730dcc68fb4a2a0d050fdfa2))
* expand metrics contract coverage ([404912c](https://github.com/dc-tec/openbao-observability/commit/404912c24b4f9f9e9e39ba3aa3999977c7ed7e97))
* expand secret engine fixture coverage ([8876883](https://github.com/dc-tec/openbao-observability/commit/887688366c0a5faf95a16eed7e28d821d1f62100))
* generate alert rules from contracts ([c34c51d](https://github.com/dc-tec/openbao-observability/commit/c34c51d50c1b3f5bb59f9a95a839be1b72926168))
* generate metric compatibility matrix ([381103d](https://github.com/dc-tec/openbao-observability/commit/381103d1a9bf8aadd94f212ec912ab478c7e9ab8))
* generate overview dashboard ([4b102d8](https://github.com/dc-tec/openbao-observability/commit/4b102d89fbb0fd32d107816c1c3469a612bc1ece))
* generate prefix rule variants ([8605817](https://github.com/dc-tec/openbao-observability/commit/8605817ab8d3733409a5cd1a323d536b719c76fa))
* harden operator kind validation profile ([a0e19ba](https://github.com/dc-tec/openbao-observability/commit/a0e19ba5d47b2ccf20897071a8e4cd632d9de584))


### Bug fixes

* avoid hardcoded namespace metric contracts ([a720d60](https://github.com/dc-tec/openbao-observability/commit/a720d60131512adad2f4ba154e9c7658315e8aa6))
* normalize raft peer count from storage stats ([f55b427](https://github.com/dc-tec/openbao-observability/commit/f55b4279e1e7df49447e708e1be1009164e638a7))
* **website:** preserve docs base path in links ([dbb8504](https://github.com/dc-tec/openbao-observability/commit/dbb85043b6685c16fd1a29ab23239cf1be4537cf))
* **website:** redirect legacy docs deep links ([f35363a](https://github.com/dc-tec/openbao-observability/commit/f35363a6564f5145981520a8093a0fb4a7ea6cca))


### Documentation

* add all-node metrics scrape profile ([7614568](https://github.com/dc-tec/openbao-observability/commit/76145682c9c9e001930064083255993476dca8dc))
* add audit and metric prefix references ([e71b176](https://github.com/dc-tec/openbao-observability/commit/e71b176ef3169008e717608f3eb07e9df57c882b))
* add audit archive reference design ([a919a26](https://github.com/dc-tec/openbao-observability/commit/a919a268c901bc82fff63ffac47facd5ac26098a))
* add completed request logging runbook ([f028ede](https://github.com/dc-tec/openbao-observability/commit/f028edebe533b1f34c495dcd2823ce59f4a8ec06))
* add dashboard collage to readme ([15a9832](https://github.com/dc-tec/openbao-observability/commit/15a983278f81db132c58abfcd1cc6b962a9a5710))
* add dashboard interpretation guides ([262c17c](https://github.com/dc-tec/openbao-observability/commit/262c17cd0892b7d10bba06f915e927f748b3cc7f))
* add deeper observability concepts ([76a2a77](https://github.com/dc-tec/openbao-observability/commit/76a2a77ed8104e791a0fb500b7f8e0bfe3ae3f9a))
* add initial alert runbooks ([2ab73b6](https://github.com/dc-tec/openbao-observability/commit/2ab73b64f5b9f655d23c45ba676f248ebd461cdb))
* add metric and logging explainers ([927682a](https://github.com/dc-tec/openbao-observability/commit/927682a3af27818bc059989e6e9b7bd370623cf6))
* add observability concept layer ([e3192e9](https://github.com/dc-tec/openbao-observability/commit/e3192e9504c21ac6a611ac891ab36ff54e1c5063))
* add observability research workstreams ([64b68a6](https://github.com/dc-tec/openbao-observability/commit/64b68a602ef8e34251f7b8ff06c064f20788f654))
* add operator integration contract ([05c5a9b](https://github.com/dc-tec/openbao-observability/commit/05c5a9b9d00c8ec4ecbac9fed542bd2b8c1ef0ec))
* add operator-managed examples ([a7e8429](https://github.com/dc-tec/openbao-observability/commit/a7e8429bb30f5f795b541b3bc0ccd2d3a626fbe3))
* add project maturity status ([b9a895e](https://github.com/dc-tec/openbao-observability/commit/b9a895e481e15d8f7329cc9bbf79eac207d71c42))
* add reference architecture guides ([2ef4027](https://github.com/dc-tec/openbao-observability/commit/2ef4027fae684c967bc95accd1d5864b4434f9a4))
* add secure metrics scrape profile ([c57b5a1](https://github.com/dc-tec/openbao-observability/commit/c57b5a173c19367d454a1c8301d3531582f92a5d))
* complete dashboard interpretation guides ([10a2422](https://github.com/dc-tec/openbao-observability/commit/10a24220b1986537a5ef1cba6178a18568c6afdf))
* define namespace and scale validation scope ([4afbebf](https://github.com/dc-tec/openbao-observability/commit/4afbebf689d3f611ce453111551059b0a8feb298))
* reduce readme diagram clutter ([7b51bc6](https://github.com/dc-tec/openbao-observability/commit/7b51bc641f8a4824c9f936b021de1f574d0328b9))
* refine user roadmap ([f1dd49a](https://github.com/dc-tec/openbao-observability/commit/f1dd49a0b3c854bd6226e5e58b80950021b2788a))
* remove release status from maturity matrix ([6b632bc](https://github.com/dc-tec/openbao-observability/commit/6b632bc52a2a64ace484ae7b174c7f3d57e88d08))
* remove unused repository stubs ([9fec17e](https://github.com/dc-tec/openbao-observability/commit/9fec17e7bcaa94d4828e929bb24e4ffbdfc51f8a))
* restructure project readme ([bd60a97](https://github.com/dc-tec/openbao-observability/commit/bd60a97e6f133178c718631d716d8e9bf6a9de00))
* simplify readme architecture diagram ([1505ec5](https://github.com/dc-tec/openbao-observability/commit/1505ec5f045ac7c5a8fd525f20108eeccabe62df))

## Changelog

Release notes are generated and maintained via release-please based on
Conventional Commits.
