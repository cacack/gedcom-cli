# Contributing

`gedcom` is a thin wrapper over the
[gedcom-go](https://github.com/cacack/gedcom-go) library. Read
[CONSTITUTION.md](CONSTITUTION.md) before proposing a command: it sets the
direction, the principles and what the tool will not do. Building, commits,
pull requests and releases are covered in README
["Development"](README.md#development).

## Where the code lives

- `cmd/gedcom/main.go` only calls `cli.Run`.
- Commands live in `internal/cli/`, each registered in `newRootCmd`
  (`root.go`), or on its parent command for a subcommand. A command usually
  has a file of its own, named after it, with its tests beside it in
  `<name>_test.go`. Commands that share most of their code may share a file
  (`merge.go` holds the `merge` group and its commands), and a command group
  may keep its subcommands in one file or split them into one file each.
- Code shared by commands: `root.go` (exit codes, `usageError`, `--format`,
  and `optString` and `optInt`, which are `null` in JSON when empty),
  `living.go` (`--redact-living`) and `write.go` (reading a file to write it
  back, `-o`, and stamping the header with `--stamp` or `--keep-header`).

## No GEDCOM logic here

A command wraps library calls. A missing capability or a library bug is an
issue on [cacack/gedcom-go](https://github.com/cacack/gedcom-go/issues), not a
workaround in this repository.

The library is consumed as a released version in `go.mod`. To develop against
a local checkout, create a `go.work` in the repository root; it is gitignored:

```sh
go work init . ../gedcom-go   # the path to your gedcom-go checkout
```

Never commit a `replace` directive. A change that needs unreleased library
code waits for the library release, then bumps the version in `go.mod`.

## Adding a command

Every command keeps the contracts in README
["Conventions"](README.md#conventions). The table shows where each is
implemented and which test holds it. Once released, a command's names, flags,
JSON and exit codes are held to README
["Compatibility"](README.md#compatibility): breaking them needs a new major
version.

| Rule | Use | Held by |
| --- | --- | --- |
| The help carries a summary and a runnable `Example`; coding agents learn the tool from `--help`. | `Short` and `Example` on the `cobra.Command` | `TestCommandsDocumented` (`cli_test.go`), for every command and subcommand |
| The root help lists a top-level command under one of its groups. | Add the command to a group in `newRootCmd` (`root.go`); a common synonym of its name goes in `SuggestFor`, which the unknown-command error suggests from | `TestRootHelpGrouped` and `TestUnknownCommandSuggests` (`cli_test.go`) |
| A wrong number of arguments is a usage error ending with the command's usage line. | `exactArgs` or `minArgs` in `Args`, or `argCountError` for a count a custom `Args` checks, such as `--batch` given beside more than the file (`root.go`); a group command's `Args` is `noSubcommand` | `TestArgCountUsageLine` (`cli_test.go`), for every command |
| Results go to stdout and diagnostics to stderr; `--format json` works; the exit code is `ExitOK`, `ExitFound` (the report says no), `ExitUsage` or `ExitError` (README "Conventions"). | `outputFormat`; `usageError` for a mistake in the invocation and `found` for the summary of a report that says no (`root.go`) | The command's own tests, run through `Run` with the `run` helper (`cli_test.go`): text, JSON and exit codes |
| JSON keys are snake_case (`records_changed`, not `recordsChanged`). | `json` tags on the report structs | `TestJSONKeysSnakeCase` (`cli_test.go`), for every `json` tag in `internal/cli` |
| A `--format json` report is one object, never a bare array, so a key can be added to it. A write command's report starts with `input`, `output`, `written`, `stamped` and `stamped_from`. | A report struct for every command; a write command's embeds `writeReport` (`write.go`) | `TestJSONGolden` (`golden_test.go`): every golden file is an object, and a row that writes (`-o`) has those keys. A write command needs such a row, as `repeated-events --fold` has |
| A JSON key has one meaning and one type across every command, as the [key glossary](#json-keys) gives them. | Reuse a key the glossary has for the same thing; add a row for a new key | `TestJSONGlossary` (`glossary_test.go`): fails for a key of a golden file or of a `json` tag that the glossary lacks, and for a key with two types across the golden files or a type other than its row's |
| A repeatable flag that takes paths or free text is a `stringArray`, one value per flag, so a value may hold a comma. | `StringArray`, not `StringSlice` | `TestSurfaceGolden` shows the flag's type |
| Command names, flags, JSON keys and JSON shapes change only on purpose. | Golden files in `internal/cli/testdata/golden/` | `TestSurfaceGolden` (every command and flag) and `TestJSONGolden` (each command's `--format json`) in `golden_test.go`: add the command to `TestJSONGolden`'s table, which fails for a command with no row, with an input that gives a non-empty report. A change meant to show rewrites the golden files with `go test ./internal/cli -run 'TestSurfaceGolden\|TestJSONGolden' -update`; review their diff |
| `--redact-living` is honored, or rejected, never ignored. | Decode through `openDocument` (`living.go`). A command that must see the whole file (`validate`), or that writes one, redacts its results with `hiddenRecords` instead. Only `extract` and `combine` redact the file they write (README "Conventions"). A command with nothing to redact is listed in `withoutRedaction` (`living.go`), which rejects the flag with a usage error. | `TestRedactLiving` (`living_test.go`): add the command to its table; the test fails for a command with no row and not in `withoutRedaction`, whose commands `TestRedactLivingRejected` runs. A new write command also goes in `TestRedactLivingWholeFiles`, or redacts its file and says so in the README |
| `-` reads the file from stdin, and may stand for one argument only. | Decode through `decodeFileWithOptions` (`root.go`), which every decode path ends in; name the input in a report with `inputName` and the output with `outputName` (`write.go`). List the arguments that read stdin in `stdinArgs` (`root.go`); the help note and the usage error come from it. | `TestStdinFile` and `TestStdinArgs` (`stdin_test.go`): add the command to `TestStdinFile`'s table; both fail for a command with no row |
| A list of xrefs reads `-` from stdin. | Write it `<xref\|->...` in `Use`, list it in `stdinArgs`, and read it with `readXRefs` (`extract.go`) | `TestXRefListsReadStdin` (`stdin_test.go`), for every `<xref>...` or `<drop>...` in a `Use` |
| A refused edit exits `ExitFound` with its report, never `ExitError`: the report lists what was refused, under `refused` in JSON, each with a `reason` the help lists. | `found` (`root.go`) on the report's summary | The command's own tests |
| An input file is never written to; a command that changes data writes a new file. | `addOutputFlag`, `outputPath` and `writeOutput` (`write.go`) | The command's own tests |
| A write command keeps the file's layout: with no change requested, its output is byte-identical (CONSTITUTION.md C2). | Decode with `decodeForWrite`, encode with `encodeDocument` (`write.go`) | `TestRoundTripByteIdentical` (`roundtrip_test.go`): add the command to `writeCommands`. A command that always changes the file goes in `changingWriteCommands` instead, naming its own test that only the lines it means to change differ. `TestWriteCommandsListed` fails for a command with an `--output` flag in neither; a `chart` command, which writes a graph, not GEDCOM, is exempt. |
| What a command acts on is an argument, in this order: the file, then xrefs, tag paths or a table. A choice is a flag, required only when no default is safe (`convert --to`, `combine --strategy`). `--batch <tsv>` is the many-rows form of a command's own arguments, and with it the file is given alone; a command that only takes a table takes `<table.tsv>`, with a header row. | `Use` and `Args` on the `cobra.Command` | Review |
| Both table forms skip the same lines, and a bad row is a malformed table: exit `ExitError`, never `ExitUsage`, every bad row named by line. An empty table writes the file as read (README "Conventions"). | `readBatch` for `--batch`, `tableLine` for a `<table.tsv>` (`write.go`) | `TestTableComments` (`table_test.go`); the command's own tests for its bad rows |
| Test data is synthetic: no real people. | Fixtures in `internal/cli/testdata/` | Review |

Document the command in README "Usage" as well.

## JSON keys

Every key of every `--format json` report has one meaning and one JSON type,
listed here. Before naming a key, find the thing it holds below and reuse its
name; a new key gets a row. `TestJSONGlossary` reads this table.

Names follow three rules:

- A key is a word, not a GEDCOM tag: `family`, `pedigree` and `given`, not
  `famc`, `pedi` and `givn`.
- How many a thing holds is `<noun>_count` (`record_count`, `child_count`);
  how many an edit changed is `<noun>_<verb>` (`lines_moved`,
  `records_changed`). A count never shares a name with a list.
- A record named by its xref is `xref`, several are `xrefs`; a pointer is
  `from`, `path` and `to`; a row is identified in a `see` by the key that
  numbers it (`number`, `daboville`, `position`).

Absent values follow one rule:

- A key a report has is always present. Only a flag adds keys
  (`ancestors --evidence`, `list --living-reason`, `list --with`,
  `media check --unreferenced`, `merge people --links-only`), and a key may
  belong to one command of a group (`merge people`'s `candidates`).
- A list with nothing in it is `[]`, never `null` or left out.
- A single value that does not apply, or is not known, is `null`: a record's
  missing date, the header where a record would be, a line with no line
  number. `""` and `0` are values, never "none". A string field that may be
  empty is an `optString`, a line number or position that may be 0 an
  `optInt` (`root.go`), and another value that may be absent a pointer.
- A `reason` or `action` is a lowercase token that the command's help lists.

Types: `string`, `number`, `boolean`, `object` (keys of its own, in this
table), `array of` a type, `map of` a type (an object whose keys are data,
such as xrefs or paths), and `or null`.

| Key | Type | Meaning |
| --- | --- | --- |
| `a`, `b` | object | The two sides of a `duplicates` pair: a person of file A and of file B (`list indi`'s keys) |
| `a_xrefs`, `b_xrefs` | array of string | The xrefs of a `duplicates --groups` group's people in file A and in file B |
| `action` | string | What a command did with one row: `media add`'s `created`, `linked` or `unchanged`; `media set`'s and `media title`'s `set`, `replaced` or `unchanged` |
| `added` | array of object | What was added: the records `put` added and `diff` finds only in the new file, each with `xref` and `type`; the lines of a `diff` hunk only the new file has |
| `after`, `before` | string or null | A value after and before an edit: a DATE `rewrite-dates` rewrote, a PUBL `fold-publ` folded into |
| `ancestors` | array of object | `ancestors`' rows |
| `approximated` | array of object | Values `convert` mapped to a near equivalent |
| `author` | string or null | A source's AUTH (`list sour`) |
| `birth`, `death`, `marriage` | string or null | The date of the event, as written |
| `birth_place`, `death_place`, `marriage_place` | string or null | The place of the event, as written |
| `born_from`, `born_to` | number or null | The span of birth years of a generation (`chart tree`) |
| `boxes` | array of object | The boxes of a chart: of one chart in `chart pedigree`, the descendants' places in `chart descendants` |
| `candidates` | array of object | Families the kept person is a spouse in twice with one partner, candidates for `merge families` |
| `carried_forward` | boolean | Whether a descendant's children are listed under them (`descendants --number`) |
| `chan_lines` | array of number | The input lines of the CHANs a `keep-latest-chan` skip is about |
| `changed` | array of object | Records changed: `diff`'s records, `hoist`'s records, `keep-latest-chan`'s records |
| `changes` | array of object | The hunks of one changed record in `diff` |
| `chart` | number | A chart's number in `chart pedigree` |
| `charts` | array of object | `chart pedigree`'s charts |
| `child_count` | number | The number of a family's children (`list fam`) |
| `child_numeral` | string or null | A child's lowercase roman numeral in a descendant report |
| `children` | array of string | The xrefs of a family's children (`chart tree`, `chart descendants`) |
| `citation` | string or null | The tag path, with positions, of the citation `media add --source` linked from |
| `citation_count` | number or null | The number of citations: on a person's record (`ancestors --evidence`, null on a row that repeats an earlier one), under a NAME (`list names`) |
| `citations` | array of object | An event's citations in `add-event`, each with `source` and `page` |
| `citations_added` | number | The SOUR lines `add-event` added |
| `code` | string | A finding's code, as the library gives it |
| `collapsed` | array of object | Pointers a merge removed as duplicates of one the kept record holds |
| `conflict` | boolean | Whether a moved substructure's tag was one the kept record already held |
| `conflicts` | array of object | What could not be reconciled: records `combine --strategy zip` could not join, people `chart tree` places in two generations |
| `context` | string or null | The text a decode finding was read from |
| `continued_on` | number or null | The chart a pedigree box is continued on |
| `continues` | object or null | The box of an earlier chart that a pedigree chart continues: `chart` and `number` |
| `count` | number | How many: uses of a place, tag path or value (`list`), transformations of a kind (`convert`) |
| `counts` | object | Findings by severity: `error`, `warning`, `info` |
| `crop` | object | A media crop: `left`, `top`, `width`, `height` |
| `crops_outside` | array of object | Crops that lie outside their image (`media check`) |
| `daboville` | string | A place's d'Aboville number on `chart descendants`, such as `1.2.1` |
| `data_loss` | array of object | Features `convert`'s target version cannot hold |
| `date` | string | A DATE value, as written |
| `dates` | array of object | DATE lines `rewrite-dates` rewrote |
| `decode` | array of object | What the decoder could not read cleanly in `convert`'s input, as findings |
| `deduplicated` | array of object | Substructures of the dropped record the kept one already held |
| `deleted` | array of string | The xrefs of the records `delete` removed |
| `descendants` | array of object | `descendants`' rows |
| `description` | string | gedcom-go's words for a `convert` transformation, data loss or note |
| `details` | array of string | The details of a `convert` transformation |
| `discarded` | array of object | Substructures `merge people --links-only` did not take |
| `drop`, `keep` | string | The xrefs of the record merged away and the one kept |
| `drop_position`, `keep_position` | number | The positions of the events `fold-event` drops and keeps |
| `dropped` | array of object | What was left out: pointers `extract` cut, lines a merge could not carry, values `convert` dropped |
| `dropped_value`, `kept_value` | string or null | A header value of a later file `combine` dropped, and the first file's value it kept (null when it has none) |
| `encoding` | string or null | A file's declared encoding |
| `error`, `warning`, `info` | number | The number of findings of that severity |
| `events` | array of object | The events `add-event` added |
| `events_added` | number | The events `add-event` added |
| `existing_line` | number or null | The input line of the event that refused an `add-event` row; null when it is not in the input |
| `existing_rows` | array of number | The table rows of the earlier `add-event` event that refused a row |
| `expected` | number | The generation a person should be in (`chart tree`) |
| `families` | array of object | The families of a chart (`chart tree`, `chart descendants`) |
| `family` | string or null | A family's xref: the family a relative comes through (`relatives`), of a followed parent link (`ancestors --evidence`), a descendant is listed under (`descendants --number`), of a `chart tree` conflict |
| `feature` | string | A feature `convert`'s target version cannot hold |
| `field` | string | The header field of a `combine` header conflict |
| `file` | string | A GEDCOM file a command read: the file of `info`, `validate` and `media check`; in `combine`'s lists, the input file an entry is about |
| `findings` | array of object | Findings, as `validate` reports them: of `validate`, the decoder's for a fragment `put` or `put-header` reads, the validation findings an edit adds or `convert`'s output has |
| `folded` | array of object | Substructures folded into another |
| `format` | string or null | The FORM of a media file |
| `from` | string or null | The record holding a pointer (`delete`, `refs`, `extract`, the merges), a media link (`media add`, `refs --media`) or a crop (`media check`); null for the header, or a record with no xref, which `path` tells apart |
| `fragment` | string | The file of records or header lines `put` or `put-header` read |
| `generation` | number | How many generations from the person given |
| `generations` | array of object | `chart tree`'s generations |
| `given`, `surname`, `suffix`, `nickname` | string or null | The GIVN, SURN, NSFX and NICK under a NAME (`list names`) |
| `groups` | array of object | Groups: of duplicates' pairs (`duplicates --groups`), of repeated events or names |
| `header` | object or null | The header's change in `diff` |
| `header_conflicts` | array of object | Header values of later files `combine` dropped |
| `header_replaced` | boolean | Whether `put-header` replaced the header |
| `height`, `width` | number or null | The size of an image or crop, in pixels; null for a crop side not given |
| `home` | string | The home person of `chart tree` |
| `husband`, `wife` | string or null | A family's HUSB and WIFE xrefs |
| `image` | object or null | The size of a crop's image: `width`, `height`; null for a crop not checked |
| `individual_count`, `family_count`, `record_count` | number | The number of individuals, families and records in a file: the file read (`info`), the file written (`extract`, `combine`) |
| `input` | string | The file a write command read; `stdin` for `-`. For `combine`, the first file, the one the others are added to; `inputs` lists them all |
| `inputs` | array of object | `combine`'s input files, in order |
| `into` | array of string | The lines a substructure was folded into, once every fold into them was done; `[]` for a fold refused |
| `items` | array of object | `list`'s rows |
| `kept` | array of string | The lines kept instead of a substructure's (a merge's `dropped`, `fold-event`'s `noted`) |
| `latest` | object | The CHAN `keep-latest-chan` kept |
| `latitude`, `longitude` | string or null | A place's coordinates, as written |
| `left`, `top` | number | A crop's offset, in pixels |
| `line` | number or null | A line number in the input file; null when the line has none |
| `lines` | array of string | A structure's lines, as text |
| `lines_added`, `lines_renamed` | number | Lines `retag` added and renamed |
| `lines_after`, `lines_before` | array of string | A structure's lines after and before an edit (`edit-name`) |
| `lines_moved`, `lines_dropped` | number | Lines `hoist` moved to their record, and removed as repeats |
| `lines_removed`, `substructures_removed` | number | Lines `strip` removed at its path, and beneath them |
| `link_status` | string or null | The STAT of a followed parent link (`ancestors --evidence`) |
| `links` | array of object | The media links under citations (`refs --media`) |
| `living` | boolean | Whether gedcom-go presumes the person living |
| `living_date`, `living_event`, `living_event_of` | string or null | The event that decided living, its DATE and the record it is on (`list --living-reason`) |
| `living_reason` | string | The rule gedcom-go decided living by (`list --living-reason`) |
| `location` | string | Where in the file a `convert` note is, in gedcom-go's words |
| `maps_added`, `maps_updated`, `maps_removed` | number | MAP structures added, updated or removed |
| `maps_not_permitted` | array of number | The input lines of PLACs that could not take a MAP |
| `matched` | number | The lines a `move-value` row matched |
| `media` | string or null | A media record's xref |
| `media_file` | string or null | A FILE value: the path of a media file (`media` commands, `list obje`, `media check`'s references and crops) |
| `members` | array of object | The substructures of a repeated group, each with its `position` and `lines` |
| `merges` | array of object | One report per pair a merge command merged, in order |
| `message` | string | A finding's message |
| `min_severity` | string | The least severe finding `validate` reports |
| `move` | string | A `move-value` row's action, as the table writes it |
| `moved` | array of object | The substructures a merge moved to the kept record |
| `moves` | array of object | What each `move-value` table row did |
| `name` | string or null | A person's, repository's or submitter's name |
| `new_file`, `old_file` | string | The files `diff` compared |
| `new_position` | number | A name's position after `edit-name` |
| `normalized` | array of object | Values `convert` changed in form only |
| `noted` | array of object | Conflicts `fold-event` wrote as a NOTE |
| `notes` | array of string | The NOTE values under a CHAN |
| `number` | number or null | A row's or box's number: Ahnentafel (`ancestors --number`, `chart pedigree`, `chart fan`), register or NGSQ (`descendants --number`, null for one not numbered) |
| `object` | string | The xref of an OBJE record |
| `objects` | array of object | What a `media` command did for each row |
| `occupied` | array of object | Structures that already have a line `retag --add` would add |
| `original` | string | A value `convert` changed, as read |
| `output` | string | The file a write command wrote; `stdout` for `-o -` |
| `page` | string or null | A citation's PAGE |
| `pairs` | array of object | `duplicates`' pairs |
| `parent` | number or null | The number of the person a descendant is listed under (`descendants --number`) |
| `partner` | string | The other spouse of a family candidate |
| `partners` | array of string | A family's partners' xrefs (`chart tree`) |
| `path` | string | A tag path, as `list tags` prints it: `INDI.BIRT.DATE` |
| `pedigree`, `via_pedigree` | string or null | The PEDI of a family link: of a relative's link and of the person's link they were reached through (`relatives`), of a followed parent link (`ancestors --evidence`) |
| `people` | array of object | People: `relatives`' people given, `chart tree`'s people |
| `person` | object | The person a `relatives` entry is about |
| `place` | string | A PLAC value |
| `places_rewritten` | number | PLAC lines `places apply` rewrote |
| `pointer` | string or null | The xref a line points at (`get`) |
| `position` | number | A place among siblings with one tag, from 1: a name among a person's names, an event among the record's events of its tag, a pointer among its record's lines |
| `prefix` | string or null | The text `move-value` puts before a value |
| `preserved` | array of object | Vendor tags `convert` carried through |
| `rated_citation_count` | number or null | Citations with a rating (`ancestors --evidence`, null on a row that repeats an earlier one) |
| `reason` | string or null | Why a value was dropped or a line refused or skipped, as a token the command's help lists; null for a crop checked |
| `record_types` | map of number | The number of records of each type (`info`) |
| `records` | array of object | `get`'s records |
| `records_changed` | number | The records an edit changed |
| `redacted` | boolean | Whether `diff` hid a change's lines |
| `references` | array of object | Pointers to records (`delete`, `refs`); FILE references (`media check`) |
| `refused` | array of object | What an edit refused, which stopped the write |
| `related_xref` | string or null | Another record a finding names |
| `relationship` | string | How a relative is related to the person |
| `relatives` | array of object | A person's relatives |
| `remapped` | map of string | Each renamed xref of an input, old to new |
| `removed` | array of object | What was removed: CHANs (`keep-latest-chan`), records or a hunk's lines (`diff`) |
| `replaced` | array of object | The records `put` replaced, each with `xref` and `type` |
| `repointed` | array of object | Pointers a merge moved to the kept record |
| `restorable` | boolean | Whether `combine --strategy zip` can put a dropped pointer back |
| `result` | string or null | A value `convert` changed, as written; null for one dropped |
| `rewritten` | number | DATE lines `rewrite-dates` rewrote |
| `role` | string | A person's role in a family: `partner` or `child` |
| `root` | string | The media folder (`media check`) |
| `row` | number or null | The table or `--batch` line of a row; null without `--batch` |
| `rows` | array of number | The table lines of an `add-event` event's rows |
| `score` | number | A duplicate pair's score, 0 to 1 |
| `see` | object or null | Where a repeated person or name is given in full, by the keys of that row or box: `number` (`ancestors`, `descendants`), `chart` and `number` (`chart pedigree`), `daboville` (`chart descendants`), `position` (`list names`) |
| `segments` | array of object | `chart fan`'s segments |
| `severity` | string | A finding's severity: `error`, `warning` or `info` |
| `skipped` | array of object | What an edit left as read, and why |
| `source` | string or null | A source's xref; a finding's source, `decode` or `validate` |
| `source_system` | string or null | The header's SOUR |
| `source_version`, `target_version` | string | The GEDCOM version `convert` read and wrote |
| `spouse` | object or null | A descendant's spouse in a family (`chart descendants`) |
| `stamped` | boolean | Whether a write command stamped the header of the file it wrote |
| `stamped_from` | string or null | The value of the SOUR the stamp replaced; `null` when the header was not stamped or had no SOUR |
| `status` | string | Whether a media FILE resolves: `ok`, `missing`, `empty`, `url`, `absolute`, `outside`, `unreferenced` |
| `strategy` | string | `combine`'s `--strategy` |
| `substructures` | array of object | The lines beneath a line of `get`'s records |
| `table` | string | The table file a command read |
| `tag` | string | A line's tag |
| `target` | string or null | The line in the way of an edit (`fold-publ` and `move-value` refusals) |
| `text` | string or null | A line's text (`diff`); a note's text (`list note`) |
| `time` | string or null | A TIME value, as written |
| `title` | string or null | A TITL value |
| `to` | string | The xref a pointer names |
| `transformations` | array of object | The kinds of change `convert` made |
| `type` | string or null | A record's or line's type, or a transformation's |
| `unchanged` | array of object | The records `put` left as they were, each with `xref` and `type` |
| `unchecked_crops` | array of object | Crops whose image could not be read |
| `unmatched` | array of string | The places of a `places apply` table that no PLAC has |
| `unmatched_rows` | array of number | The table lines of the `move-value` rows that matched nothing |
| `unreferenced` | array of string | Files under `--root` no FILE names (`media check --unreferenced`) |
| `value` | string or null | A line's value, as written |
| `values_moved` | number | Values `move-value` moved |
| `version` | string or null | The file's GEDCOM version |
| `with` | map of array of string | A record's values at each `list --with` path |
| `written` | boolean | Whether a write command wrote its output |
| `xref` | string or null | A record's xref; null for the header or a line that has none |
| `xrefs` | array of string | Records, by xref: those a command was limited to, `[]` for all (`hoist`, `strip`, `fold-publ`, `keep-latest-chan`); a merge candidate's families; those a `convert` data loss touches |

Run `make check` before opening a pull request: it runs what CI runs.
