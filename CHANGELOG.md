# Changelog

## [1.0.2](https://github.com/cacack/gedcom-cli/compare/v1.0.1...v1.0.2) (2026-12-24)


### Bug Fixes

* **deps:** bump gedcom-go to v3.29.0 ([e462cef](https://github.com/cacack/gedcom-cli/commit/e462cefe2d5a7bb66e0aa8eb669a66b3f3fd1cba))

## [1.0.1](https://github.com/cacack/gedcom-cli/compare/v1.0.0...v1.0.1) (2026-12-21)


### Bug Fixes

* **deps:** Bump github.com/spf13/pflag from 1.0.9 to 1.1.0 ([744552f](https://github.com/cacack/gedcom-cli/commit/744552ffb147e1cf33e87d4881f79386d28a4543))

## [1.0.0](https://github.com/cacack/gedcom-cli/compare/v0.14.0...v1.0.0) (2026-12-20)


### ⚠ BREAKING CHANGES

* JSON keys renamed: edit-name before/after to lines_before/lines_after; fold-publ and rewrite-dates old/new to before/after; file to media_file in the media commands, list obje and media check's references and crops; input to file in combine's inputs, conflicts and header_conflicts.
* exit codes change: media add, media set and media title refusals and merge people --links-only without family links exit 1 (were 3); a self-merge, a drop named twice and keep == drop in a --batch row exit 3 (were 2); an empty merge or fold-event --batch exits 0 (was 2); get exits 3 on an xref defined twice (was 0); fold-event exits 3 for a record or position the file does not have (was 2). A <table.tsv> line starting with # is now a comment, not data, and an add-event or move-value table with no rows and no header writes the file as read. The media add, media set and media title JSON reports gain "refused", and merge people --links-only's gains "refused".
* JSON keys are renamed or retyped across most commands (see the glossary in CONTRIBUTING.md); "" and 0 sentinels become null; chart fan's JSON no longer lists empty segments; list names' see column is empty in text, not 0, for a name that repeats none; rewrite-dates and media check print their reasons as tokens (not-a-date, phrase, continued; no-media-record, no-file, not-an-image).
* --format json output of ancestors, descendants, list, get, refs, relatives, duplicates, the chart commands, repeated-events, repeated-names, the media write commands and the merge commands is an object instead of an array; convert's validation_issues is replaced by counts and findings; combine's file keys are input; combine --prefix and --dropped no longer split on commas.
* `merge-people`, `merge-families`, `merge-sources`, `merge-repositories` and `merge-media` are now `merge people`, `merge families`, `merge sources`, `merge repositories` and `merge media`; `remove` is `strip`; `name` is `edit-name`; `chart pedigree --all` is `--continuations`. No aliases are kept. `chart pedigree` and `chart fan` `--generations N` no longer count the person: pass one less for the same chart. `--redact-living` on put, put-header, delete, the media commands or places apply now exits 2.
* **get:** get --format json no longer writes gedcom-go's structs. Each element is {type, xref, value, line, children}, children being {tag, xref, value, pointer, line, children}; keys such as Type, XRef, Names, Husband and SourceCitations are gone.
* these JSON keys are renamed (old -> new):
    - add-event, remove, retag, rewrite-dates, move-value, places apply:
      recordsChanged -> records_changed
    - convert: sourceVersion -> source_version, targetVersion -> target_version,
      dataLoss -> data_loss, validationIssues -> validation_issues
    - info: sourceSystem -> source_system, recordTypes -> record_types
    - media check: uncheckedCrops -> unchecked_crops
    - move-value: mapsRemoved -> maps_removed
    - places apply: placesRewritten -> places_rewritten, mapsAdded -> maps_added,
      mapsUpdated -> maps_updated, mapsNotPermitted -> maps_not_permitted
    - validate: relatedXref -> related_xref, minSeverity -> min_severity

### docs

* settle what the 1.0 compatibility promise covers ([ddf98d1](https://github.com/cacack/gedcom-cli/commit/ddf98d1d8f92bdacc5ba664933825d80a2f5bcb0))
* write down the v1.0 compatibility promise and shell completion ([9995650](https://github.com/cacack/gedcom-cli/commit/9995650f254a161449a3403a94d1d177573cdc86))


### Features

* **ancestors:** report citations, rated citations and parent link with --evidence ([276e7f1](https://github.com/cacack/gedcom-cli/commit/276e7f1e3ced69b548ba0d96c3685a5c55857fa2))
* **get:** write records as a CLI-owned tree of lines in JSON ([e0b5177](https://github.com/cacack/gedcom-cli/commit/e0b517763c912a9574269e896fe85dd17d3097b8))
* give before/after, file and input one meaning each ([78c8bd7](https://github.com/cacack/gedcom-cli/commit/78c8bd7dd40d8199cca77bc592a2d4849a6a0eca))
* give each JSON key one name and one type across commands ([2a4dc46](https://github.com/cacack/gedcom-cli/commit/2a4dc46866291b2fe645de4621ecb836d404aa41))
* help a newcomer find the right command and recover from mistakes ([9dcf203](https://github.com/cacack/gedcom-cli/commit/9dcf20323104a69309db462a7e3db2106312533a))
* make every JSON report an object with a shared write report ([6a60551](https://github.com/cacack/gedcom-cli/commit/6a60551eaba4dfd74a05296134634f38ac35d152))
* make exit codes and table input consistent across commands ([332e35d](https://github.com/cacack/gedcom-cli/commit/332e35dc011926fdf33ef7dc22e81e02827e6d11))
* read the GEDCOM file from stdin with - ([e6cda37](https://github.com/cacack/gedcom-cli/commit/e6cda371aecd56d23c261efbb230d41c1e6e4e9c))
* settle command and flag names before 1.0 ([1d2e402](https://github.com/cacack/gedcom-cli/commit/1d2e4020fdfdaef5f37bf6b461dd94754ac931d6))
* write every command's JSON keys in snake_case ([c88b65d](https://github.com/cacack/gedcom-cli/commit/c88b65dcb00cf2dcd42130c9434b89d5adceda2b))


### Bug Fixes

* refuse a combine --dropped report that uses the old pointer keys ([f9b0b7a](https://github.com/cacack/gedcom-cli/commit/f9b0b7a8b1871acf16312cdcc6c01062a3964e0c))

## [0.14.0](https://github.com/cacack/gedcom-cli/compare/v0.13.1...v0.14.0) (2026-12-20)


### ⚠ BREAKING CHANGES

* `--records` and `--records-from` are removed from `remove`, `hoist`, `fold-publ` and `keep-latest-chan`: give the xrefs after the command's other arguments, or "-" to read them from stdin. `list --tag <path> <file> values` is now `list <file> values <path>`.
* `media add` no longer takes --to and --path, and `media set` no longer takes --obje and --path: give the xref and the path as arguments after the file. --batch files are unchanged.
* a command that cannot run (unreadable file, decode error, no such record, malformed table) exits 3, not 1. Exit 1 is kept for a command that ran and reported a problem; README "Conventions" lists what makes each command exit 1.
* `relatives --format json` with one xref, and `merge-people`, `merge-families`, `merge-sources`, `merge-repositories` and `merge-media --format json` with one pair, write an array holding the one object they wrote before. Read `.[0]` or `.[]` where a script read the object.

### Features

* exit 1 for a report that says no, 3 for a command that could not run ([5da6955](https://github.com/cacack/gedcom-cli/commit/5da69555d85261556d26043e8621aa77a1a3939d))
* media add and media set take the record and the path as arguments ([070c0de](https://github.com/cacack/gedcom-cli/commit/070c0de542f108c2d9377b73fa9e4ecd5aa88ffc))
* **merge-people:** add --links-only to take only drop's family links ([8664d53](https://github.com/cacack/gedcom-cli/commit/8664d53f5c5c506f7fa585b09fa73cffcdf92891))
* skip comment lines in xrefs read from stdin ([720e93f](https://github.com/cacack/gedcom-cli/commit/720e93f23bcde5192f54d9a582335897ed7e8224))
* take record filters and list values' tag path as arguments ([3ba9c8d](https://github.com/cacack/gedcom-cli/commit/3ba9c8d19f4928164cbb877c8e116748a1a6acbc))
* write one JSON shape from relatives and the merge commands ([f3f0922](https://github.com/cacack/gedcom-cli/commit/f3f0922f516a3ba1ec0e4335542f041811488cf7))


### Bug Fixes

* **deps:** build with Go 1.27.5 for GO-2026-7038 ([3416577](https://github.com/cacack/gedcom-cli/commit/3416577601b0661ca05e5470244ceacf31accc27))
* escape a file's control characters when writing to a terminal ([be642dd](https://github.com/cacack/gedcom-cli/commit/be642dd5174175d6e8ebbbeabd2bff0fc01a7ce1))
* remove the temporary file when a write is interrupted ([4429beb](https://github.com/cacack/gedcom-cli/commit/4429beb32d7cefa63e98bdecc8e6ac9c6a34e939))


### Performance

* buffer the file a write command writes ([3194936](https://github.com/cacack/gedcom-cli/commit/31949361a00db982db750730096211618f794d2f))

## [0.13.1](https://github.com/cacack/gedcom-cli/compare/v0.13.0...v0.13.1) (2026-12-06)


### Bug Fixes

* **put-header:** read the header with the library's DecodeHeader ([8cb8182](https://github.com/cacack/gedcom-cli/commit/8cb8182d5d42d421b92af6906393d2c2cb874cbf))

## [0.13.0](https://github.com/cacack/gedcom-cli/compare/v0.12.1...v0.13.0) (2026-12-05)


### Features

* **ancestors:** number ancestors in Ahnentafel order with --number ahnentafel ([5c4a22a](https://github.com/cacack/gedcom-cli/commit/5c4a22a2c9823bed54cfe2a584d7d2e8ffd0231d))
* **chart:** add chart descendants, drawing a drop-line chart of a person's descendants as SVG ([99c6b7a](https://github.com/cacack/gedcom-cli/commit/99c6b7a7edab14f0ce3eac88a04d11f2e7b799d1))
* **chart:** add chart fan, drawing a fan chart of a person's ancestors as SVG ([c63845e](https://github.com/cacack/gedcom-cli/commit/c63845e78523515745652004d4a9bc34e52b5c28))
* **chart:** add chart pedigree, drawing a box pedigree chart as SVG ([24ec8d6](https://github.com/cacack/gedcom-cli/commit/24ec8d663a031861efe3d8e73f9ff05b1954ea7e))
* **chart:** add chart tree, writing the whole tree as a Graphviz DOT graph ([68eaa12](https://github.com/cacack/gedcom-cli/commit/68eaa12bfc1140ac9ed454f48434aceb62072740))
* **descendants:** number descendants in Register or NGSQ style with --number ([3247796](https://github.com/cacack/gedcom-cli/commit/3247796c0fddcaec359c724b60e6c2fa89d42bf4))


### Bug Fixes

* **ancestors:** size the Ahnentafel depth cap to int and document the first-family rule ([9f12393](https://github.com/cacack/gedcom-cli/commit/9f12393fbae3d372e2ed628416930ae094ec65b5))
* **chart:** reject a missing --all -o directory and share the input guard ([4cb510e](https://github.com/cacack/gedcom-cli/commit/4cb510e18246308a4b3a4aadf4a2a71861bf7e5a))
* **chart:** state chart descendants' JSON types and tie its people to descendants ([f4d362b](https://github.com/cacack/gedcom-cli/commit/f4d362b616e1b81c35237e828fd8464693e5e62f))
* **descendants:** list a doubled FAMS or CHIL link once in --number ([4de3b8d](https://github.com/cacack/gedcom-cli/commit/4de3b8d4ca9e6c10f721d889bce08c080643ff41))

## [0.12.1](https://github.com/cacack/gedcom-cli/compare/v0.12.0...v0.12.1) (2026-12-02)


### Bug Fixes

* **media:** give a new OBJE record the xref after the highest ([eae588c](https://github.com/cacack/gedcom-cli/commit/eae588c280820611917fb1be1820b1147cc70469))
* **media:** number new OBJE records from one scan per run ([204dd18](https://github.com/cacack/gedcom-cli/commit/204dd18b11893450a5792be86ce531eda91e479b))
* **merge-media:** fold a FILE whose FORM keep holds with lines under it ([c150021](https://github.com/cacack/gedcom-cli/commit/c150021fb643a1c74e5192c7fb8f471e536c9596))

## [0.12.0](https://github.com/cacack/gedcom-cli/compare/v0.11.0...v0.12.0) (2026-11-30)


### Features

* **fold-publ:** fold a source's PUBL DATE and PLAC into the PUBL text ([1acddbb](https://github.com/cacack/gedcom-cli/commit/1acddbbec371a770aa1ad5631f02d73cebf9629b))
* **hoist:** move the lines at a tag path up to their record ([3ad5f3b](https://github.com/cacack/gedcom-cli/commit/3ad5f3b8b15129c4b66eea4567078a669e3f973a))
* **keep-latest-chan:** keep a record's latest CHAN and remove the rest ([16e43fc](https://github.com/cacack/gedcom-cli/commit/16e43fc7a7eb60ee674df303f98ac8208d31c47b))


### Bug Fixes

* **keep-latest-chan:** report a removed CHAN's SNOTE and only removed notes ([9af6ad5](https://github.com/cacack/gedcom-cli/commit/9af6ad5d6b2603f9c1173471a89fdf58ac90d121))

## [0.11.0](https://github.com/cacack/gedcom-cli/compare/v0.10.0...v0.11.0) (2026-11-30)


### Features

* add rewrite-dates, which writes DATE values in the GEDCOM 7.0 form ([5106e48](https://github.com/cacack/gedcom-cli/commit/5106e489b3d91988bf7d3f6813bc28d1de7bac28))
* **add-event:** add dated, cited events to records from a table ([ed95c25](https://github.com/cacack/gedcom-cli/commit/ed95c25424d66eb7824d40d72aa06f34b0195531))
* **descendants:** follow birth links only by default, with --all-links ([e8afa13](https://github.com/cacack/gedcom-cli/commit/e8afa134586cf44236eeadb7133bb14e468725ac))
* **list:** add --living-reason to name the rule and event that decide living ([ccddd3e](https://github.com/cacack/gedcom-cli/commit/ccddd3e6370d872cf4564cb7a1a7dbfe56c2b897))
* **media:** link a media file from a citation inside a record ([3e2d1e3](https://github.com/cacack/gedcom-cli/commit/3e2d1e3685517ffae9b0f315e7159db22038f3cc))
* **media:** report a CROP that lies outside its image ([af3a54b](https://github.com/cacack/gedcom-cli/commit/af3a54b2db996b4c6d8413c7f59a66f0e8157aea))
* **media:** set the title of an existing OBJE record ([5210c5e](https://github.com/cacack/gedcom-cli/commit/5210c5ec0a13769277ab084794fc2ff9e0d38dd0))
* **merge-media:** fold one multimedia record into another ([4224a23](https://github.com/cacack/gedcom-cli/commit/4224a23950a42ec0016107b3551a7051e4ee7418))
* **refs:** list the media links under a source's citations with --media ([f150984](https://github.com/cacack/gedcom-cli/commit/f150984c20570e638dc76fee3a620c4d5cbc94fa))
* **remove:** delete every structure at one tag path ([17dc270](https://github.com/cacack/gedcom-cli/commit/17dc2706a1a47cea2a3963deab0303e07bf9c89e))


### Bug Fixes

* **add-event:** always report a refused event's existing line in JSON ([756edad](https://github.com/cacack/gedcom-cli/commit/756edadf515dbba8cf06f0ac4033f6ab21a7ce3a))
* **deps:** update gedcom-go to v3.19.0 ([dd10dea](https://github.com/cacack/gedcom-cli/commit/dd10deaa95c4eb38a296cbfa014ea1e6460c8842))
* follow birth links only in ancestors and mark step half-siblings ([aadb5ad](https://github.com/cacack/gedcom-cli/commit/aadb5ad7570037beef61f6d40ea3c1772388bd95))
* **media:** keep media title to the named FILE of a multi-file record ([10983a3](https://github.com/cacack/gedcom-cli/commit/10983a334c70c4d729edc6cddf5995f1d9705eca))
* **media:** refuse an --in path whose tags are not GEDCOM tags ([a9b8f30](https://github.com/cacack/gedcom-cli/commit/a9b8f30dcda605083f8c5a2d91379172a80142f9))
* **merge-media:** redact dropped link lines of a living person's collapsed link ([4c59f3d](https://github.com/cacack/gedcom-cli/commit/4c59f3db93f724fc59d73224fdc6fdb31eb5eca9))
* **refs:** redact a --media PAGE by the record the citation sits in ([d8c1ddc](https://github.com/cacack/gedcom-cli/commit/d8c1ddcfcd4217d8694bb8225758a0e90fd65bb1))
* **remove:** reject a --records-from file that lists no xrefs ([5e79ecc](https://github.com/cacack/gedcom-cli/commit/5e79eccb878b3457bdcae4b18363be6dd92c64c3))
* **validate:** run the library's grammar check ([220bee3](https://github.com/cacack/gedcom-cli/commit/220bee3e65edaf54d24668eeecc03a81e75b648d))

## [0.10.0](https://github.com/cacack/gedcom-cli/compare/v0.9.0...v0.10.0) (2026-11-29)


### Features

* add fold-event, which folds one named event of a record into another ([1dfac4d](https://github.com/cacack/gedcom-cli/commit/1dfac4d621a7ad7dc904addeb71bce405c4dc451))


### Bug Fixes

* **deps:** update gedcom-go to v3.18.0 ([00c2186](https://github.com/cacack/gedcom-cli/commit/00c218663f17ba62f0a3bfeb3a2f46673aacc8e8))

## [0.9.0](https://github.com/cacack/gedcom-cli/compare/v0.8.0...v0.9.0) (2026-11-28)


### Features

* add list --with, which adds chosen tag paths as columns ([e9baf30](https://github.com/cacack/gedcom-cli/commit/e9baf30e74aeee3495cb524743dcdce16d84aec0))
* add media set, which sets the FILE of an existing OBJE record ([cef7d43](https://github.com/cacack/gedcom-cli/commit/cef7d43a0c636097477c6c4dfd42fafcd4053b09))
* add move-value, which moves event lines' values into their PLAC, ADDR or a NOTE from a table ([69ff9cf](https://github.com/cacack/gedcom-cli/commit/69ff9cfc878508d34eef0887ac25b250c986f242))
* add refs, which lists the records that point at an xref ([734668b](https://github.com/cacack/gedcom-cli/commit/734668bdbc79ef5210ffc3f241a1950b0bc25792))
* add repeated-events, which reports and folds events a record holds twice ([d755280](https://github.com/cacack/gedcom-cli/commit/d755280af55d92cdc4fbec6a192c1ef03076dd69))
* add repeated-names, which reports and folds names a person holds twice ([d187a65](https://github.com/cacack/gedcom-cli/commit/d187a650a41d92ab5a6811f016492eca52020c8d))
* add retag, the bulk rename of every line at one tag path ([b765424](https://github.com/cacack/gedcom-cli/commit/b765424ceb8c4021c599f39a08afd4921ca5730c))
* add validate --style and --skip-style for personal-name style checks ([dc8750f](https://github.com/cacack/gedcom-cli/commit/dc8750f0aa49a91704f1d91401803560f296d4c9))
* let media add --batch rows carry their own FORM ([ad24046](https://github.com/cacack/gedcom-cli/commit/ad24046fa7193091e2c5e5c8fa00802f30c73f76))


### Bug Fixes

* refuse prepend PLAC onto a PLAC with a FORM or TRAN, and reject an empty move-value table ([42d7299](https://github.com/cacack/gedcom-cli/commit/42d7299fbacf30a298610d84084bc9bbc5d91e3d))
* reject a --with path given twice, and test every record type's columns ([7ca4655](https://github.com/cacack/gedcom-cli/commit/7ca465574c8806c9b443b0f6406499075f34c173))
* report the FILE media set leaves, and test its FORM handling ([80965ed](https://github.com/cacack/gedcom-cli/commit/80965ed3d2b6b57994b6d526b54dac42046873c0))

## [0.8.0](https://github.com/cacack/gedcom-cli/compare/v0.7.0...v0.8.0) (2026-11-25)


### Features

* add name command to edit one of a person's names ([65f8c86](https://github.com/cacack/gedcom-cli/commit/65f8c86a3987df0aa0493d9ec7bfea4bc2525759))
* add places apply to rewrite PLAC values and set MAP from a place table ([9de4e11](https://github.com/cacack/gedcom-cli/commit/9de4e11f7205af4f9c937cddb0de82b962f221f5))
* add put-header to replace a file's header ([29058cf](https://github.com/cacack/gedcom-cli/commit/29058cf4906d35710797cab257a480e77be1a8d5))
* **get:** read xrefs from stdin with -, as relatives and extract do ([c512ce2](https://github.com/cacack/gedcom-cli/commit/c512ce2ae84de9575ce3e1698efcb2dabb2aa52a))
* keep the input's source as HEAD.SOUR.DATA when stamping a 5.x header ([f93c524](https://github.com/cacack/gedcom-cli/commit/f93c5244101ad47c7f95b99e47757de95e712cca))
* **list:** list every NAME line with its parts and flag repeated names ([8bcfe38](https://github.com/cacack/gedcom-cli/commit/8bcfe386327cc429d4a299779d47425d167e6ac6))
* merge many pairs in one run of the merge commands ([a33a1d2](https://github.com/cacack/gedcom-cli/commit/a33a1d275f4aa7579ae164cbe224c6e1e2d5c298))
* stamp the header of files combine and extract write ([c0baff4](https://github.com/cacack/gedcom-cli/commit/c0baff469d1e3daceb88bd1c3a09dc9a83107a59))
* **validate:** give decode findings the xref of the record they are in ([36659c2](https://github.com/cacack/gedcom-cli/commit/36659c2e69eaa2626ff57257e3c113f4ecb04004))


### Bug Fixes

* drop a NAME's CONC and CONT lines when name sets its value ([7e4da74](https://github.com/cacack/gedcom-cli/commit/7e4da744462824d82b3e63ed888564a6e8e55886))
* leave a PLAC continued on CONC or CONT lines unmatched in places apply ([cb27506](https://github.com/cacack/gedcom-cli/commit/cb27506495928fdc5b89c4425014926d595ce7c8))
* let put-header take back the header get prints for a non-UTF-8 file ([efa16dd](https://github.com/cacack/gedcom-cli/commit/efa16dd92562d2760de2cc18ff08ab047bb8f94e))
* make --stamp on put and merge replace only the header SOUR ([bc17214](https://github.com/cacack/gedcom-cli/commit/bc172147d3165ac10a9b5a5ae14eb34be1b85b45))
* reject a merge --batch file with no pairs ([bdc4809](https://github.com/cacack/gedcom-cli/commit/bdc480913c7b9392236aacedd8a6386b913ff372))

## [0.7.0](https://github.com/cacack/gedcom-cli/compare/v0.6.0...v0.7.0) (2026-11-24)


### Features

* **duplicates:** add --relatives and state what the score is built from ([f0b403c](https://github.com/cacack/gedcom-cli/commit/f0b403c61bf328a157904f6cbf99c63ce04f14ce))
* **get:** print the header with HEAD ([813db58](https://github.com/cacack/gedcom-cli/commit/813db583f7335bac79db9af965d2586cf0073ae8))
* **list:** count tag paths with tags and one path's values with values ([7c56ecb](https://github.com/cacack/gedcom-cli/commit/7c56ecb0e70c16df11caac9ff2ee17151b119587))
* **merge:** add merge-sources and merge-repositories ([0da3a45](https://github.com/cacack/gedcom-cli/commit/0da3a45c0068082882b72bda0eca80d7f5bb1341))
* **validate:** report family links the other record does not point back to ([a6013d5](https://github.com/cacack/gedcom-cli/commit/a6013d51299543e5b279b1a4968c459f9145ce89))


### Bug Fixes

* **combine:** keep the first file's header alone ([10926b4](https://github.com/cacack/gedcom-cli/commit/10926b41d0a10c96b36df9fdb5b4333792ef38e4))
* **descendants:** ignore a family link only one side records ([b18285e](https://github.com/cacack/gedcom-cli/commit/b18285e183d031032ea2821175942ac2f4cac25a))

## [0.6.0](https://github.com/cacack/gedcom-cli/compare/v0.5.0...v0.6.0) (2026-11-24)


### Features

* group duplicate pairs and report relatives for many people ([9577b98](https://github.com/cacack/gedcom-cli/commit/9577b98826428de71092b0ae45fe6a57d4809aea))
* **list:** add subm, note and snote types; give get --format json a Type ([6c81de8](https://github.com/cacack/gedcom-cli/commit/6c81de8d1abeb3fcaf87aae07ed34c7a02575379))
* **merge:** fold same-date events with --fold-events ([83c1fc3](https://github.com/cacack/gedcom-cli/commit/83c1fc3855531d80cbd7047323a899efe008240b))


### Bug Fixes

* **convert:** hide renamed xrefs of the living under --fail-on-loss ([eb80860](https://github.com/cacack/gedcom-cli/commit/eb808600589e1dfa20d803ff473148d5ee91330a))
* **convert:** honor --redact-living in the report ([f525018](https://github.com/cacack/gedcom-cli/commit/f525018767549ddce7addf623e310ed0060e922c))
* **get:** reject a typed entity that is not a JSON object ([a7f9875](https://github.com/cacack/gedcom-cli/commit/a7f98751b5e13efaadb115cd550407f66234f0d8))

## [0.5.0](https://github.com/cacack/gedcom-cli/compare/v0.4.0...v0.5.0) (2026-11-24)


### ⚠ BREAKING CHANGES

* **combine:** --strategy prefix now renames every record of each file after the first, not only colliding xrefs. Use --strategy renumber to rename only collisions.

### Features

* **combine:** prefix every record of a later file ([4ad296e](https://github.com/cacack/gedcom-cli/commit/4ad296ea133a3160596c147f59c13e5ac3990d93))


### Bug Fixes

* **combine:** keep CHIL order when zipping extracts ([23aa542](https://github.com/cacack/gedcom-cli/commit/23aa54204f69dd4c93985c8299cb078e93aef9a7))
* route media add and convert through the shared output path ([58979e7](https://github.com/cacack/gedcom-cli/commit/58979e71d46b88491e33e08c486ca99dae3c0719))

## [0.4.0](https://github.com/cacack/gedcom-cli/compare/v0.3.0...v0.4.0) (2026-11-24)


### Features

* list the distinct places in a file ([317a23e](https://github.com/cacack/gedcom-cli/commit/317a23eb6880ff269365708684862cf6370f2ef6))


### Bug Fixes

* report an empty FILE as empty in media check ([b95ef08](https://github.com/cacack/gedcom-cli/commit/b95ef08399b99b315f2c12787ee1087e56d4b68f))

## [0.3.0](https://github.com/cacack/gedcom-cli/compare/v0.2.0...v0.3.0) (2026-11-24)


### Features

* add a duplicates command for likely-same people across two files ([9b4aee0](https://github.com/cacack/gedcom-cli/commit/9b4aee0efe8966f454fb107cf6077ca81b309bfe))
* add an extract command that writes a branch of the tree to its own file ([d319229](https://github.com/cacack/gedcom-cli/commit/d319229c3a891b3e13fab3862f4679d4c7f6a0bc))
* add ancestors and descendants commands ([f27f3ed](https://github.com/cacack/gedcom-cli/commit/f27f3ed5a1ce51e10f6b58ce05456d19a1c8e335))
* add merge-people and merge-families ([ac4fa46](https://github.com/cacack/gedcom-cli/commit/ac4fa46c03ca37e8ce3328c6a7ecdd898242ccc1))
* add put and delete commands to replace, add or remove records ([fa30463](https://github.com/cacack/gedcom-cli/commit/fa3046391ff1ea383abd574790cca1014236ee03))
* **combine:** join GEDCOM files into one, zipping records they share ([8f2e34d](https://github.com/cacack/gedcom-cli/commit/8f2e34da9041581f467269982889ec4f6b7f9984))
* **convert:** rewrite a file as GEDCOM 5.5.1 or 7.0, in UTF-8 ([cd88117](https://github.com/cacack/gedcom-cli/commit/cd88117c0c8463fe5b0370e73149011fa8c2f1ae))
* **diff:** compare two versions of a file record by record ([60d2d7d](https://github.com/cacack/gedcom-cli/commit/60d2d7dc77290f116b195efcf017cf689b4da546))
* mark presumed-living people and redact them on request ([fc8d1b0](https://github.com/cacack/gedcom-cli/commit/fc8d1b033286d84d2973f3b45ee1fe8e25602f42))
* **media:** check FILE references and attach media to records ([81fb62d](https://github.com/cacack/gedcom-cli/commit/81fb62d0eaa9a9e6cb56c613d556983e84d70579))
* **relatives:** print a person with their parents, siblings, spouses and children ([dc5343e](https://github.com/cacack/gedcom-cli/commit/dc5343e155eb9e84c52d46ea3e1c6b59bd44b0ff))


### Bug Fixes

* apply duplicates --min-score to the printed score ([2b73b3f](https://github.com/cacack/gedcom-cli/commit/2b73b3f0fc17c38059e2999e3c5d3d13acc48fd5))
* **combine:** warn on dropped header values and qualify the one-file claim ([5cf1479](https://github.com/cacack/gedcom-cli/commit/5cf1479b4fadcabe59d9c659fa0de52dbfc9fe01))
* **combine:** write through the shared output path like the other write commands ([bbf5d6f](https://github.com/cacack/gedcom-cli/commit/bbf5d6f0bffc28d2bfbb5130132653c143864768))
* **convert:** report decode diagnostics and replace the output atomically ([340ddb1](https://github.com/cacack/gedcom-cli/commit/340ddb1c840c595aea59ca7e24c5e5da73ec605d))
* keep output permissions and tighten extract's stdin and stderr contract ([c42db80](https://github.com/cacack/gedcom-cli/commit/c42db80a0dc1e9580f76ed609f522f990b0c9e0f))
* **media:** follow a symlinked root and keep references inside it ([37504b5](https://github.com/cacack/gedcom-cli/commit/37504b5c16c9878698de3d4c5fb05ea49a9aaa52))
* **merge:** write through the shared output path like the other write commands ([e80a98d](https://github.com/cacack/gedcom-cli/commit/e80a98dd4e70782ce2080bb18c30b827a1dd041e))
* refuse duplicate xrefs in delete and guard the records file from -o ([20b3573](https://github.com/cacack/gedcom-cli/commit/20b35732e43e48d731bca94f9a9c96384237781a))
* **relatives:** honor --redact-living and report living ([c00af93](https://github.com/cacack/gedcom-cli/commit/c00af935ae01ef8c66927b5b70010df1e90c942d))
* **relatives:** ignore spouse links the family does not return ([f31a988](https://github.com/cacack/gedcom-cli/commit/f31a988051541b8d03284664f5bc7e3368aa6258))
* skip walk results that do not resolve to an individual ([70fb23d](https://github.com/cacack/gedcom-cli/commit/70fb23d74e7dab969b37d7c04cd6b906b72b20ba))
* state what --redact-living leaves visible ([8a23031](https://github.com/cacack/gedcom-cli/commit/8a230316c033400898aebf1ada6281b8a5a9795c))

## [0.2.0](https://github.com/cacack/gedcom-cli/compare/v0.1.0...v0.2.0) (2026-11-23)


### Features

* **get:** print records by xref ([70d82eb](https://github.com/cacack/gedcom-cli/commit/70d82eb42acd48b674d7a6045363909f4cf4174f))
* **list:** enumerate records of a type ([6ee5a3d](https://github.com/cacack/gedcom-cli/commit/6ee5a3d3f4fe70aabb0a6fb92d3644a57219dabd))
* **validate:** report decode diagnostics and validation issues ([054994d](https://github.com/cacack/gedcom-cli/commit/054994d2228e26b30d8f21f9b1da14759b8dfcac))

## 0.1.0 (2026-11-23)


### Features

* publish release binaries with release-please and GoReleaser ([5ea5dce](https://github.com/cacack/gedcom-cli/commit/5ea5dce7380bb452699f749246f759ee47a172e6)), closes [#6](https://github.com/cacack/gedcom-cli/issues/6)
