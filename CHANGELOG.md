# Changelog

## [0.3.0](https://github.com/y3owk1n/niwa/compare/v0.2.1...v0.3.0) (2027-01-01)


### Features

* save the system log when a check fails on Linux ([#212](https://github.com/y3owk1n/niwa/issues/212)) ([1e87c4a](https://github.com/y3owk1n/niwa/commit/1e87c4a6987eac5281edbff844c03a0466a36888))
* start a macOS app by its name ([#201](https://github.com/y3owk1n/niwa/issues/201)) ([c1ad06f](https://github.com/y3owk1n/niwa/commit/c1ad06f00525878b08978f0e56a65b41f4b2f768))
* test tools on macOS ([#198](https://github.com/y3owk1n/niwa/issues/198)) ([096d443](https://github.com/y3owk1n/niwa/commit/096d4432c5d47c2035e7bd16503a649cbaf65fae))


### Bug Fixes

* change the size of a macOS screen just after a reset ([#205](https://github.com/y3owk1n/niwa/issues/205)) ([f3b451a](https://github.com/y3owk1n/niwa/commit/f3b451a15385d7b37998c0b3277ecfd5842bf7a4))
* keep a Mac from locking while it tests macOS ([#203](https://github.com/y3owk1n/niwa/issues/203)) ([5e10083](https://github.com/y3owk1n/niwa/commit/5e10083a4e6cc90a2f8ca2b584e2e611295b77de))
* keep the screen of a macOS machine after a reset ([#210](https://github.com/y3owk1n/niwa/issues/210)) ([d5d1f9e](https://github.com/y3owk1n/niwa/commit/d5d1f9e720b65e3302607599ecad5f6fc4272053))
* say that only two macOS machines can run ([#206](https://github.com/y3owk1n/niwa/issues/206)) ([68532c7](https://github.com/y3owk1n/niwa/commit/68532c7b0ce08ca141fb6f86d4339576c9f48efb))
* try a dropped download again during a build ([#211](https://github.com/y3owk1n/niwa/issues/211)) ([397c49a](https://github.com/y3owk1n/niwa/commit/397c49a22f133e1c7c20abdfd183905c2c65c3f5))


### Performance Improvements

* notice sooner that a window is open ([#193](https://github.com/y3owk1n/niwa/issues/193)) ([3ead620](https://github.com/y3owk1n/niwa/commit/3ead6201e927038ed86988e2e563004336f18fa0))
* start a copy of a macOS machine a minute sooner ([#204](https://github.com/y3owk1n/niwa/issues/204)) ([c6c3267](https://github.com/y3owk1n/niwa/commit/c6c326765a8257867c2a8881fac8961866a64335))

## [0.2.1](https://github.com/y3owk1n/niwa/compare/v0.2.0...v0.2.1) (2026-12-31)


### Bug Fixes

* press keys without the queue of QEMU ([#191](https://github.com/y3owk1n/niwa/issues/191)) ([d6a5a03](https://github.com/y3owk1n/niwa/commit/d6a5a03629c1051739c29e0231f27a94d2cc1305))

## [0.2.0](https://github.com/y3owk1n/niwa/compare/v0.1.0...v0.2.0) (2026-12-31)


### ⚠ BREAKING CHANGES

* keep screenshots without a name in a folder of niwa ([#137](https://github.com/y3owk1n/niwa/issues/137))

### Features

* **check:** run the checks of a machine at the same time with --jobs ([#85](https://github.com/y3owk1n/niwa/issues/85)) ([202ffc3](https://github.com/y3owk1n/niwa/commit/202ffc3bdea0bedcec0c0444541b3a76e7638e58))
* copy files to a machine without a niwa.toml ([#128](https://github.com/y3owk1n/niwa/issues/128)) ([625f0f3](https://github.com/y3owk1n/niwa/commit/625f0f3b5b6c9937a58fdba34d7e192d9322c699))
* **create:** build all outdated machines again with --outdated ([#83](https://github.com/y3owk1n/niwa/issues/83)) ([4326022](https://github.com/y3owk1n/niwa/commit/4326022a1f4ea7525cb184f3dbf3a36b74af6b46))
* drop the copy of the Windows installer after the build ([#186](https://github.com/y3owk1n/niwa/issues/186)) ([6985e65](https://github.com/y3owk1n/niwa/commit/6985e65d6882ceeb83640e5bc5275f65833cfca4))
* give niri a second monitor ([#188](https://github.com/y3owk1n/niwa/issues/188)) ([7227740](https://github.com/y3owk1n/niwa/commit/7227740a207e954f2050cbb5ce66300942715bba))
* keep screenshots without a name in a folder of niwa ([#137](https://github.com/y3owk1n/niwa/issues/137)) ([e1db1d5](https://github.com/y3owk1n/niwa/commit/e1db1d5ef04cd540cb2623c3a3437ea57b7b6a57))
* let any AI use niwa ([#129](https://github.com/y3owk1n/niwa/issues/129)) ([260784b](https://github.com/y3owk1n/niwa/commit/260784bf112c42a4a4d12503bb4202d8614bdf75))
* **log:** follow the log of an app with niwa log --follow ([#92](https://github.com/y3owk1n/niwa/issues/92)) ([54ff166](https://github.com/y3owk1n/niwa/commit/54ff166848d58e2dcb74bdc9427e220534e84003))
* print results as JSON ([#134](https://github.com/y3owk1n/niwa/issues/134)) ([f87587a](https://github.com/y3owk1n/niwa/commit/f87587a65e75b55169bef4f7bae82b4ad2e6cce5))
* run the checks again after each change ([#136](https://github.com/y3owk1n/niwa/issues/136)) ([cd3af26](https://github.com/y3owk1n/niwa/commit/cd3af2683840ef67575a1ad94b9e783c4585d532))
* show examples in the help, and guess what a typo meant ([#135](https://github.com/y3owk1n/niwa/issues/135)) ([90ffa7c](https://github.com/y3owk1n/niwa/commit/90ffa7cb117ea0e3c6c636ebaa72874e41e24c9d))
* show the steps of a build, and how long its download still takes ([#156](https://github.com/y3owk1n/niwa/issues/156)) ([dba779a](https://github.com/y3owk1n/niwa/commit/dba779a0e0e2587f94edb1cf563bdd65bfdac3d7))
* show what runs, and use colours in a terminal ([#133](https://github.com/y3owk1n/niwa/issues/133)) ([7baf9b6](https://github.com/y3owk1n/niwa/commit/7baf9b6333c6a7b35dc5648991b20e7d7f260779))
* **windows:** set the size and scale of a monitor ([#117](https://github.com/y3owk1n/niwa/issues/117)) ([840cb69](https://github.com/y3owk1n/niwa/commit/840cb6984bc1eae6d678bf3dbf71a68fff94ee23))
* **windows:** use the whole mouse on the second monitor ([#124](https://github.com/y3owk1n/niwa/issues/124)) ([dd4de92](https://github.com/y3owk1n/niwa/commit/dd4de927750739c541225394087e94352a97e65a))


### Bug Fixes

* ask a busy desktop for its monitors again ([#139](https://github.com/y3owk1n/niwa/issues/139)) ([db2f4cf](https://github.com/y3owk1n/niwa/commit/db2f4cffe4ba5c6c10c2a26e35db521ba078f7b6))
* build a machine again after its download failed ([#159](https://github.com/y3owk1n/niwa/issues/159)) ([e26a035](https://github.com/y3owk1n/niwa/commit/e26a03564fb50d4af109faa98c772bd6a5c1b89e))
* build a machine from before the first release again by itself ([#185](https://github.com/y3owk1n/niwa/issues/185)) ([7625529](https://github.com/y3owk1n/niwa/commit/7625529442e631e5f6e548c267a859409165459e))
* build the Terra machines on a slow connection ([#189](https://github.com/y3owk1n/niwa/issues/189)) ([a32dc6e](https://github.com/y3owk1n/niwa/commit/a32dc6e843efa17bc9c5a7101320dbbd83d7c374))
* **check:** end all that a check started ([#81](https://github.com/y3owk1n/niwa/issues/81)) ([21c246e](https://github.com/y3owk1n/niwa/commit/21c246ec168f8a72ab82db1ec7bdc966d99b8679))
* **check:** fold a loop of several commands in steps.txt ([#82](https://github.com/y3owk1n/niwa/issues/82)) ([24ebc8c](https://github.com/y3owk1n/niwa/commit/24ebc8cd8860ef711845c92f987ff942a7e7c0f7))
* colour the table after the checks, and say 1 check ([#147](https://github.com/y3owk1n/niwa/issues/147)) ([faa3369](https://github.com/y3owk1n/niwa/commit/faa336990754200bc3103df16d57a6e06513ad5d))
* **cosmic, niri:** keep the pointer out of screenshots ([#102](https://github.com/y3owk1n/niwa/issues/102)) ([6afd280](https://github.com/y3owk1n/niwa/commit/6afd280620909d19c650feae399caa6a289568a2))
* **cosmic:** stop a hang after the second monitor goes off ([#101](https://github.com/y3owk1n/niwa/issues/101)) ([98e7176](https://github.com/y3owk1n/niwa/commit/98e717670d36e7a887b12ef0a8d011a1a863b5f0))
* **cosmic:** use the same pixel twice with two monitors ([#125](https://github.com/y3owk1n/niwa/issues/125)) ([73b6e20](https://github.com/y3owk1n/niwa/commit/73b6e209eb76a9043ebd098b48a5419d0b20bf4a))
* **create:** say how much of an image is downloaded ([#89](https://github.com/y3owk1n/niwa/issues/89)) ([ff2969b](https://github.com/y3owk1n/niwa/commit/ff2969b71744007bf056070b13e74d1566083496))
* do not ask for a rebuild because of an old copy ([#187](https://github.com/y3owk1n/niwa/issues/187)) ([a975b0e](https://github.com/y3owk1n/niwa/commit/a975b0eba79e00e7d4b4a90ffa6ab36421710c66))
* do not blame Fedora's mirror for another slow download ([#155](https://github.com/y3owk1n/niwa/issues/155)) ([3cdf79b](https://github.com/y3owk1n/niwa/commit/3cdf79bf24c4b1c9777bcab58679ac5f0dfa5a34))
* do not say that a missing desktop does not answer ([#144](https://github.com/y3owk1n/niwa/issues/144)) ([3df8be2](https://github.com/y3owk1n/niwa/commit/3df8be21f6bbf773015343a2147aaf3e7f044dae))
* draw the lines of what runs without a flicker ([#157](https://github.com/y3owk1n/niwa/issues/157)) ([a007d80](https://github.com/y3owk1n/niwa/commit/a007d80fe2d505830e8b4d8c36eb72955d341e3c))
* end niwa app --wait when the program freezes the machine ([#160](https://github.com/y3owk1n/niwa/issues/160)) ([5f86a52](https://github.com/y3owk1n/niwa/commit/5f86a5274e9c5167af24bea1803033154523b646))
* end niwa push with the error when the copy fails ([#152](https://github.com/y3owk1n/niwa/issues/152)) ([a9d6f8d](https://github.com/y3owk1n/niwa/commit/a9d6f8d9e7386167e78b919332c63a3582a1d6c1))
* end the jobs of niwa mcp when a signal ends the server ([#153](https://github.com/y3owk1n/niwa/issues/153)) ([2a3e3f3](https://github.com/y3owk1n/niwa/commit/2a3e3f3b3bc8c305da4eb0b6b0e272c8c5a07fef))
* **examples:** open the mouse page under the pointer ([#132](https://github.com/y3owk1n/niwa/issues/132)) ([d0f0542](https://github.com/y3owk1n/niwa/commit/d0f05426f2a647818cb5b91eb7cf4d4653d81e1f))
* **examples:** test Neru on Windows as users get it, and at 150% ([#120](https://github.com/y3owk1n/niwa/issues/120)) ([680a4a7](https://github.com/y3owk1n/niwa/commit/680a4a740bd3c8269dc3127df9425282a5e7d950))
* fail niwa app --wait when the program fails ([#143](https://github.com/y3owk1n/niwa/issues/143)) ([2f410f2](https://github.com/y3owk1n/niwa/commit/2f410f2b4119f6cea626633f9bd5aa29e8c607ff))
* **fedora:** draw pages without a font of their own in Latin letters ([#130](https://github.com/y3owk1n/niwa/issues/130)) ([784babe](https://github.com/y3owk1n/niwa/commit/784babe1cb3117bdc592980a930bf64a3e8e1d68))
* **gnome, cosmic:** say why a size is refused ([#113](https://github.com/y3owk1n/niwa/issues/113)) ([ce1cc39](https://github.com/y3owk1n/niwa/commit/ce1cc399044be1ebf2d202df45580218f7682a66))
* **hyprland:** keep the pointer out of screenshots ([#94](https://github.com/y3owk1n/niwa/issues/94)) ([c3cd916](https://github.com/y3owk1n/niwa/commit/c3cd9165c3031e5b8821d334d58e84ea6abc71b1))
* **hyprland:** start the second monitor at scale 1 ([#95](https://github.com/y3owk1n/niwa/issues/95)) ([867207c](https://github.com/y3owk1n/niwa/commit/867207c19a4964f5f1a3ac6b3790374c4edd2f4d))
* **kde:** take a size that the monitor does not list ([#112](https://github.com/y3owk1n/niwa/issues/112)) ([dba7eda](https://github.com/y3owk1n/niwa/commit/dba7eda98eef3a30cca83e9aae5b6ade694e9e95))
* keep only the start and the end of a long output in niwa mcp ([#154](https://github.com/y3owk1n/niwa/issues/154)) ([f4059cd](https://github.com/y3owk1n/niwa/commit/f4059cd7c49cb12fe48b5f3b1735def021ff465a))
* keep the two monitors side by side ([#110](https://github.com/y3owk1n/niwa/issues/110)) ([58c2a65](https://github.com/y3owk1n/niwa/commit/58c2a65817276d7495199d21a4a38322769155c3))
* leave a mirror of Fedora that is too slow ([#145](https://github.com/y3owk1n/niwa/issues/145)) ([e7fb74a](https://github.com/y3owk1n/niwa/commit/e7fb74a9a4f88e2de0f182ca2db19634f2449347))
* leave the log empty after a reset of Windows ([#177](https://github.com/y3owk1n/niwa/issues/177)) ([9f379a7](https://github.com/y3owk1n/niwa/commit/9f379a72e5f391f305a350d636e93a197e2fa34b))
* let a script take only the first line of an answer ([#104](https://github.com/y3owk1n/niwa/issues/104)) ([bcb8c33](https://github.com/y3owk1n/niwa/commit/bcb8c338dbefd521536cecefcd0d952519462ee6))
* line up the columns when a machine has a long name ([#138](https://github.com/y3owk1n/niwa/issues/138)) ([1e028c4](https://github.com/y3owk1n/niwa/commit/1e028c42921d947ec4e10feed3f7dbee7ed47b97))
* name niwa init when there is no niwa.toml ([#90](https://github.com/y3owk1n/niwa/issues/90)) ([01c8d19](https://github.com/y3owk1n/niwa/commit/01c8d194b705aa667f01255840f75706d968fc22))
* name the script that failed in a build once ([#175](https://github.com/y3owk1n/niwa/issues/175)) ([9394197](https://github.com/y3owk1n/niwa/commit/939419728bce2401ce189f17aeb1f681caaf9552))
* notice a file that you save while niwa check --watch builds ([#161](https://github.com/y3owk1n/niwa/issues/161)) ([1159cee](https://github.com/y3owk1n/niwa/commit/1159ceeaef502ad1ffa41ed208f28677a9991090))
* read the screen at widths such as 1366 ([#106](https://github.com/y3owk1n/niwa/issues/106)) ([0a6e2e3](https://github.com/y3owk1n/niwa/commit/0a6e2e391183c92937704c6ccd92fb7de9d5b603))
* **reset:** resume a machine that was left paused ([#80](https://github.com/y3owk1n/niwa/issues/80)) ([1cc0d41](https://github.com/y3owk1n/niwa/commit/1cc0d41e9fb5578e64e920d80c6b9ababec44d9f))
* **reset:** say why a machine does not start ([#87](https://github.com/y3owk1n/niwa/issues/87)) ([60766ad](https://github.com/y3owk1n/niwa/commit/60766ad61237b4587a7a6295936113d03fe8fc78))
* return from niwa monitors when the desktop has followed ([#150](https://github.com/y3owk1n/niwa/issues/150)) ([ee9575a](https://github.com/y3owk1n/niwa/commit/ee9575a326760a40f30efb02999f5db659d5405f))
* say how to enter text that a US keyboard does not have ([#142](https://github.com/y3owk1n/niwa/issues/142)) ([b8d49ec](https://github.com/y3owk1n/niwa/commit/b8d49ec0d72a8059ad2f7a2f30ad7d99742c0a58))
* say in plain words what went wrong, and what to do ([#162](https://github.com/y3owk1n/niwa/issues/162)) ([2570c7b](https://github.com/y3owk1n/niwa/commit/2570c7bd68516f7b283e024d3750b9631c090967))
* say so when niwa list or niwa log has nothing to print ([#151](https://github.com/y3owk1n/niwa/issues/151)) ([f21c322](https://github.com/y3owk1n/niwa/commit/f21c3224beb6f2989c232b1360467f3ee39c9f06))
* say that a monitor is off when an AI asks for a part of it ([#174](https://github.com/y3owk1n/niwa/issues/174)) ([b714ba3](https://github.com/y3owk1n/niwa/commit/b714ba33da744fc1f43e38db22ff4c80891a14c4))
* say which sizes KDE takes ([#181](https://github.com/y3owk1n/niwa/issues/181)) ([e6f2dad](https://github.com/y3owk1n/niwa/commit/e6f2dada5a28e06031d2abeacacc1a15f76fcfec))
* say why Lima failed, without its whole log ([#158](https://github.com/y3owk1n/niwa/issues/158)) ([6c7c117](https://github.com/y3owk1n/niwa/commit/6c7c117ad90891cd0be8b0cbb6be28cea6edae83))
* **screen:** fail when the monitor does not take the size ([#109](https://github.com/y3owk1n/niwa/issues/109)) ([484ea55](https://github.com/y3owk1n/niwa/commit/484ea55616e408c6c4d5846f4491831e109c19de))
* show why prepare or a reset failed before a check ([#176](https://github.com/y3owk1n/niwa/issues/176)) ([142d6d2](https://github.com/y3owk1n/niwa/commit/142d6d25566162aa3d4758dcc43f4158d6f425bf))
* start again when another program takes the SSH port ([#78](https://github.com/y3owk1n/niwa/issues/78)) ([e71e1cd](https://github.com/y3owk1n/niwa/commit/e71e1cdecb71e5a152b4c143a11844a00508dddd))
* **sway:** set a size that the monitor does not list ([#107](https://github.com/y3owk1n/niwa/issues/107)) ([8b1d845](https://github.com/y3owk1n/niwa/commit/8b1d8456fb662aebf833dbf786df83d580de1dd4))
* turn a machine off when you stop its build ([#164](https://github.com/y3owk1n/niwa/issues/164)) ([6830212](https://github.com/y3owk1n/niwa/commit/6830212115e2199052492a964d3c523c4f8ba038))
* wait longer for a connection on a busy computer ([#93](https://github.com/y3owk1n/niwa/issues/93)) ([ed9a0a7](https://github.com/y3owk1n/niwa/commit/ed9a0a7e332533b0e5b6956bc168b160a698f172))
* **wayfire:** keep the size when the second monitor goes on or off ([#105](https://github.com/y3owk1n/niwa/issues/105)) ([35298f6](https://github.com/y3owk1n/niwa/commit/35298f6b5e832faf5579f75f0002e51f17dc505e))
* **windows:** do not wait forever for a script ([#122](https://github.com/y3owk1n/niwa/issues/122)) ([279b8cc](https://github.com/y3owk1n/niwa/commit/279b8cc653ae4aa03ddb536d07e07a48643766fb))
* **windows:** keep Defender from updating itself after each reset ([#126](https://github.com/y3owk1n/niwa/issues/126)) ([a224152](https://github.com/y3owk1n/niwa/commit/a224152d52fe6b361a7359f9cd480411e03082d5))
* **windows:** keep OneDrive and tips off the screen ([#98](https://github.com/y3owk1n/niwa/issues/98)) ([7db1a68](https://github.com/y3owk1n/niwa/commit/7db1a680cf1782010636c3be7487e095bb6f5db5))
* **windows:** keep the pointer out of screenshots ([#97](https://github.com/y3owk1n/niwa/issues/97)) ([56abc18](https://github.com/y3owk1n/niwa/commit/56abc18063cc84a3367a115c77af3adedd8f5b81))
* **windows:** open a page on the second monitor at any scale ([#119](https://github.com/y3owk1n/niwa/issues/119)) ([e9af63b](https://github.com/y3owk1n/niwa/commit/e9af63b2a11a8c4aeb4cdedf8c278bc732787ded))
* **windows:** start a new desktop connection after a reset ([#123](https://github.com/y3owk1n/niwa/issues/123)) ([d034224](https://github.com/y3owk1n/niwa/commit/d034224d8de8d00e0a5c1e8c8bf037a72b676758))
* **windows:** take a long text for the clipboard ([#116](https://github.com/y3owk1n/niwa/issues/116)) ([e614f62](https://github.com/y3owk1n/niwa/commit/e614f62b4589df6b3075fe139053b60a549989c2))
* **x11:** set a size that the monitor does not list ([#108](https://github.com/y3owk1n/niwa/issues/108)) ([705d744](https://github.com/y3owk1n/niwa/commit/705d744d77043402cc53a295f9ab425687b77d61))


### Performance Improvements

* **cosmic:** answer programs while a monitor draws ([#114](https://github.com/y3owk1n/niwa/issues/114)) ([e0284f7](https://github.com/y3owk1n/niwa/commit/e0284f741b70ada7b072d4eb51ac2c9d266e374c))
* **reset:** leave nothing for the machine to do after a reset ([#88](https://github.com/y3owk1n/niwa/issues/88)) ([ca3685e](https://github.com/y3owk1n/niwa/commit/ca3685eb3f7f68ea58ba259b1ee13271d4efe8ad))
* **type:** type almost four times faster ([#86](https://github.com/y3owk1n/niwa/issues/86)) ([5b22850](https://github.com/y3owk1n/niwa/commit/5b2285051d7a8af8f31fecaf88624ce1a08d1477))
* **windows:** start a new program without a wait of up to 18 seconds ([#99](https://github.com/y3owk1n/niwa/issues/99)) ([e89c5bb](https://github.com/y3owk1n/niwa/commit/e89c5bb67032a791bf5e93b5d71b03edd30c3137))
* **windows:** turn off what Windows does by itself after a reset ([#91](https://github.com/y3owk1n/niwa/issues/91)) ([c0f9ca6](https://github.com/y3owk1n/niwa/commit/c0f9ca6083ba73154fbe635525a7d4852119404e))

## 0.1.0 (2026-12-30)


### Features

* print the version with niwa --version ([#73](https://github.com/y3owk1n/niwa/issues/73)) ([7995c39](https://github.com/y3owk1n/niwa/commit/7995c399015261a3ab25941f31d599da90497bc7))
* publish releases that oku can install ([#74](https://github.com/y3owk1n/niwa/issues/74)) ([97808d2](https://github.com/y3owk1n/niwa/commit/97808d21fa924835d0a07238ef8558f63b0e7c6c))


### Bug Fixes

* **machines:** stop Firefox from showing a survey above the page ([#76](https://github.com/y3owk1n/niwa/issues/76)) ([5614c71](https://github.com/y3owk1n/niwa/commit/5614c7170052125e9d372ef041c0fbed4bd98855))
