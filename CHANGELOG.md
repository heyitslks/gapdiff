# Changelog

## [0.5.1](https://github.com/heyitslks/gapdiff/compare/v0.5.0...v0.5.1) (2026-12-27)


### Bug Fixes

* **windows:** show gapdiff's version in the properties of gapdiff.exe ([#55](https://github.com/heyitslks/gapdiff/issues/55)) ([01919e6](https://github.com/heyitslks/gapdiff/commit/01919e62e2cb7962461b43813fd3c4d1184971e8f2c137c93a75d7c15e555111))

## [0.5.0](https://github.com/heyitslks/gapdiff/compare/v0.4.1...v0.5.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* The binary for macOS needs macOS 14.4 or later. Release 0.4.1 is the last one for macOS 13.0 to 14.3.

### deps

* update Blood to 0.0.23, which needs macOS 14.4 ([#51](https://github.com/heyitslks/gapdiff/issues/51)) ([dbe175f](https://github.com/heyitslks/gapdiff/commit/dbe175f6e468bf8ff41835dcc37ebb75916db1081e5ae970719275a28efd48a0))

## [0.4.1](https://github.com/heyitslks/gapdiff/compare/v0.4.0...v0.4.1) (2026-12-24)


### Bug Fixes

* refuse a file without a size above 1 GB, instead of reading it into memory without a limit ([#48](https://github.com/heyitslks/gapdiff/issues/48)) ([140efe8](https://github.com/heyitslks/gapdiff/commit/140efe860b24cba9e01d048db7d8927e4c996f6dffab72d70009677a5b97a470))

## [0.4.0](https://github.com/heyitslks/gapdiff/compare/v0.3.0...v0.4.0) (2026-12-24)


### ⚠ BREAKING CHANGES

* Releases no longer have binaries for macOS on Intel and Windows on ARM64, and `go install` no longer works. Release 0.3.0 is the last one with all three.

### Features

* port gapdiff from Go to Blood ([#37](https://github.com/heyitslks/gapdiff/issues/37)) ([b775288](https://github.com/heyitslks/gapdiff/commit/b7752887c688bc9af7b72f2843eff8ebcf83e82fa3707ea006bf87999a9903cc))

## [0.3.0](https://github.com/heyitslks/gapdiff/compare/v0.2.0...v0.3.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* this version shows other colours and words than 0.2.0 for the same file. Both machines need the same version.

### Features

* open large files 8 times faster, and keep them on disk instead of in memory ([#35](https://github.com/heyitslks/gapdiff/issues/35)) ([9b98e5a](https://github.com/heyitslks/gapdiff/commit/9b98e5a03b414a0f63d6538c5fcce1372d1aa19b0a63680a636aa34e895832bb))

## [0.2.0](https://github.com/heyitslks/gapdiff/compare/v0.1.7...v0.2.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* exit 1 when the files differ and 2 without a result, as diff does ([#30](https://github.com/heyitslks/gapdiff/issues/30))

### Features

* exit 1 when the files differ and 2 without a result, as diff does ([#30](https://github.com/heyitslks/gapdiff/issues/30)) ([a63dac9](https://github.com/heyitslks/gapdiff/commit/a63dac941675b638b7b0ce7fefaedbd4031c3600eb85e94bc6a43d844b7cd573))


### Bug Fixes

* read a growing file at the size it had when opened, and refuse one over 16 GB ([#31](https://github.com/heyitslks/gapdiff/issues/31)) ([ad7c0b2](https://github.com/heyitslks/gapdiff/commit/ad7c0b20258b5458b167ff7b1197b9ac19543b443e1a6848a2e5ed17110f09a0))
* **tui:** draw long lines faster, mark their trailing spaces, and show sizes in GB ([#32](https://github.com/heyitslks/gapdiff/issues/32)) ([ef6ec0a](https://github.com/heyitslks/gapdiff/commit/ef6ec0a6bbafaf2adc548c649fb62257510d8d9c95d655ec8f3892d2fbba5393))

## [0.1.7](https://github.com/heyitslks/gapdiff/compare/v0.1.6...v0.1.7) (2026-12-21)


### Bug Fixes

* **tui:** show the colour's name at the right edge, after the three words ([#28](https://github.com/heyitslks/gapdiff/issues/28)) ([06f40a6](https://github.com/heyitslks/gapdiff/commit/06f40a6a033f658350e838f0676bcca65488c0858bfc2fea938e598e90325688))


### Performance Improvements

* **text:** keep about 1 byte per line in memory instead of 24 ([#27](https://github.com/heyitslks/gapdiff/issues/27)) ([1625fd1](https://github.com/heyitslks/gapdiff/commit/1625fd1ce16d330f57fbddce4626bb748f94e7fd6e1b4dd3fdfdac3250f50302))

## [0.1.6](https://github.com/heyitslks/gapdiff/compare/v0.1.5...v0.1.6) (2026-12-21)


### Bug Fixes

* compare the colour's name, and take no answer the screen cannot show ([#25](https://github.com/heyitslks/gapdiff/issues/25)) ([82aa74a](https://github.com/heyitslks/gapdiff/commit/82aa74aaac5194fa10a44a66e58eac21ac415ad8134f83c5ff7e8a36caaa2a49))

## [0.1.5](https://github.com/heyitslks/gapdiff/compare/v0.1.4...v0.1.5) (2026-12-21)


### Performance Improvements

* **fingerprint:** hash each line of a search once with Prefixes ([#23](https://github.com/heyitslks/gapdiff/issues/23)) ([bf88283](https://github.com/heyitslks/gapdiff/commit/bf88283b1f4b493788ed530f06bfdaa47c3af8fd8fbbfd7a8bc2268fd06ccdfd))

## [0.1.4](https://github.com/heyitslks/gapdiff/compare/v0.1.3...v0.1.4) (2026-12-21)


### Performance Improvements

* cut memory and key-press cost on large files ([#21](https://github.com/heyitslks/gapdiff/issues/21)) ([3402845](https://github.com/heyitslks/gapdiff/commit/340284503e628326d615af35e74770926e65b83c3dff0bd5c86bbbadb3eb6b17))

## [0.1.3](https://github.com/heyitslks/gapdiff/compare/v0.1.2...v0.1.3) (2026-12-20)


### Bug Fixes

* write no trace file, escape option errors, and survive a swapped pipe ([#15](https://github.com/heyitslks/gapdiff/issues/15)) ([e0b32a7](https://github.com/heyitslks/gapdiff/commit/e0b32a7a4c49e55819caf9a7b079c7116ada34080a9b79e073f3b4d7562a7554))

## [0.1.2](https://github.com/heyitslks/gapdiff/compare/v0.1.1...v0.1.2) (2026-12-19)


### Bug Fixes

* **tui:** stop a panic on short terminals, found by new fuzz targets ([#9](https://github.com/heyitslks/gapdiff/issues/9)) ([a265ccd](https://github.com/heyitslks/gapdiff/commit/a265ccd2b3334ca93d85a76fe8e173d0a15ba9397d6ba0a0d60d628a01feefe3))

## [0.1.1](https://github.com/heyitslks/gapdiff/compare/v0.1.0...v0.1.1) (2026-12-19)


### Bug Fixes

* ship the third-party license notices in the archives and the binary ([#7](https://github.com/heyitslks/gapdiff/issues/7)) ([943a274](https://github.com/heyitslks/gapdiff/commit/943a27439554d98d5176f585c5588e29cacf0b16d5bc144d0585a710b5b8aa6d))

## 0.1.0 (2026-12-19)


### Features

* **gapdiff:** compare a file across an airgap by colour and three words ([#1](https://github.com/heyitslks/gapdiff/issues/1)) ([727c2c0](https://github.com/heyitslks/gapdiff/commit/727c2c0f989725d18bce1582f661c9e2278819e800fe5659c74ea3fabaa7698a))
* **tui:** show the file's lines in every round and drop the colour name ([#4](https://github.com/heyitslks/gapdiff/issues/4)) ([fd5db89](https://github.com/heyitslks/gapdiff/commit/fd5db89b6ae667b70f16d32931aab476d9c626804b9ecbc2c01d8cafeca80ed5))
