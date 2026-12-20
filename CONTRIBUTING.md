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
- Code shared by commands: `root.go` (exit codes, `usageError`, `--format`),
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
| Results go to stdout and diagnostics to stderr; `--format json` works; the exit code is `ExitOK`, `ExitFound` (the report says no), `ExitUsage` or `ExitError` (README "Conventions"). | `outputFormat`; `usageError` for a mistake in the invocation and `found` for the summary of a report that says no (`root.go`) | The command's own tests, run through `Run` with the `run` helper (`cli_test.go`): text, JSON and exit codes |
| JSON keys are snake_case (`records_changed`, not `recordsChanged`). | `json` tags on the report structs | `TestJSONKeysSnakeCase` (`cli_test.go`), for every `json` tag in `internal/cli` |
| A `--format json` report is one object, never a bare array, so a key can be added to it. A write command's report starts with `input`, `output`, `written`, `stamped` and `stamped_from`. | A report struct for every command; a write command's embeds `writeReport` (`write.go`) | `TestJSONGolden` (`golden_test.go`): every golden file is an object, and a row that writes (`-o`) has those keys. A write command needs such a row, as `repeated-events --fold` has |
| A JSON key has one meaning and one type across every command, as the [key glossary](#json-keys) gives them. | Reuse a key the glossary has for the same thing; add a row for a new key | `TestJSONGlossary` (`glossary_test.go`): fails for a key of a golden file or of a `json` tag that the glossary lacks, and for a key with two types across the golden files or a type other than its row's |
| A repeatable flag that takes paths or free text is a `stringArray`, one value per flag, so a value may hold a comma. | `StringArray`, not `StringSlice` | `TestSurfaceGolden` shows the flag's type |
| Command names, flags, JSON keys and JSON shapes change only on purpose. | Golden files in `internal/cli/testdata/golden/` | `TestSurfaceGolden` (every command and flag) and `TestJSONGolden` (each command's `--format json`) in `golden_test.go`: add the command to `TestJSONGolden`'s table, which fails for a command with no row, with an input that gives a non-empty report. A change meant to show rewrites the golden files with `go test ./internal/cli -run 'TestSurfaceGolden\|TestJSONGolden' -update`; review their diff |
| `--redact-living` is honored, or rejected, never ignored. | Decode through `openDocument` (`living.go`). A command that must see the whole file (`validate`), or that writes one, redacts its results with `hiddenRecords` instead. Only `extract` and `combine` redact the file they write (README "Conventions"). A command with nothing to redact is listed in `withoutRedaction` (`living.go`), which rejects the flag with a usage error. | `TestRedactLiving` (`living_test.go`): add the command to its table; the test fails for a command with no row and not in `withoutRedaction`, whose commands `TestRedactLivingRejected` runs. A new write command also goes in `TestRedactLivingWholeFiles`, or redacts its file and says so in the README |
| `-` reads the file from stdin, and may stand for one argument only. | Decode through `decodeFileWithOptions` (`root.go`), which every decode path ends in; name the input in a report with `inputName` and the output with `outputName` (`write.go`). List the arguments that read stdin in `stdinArgs` (`root.go`); the help note and the usage error come from it. | `TestStdinFile` and `TestStdinArgs` (`stdin_test.go`): add the command to `TestStdinFile`'s table; both fail for a command with no row |
| An input file is never written to; a command that changes data writes a new file. | `addOutputFlag`, `outputPath` and `writeOutput` (`write.go`) | The command's own tests |
| A write command keeps the file's layout: with no change requested, its output is byte-identical (CONSTITUTION.md C2). | Decode with `decodeForWrite`, encode with `encodeDocument` (`write.go`) | `TestRoundTripByteIdentical` (`roundtrip_test.go`): add the command to `writeCommands`. A command that always changes the file goes in `changingWriteCommands` instead, naming its own test that only the lines it means to change differ. `TestWriteCommandsListed` fails for a command with an `--output` flag in neither; a `chart` command, which writes a graph, not GEDCOM, is exempt. |
| What a command acts on is an argument, in this order: the file, then xrefs, tag paths or a table. A choice is a flag, required only when no default is safe (`convert --to`, `combine --strategy`). `--batch <tsv>` is the many-rows form of a command's own arguments, and with it the file is given alone. | `Use` and `Args` on the `cobra.Command` | Review |
| Test data is synthetic: no real people. | Fixtures in `internal/cli/testdata/` | Review |

Document the command in README "Usage" as well.

## JSON keys

Every key of every `--format json` report has one meaning and one JSON type,
listed here. Before naming a key, find the thing it holds below and reuse its
name; a new key gets a row. `TestJSONGlossary` reads this table.

Absent values follow one rule:

- A key a report has is always present. Only a flag adds keys
  (`ancestors --evidence`, `list --living-reason`, `list --with`,
  `media check --unreferenced`, `merge people --links-only`).
- A list with nothing in it is `[]`, never `null` or left out.
- A single value that does not apply, or is not known, is `null`. `""` and
  `0` are values, never "none".

Some older reports still leave a key out or use `""` or `0` for none, and
some keys below still have more than one type: their rows say so, and #195
gives each one type. Until then they are listed in `glossaryExceptions`
(`glossary_test.go`), which checks that they have a row and fails once one
has a single type that fits it, so the entry is removed.

Types: `string`, `number`, `boolean`, `object` (keys of its own, in this
table), `array of` a type, `map of` a type (an object whose keys are data,
such as xrefs or paths), and `or null`.

| Key | Type | Meaning |
| --- | --- | --- |
| `a`, `b` | object, or array of string (#195) | The two sides of `duplicates`: a person of file A and of file B in a pair (`list indi`'s keys); with `--groups`, the xrefs of each file in a group |
| `action` | string | What a command did with one row: `media add`'s `created`, `linked` or `unchanged`, `media set`'s and `media title`'s `set`, `replaced` or `unchanged`; in `move-value`, the row's action as written in the table |
| `added` | number, array of string or array of object (#195) | What was added: the xrefs of records `put` added, the lines `retag --add` put in, the events `add-event` added, the records or lines `diff` finds only in the new file |
| `after`, `before` | string, or array of string (#195) | A value or a structure after and before an edit: the PUBL line in `fold-publ`, the name's lines in `edit-name` |
| `ahnentafel` | number | An ancestor's Ahnentafel number (`ancestors --number ahnentafel`) |
| `ancestors` | array of object | `ancestors`' rows |
| `approximated` | array of object | Values `convert` mapped to a near equivalent |
| `author` | string | A source's AUTH (`list sour`) |
| `birth`, `death`, `marriage` | string | The date of the event, as written |
| `birth_place`, `death_place`, `marriage_place` | string | The place of the event, as written |
| `born_from`, `born_to` | number or null | The span of birth years of a generation (`chart tree`) |
| `boxes` | array of object | The boxes of a chart: of one chart in `chart pedigree`, the descendants' places in `chart descendants` |
| `candidates` | array of object | Families the kept person is a spouse in twice with one partner, candidates for `merge families` |
| `carried_forward` | boolean | Whether a descendant's children are listed under them (`descendants --number`) |
| `changed` | array of object | Records or lines changed: `diff`'s records, `hoist`'s records, `keep-latest-chan`'s records |
| `changes` | array of object | The hunks of one changed record in `diff` |
| `chart` | number | A chart's number in `chart pedigree` |
| `charts` | array of object | `chart pedigree`'s charts |
| `child_numeral` | string | A child's lowercase roman numeral in a descendant report |
| `children` | number, array of string or array of object (#195) | A family's children: a count (`list fam`), xrefs (`chart tree`), places (`chart descendants`); in `get`, the lines beneath a line |
| `citation` | string | The tag path, with positions, of the citation `media add --source` linked from |
| `citations` | number, or array of object (#195) | Citations: a count (`ancestors --evidence`, `list names`, `add-event`'s SOUR lines); an event's citations in `add-event` |
| `code` | string | A finding's code, as the library gives it |
| `collapsed` | array of object | Pointers a merge removed as duplicates of one the kept record holds |
| `conflict` | boolean | A moved substructure whose tag the kept record already held |
| `conflicts` | array of object | What could not be reconciled: records `combine --strategy zip` could not join, people `chart tree` places in two generations |
| `context` | string | The text a decode finding was read from |
| `continued_on` | number or null | The chart a pedigree box is continued on |
| `count` | number | How many: uses of a place, tag path or value (`list`), transformations of a kind (`convert`) |
| `counts` | object | Findings by severity: `error`, `warning`, `info` |
| `crop` | object | A media crop: `left`, `top`, `width`, `height` |
| `crops` | array of object | Crops outside their image (`media check`) |
| `data_loss` | array of object | Features `convert`'s target version cannot hold |
| `date` | string | A DATE value, as written |
| `dates` | array of object | DATE lines `rewrite-dates` rewrote |
| `decode` | array of object | What the decoder could not read cleanly in `convert`'s input, as findings |
| `deduplicated` | array of object | Substructures of the dropped record the kept one already held |
| `deleted` | array of string | The xrefs of the records `delete` removed |
| `descendants` | array of object | `descendants`' rows |
| `description` | string | What a `convert` transformation did |
| `details` | array of string | The details of a `convert` transformation |
| `discarded` | array of object | Substructures `merge people --links-only` did not take |
| `drop`, `keep` | string, or number (#195) | The record merged away and the one kept (xrefs); in `fold-event`, the positions of the events |
| `dropped` | number, string, array of object (#195) | What was left out: lines `hoist` removed (a count), pointers `extract` cut, lines a merge could not carry, values `convert` dropped, a later file's header value `combine` dropped |
| `encoding` | string | A file's declared encoding |
| `error`, `warning`, `info` | number | The number of findings of that severity |
| `events` | array of object | The events `add-event` added |
| `existing` | number | The input line of the event that refused an `add-event` row |
| `expected` | number | The generation a person should be in (`chart tree`) |
| `famc` | string | The xref of the birth family an ancestor was reached through |
| `families` | number, array of string or array of object (#195) | Families: a count (`extract`, `combine`), xrefs (`merge people`'s candidates), the families of a chart (`chart tree`, `chart descendants`) |
| `family` | string | A family's xref |
| `feature` | string | A feature `convert`'s target version cannot hold |
| `field` | string | The header field of a `combine` header conflict |
| `file` | string | The file a read command read (`info`, `validate`, `media check`); a FILE value (`media check`, `media title`, `list obje`) |
| `findings` | array of object | Findings, as `validate` reports them: of `validate`, the decoder's for a fragment `put` or `put-header` reads, the validation findings an edit adds or `convert`'s output has |
| `folded` | array of object | Substructures folded into another |
| `format` | string | The FORM of a media file |
| `from` | string, or object or null (#195) | The record holding a pointer (`""` for the header); in `chart pedigree`, the box a chart continues |
| `generation` | number | How many generations from the person given |
| `generations` | array of object | `chart tree`'s generations |
| `givn`, `surn`, `nsfx`, `nick` | string | The GIVN, SURN, NSFX and NICK under a NAME |
| `groups` | array of object | Groups: of duplicates' pairs (`duplicates --groups`), of repeated events or names |
| `header` | string, or object or null (#195) | The header file `put-header` read; the header's change in `diff` |
| `header_conflicts` | array of object | Header values of later files `combine` dropped |
| `height`, `width` | number | The size of an image or crop, in pixels |
| `home` | string | The home person of `chart tree` |
| `husband`, `wife` | string | A family's HUSB and WIFE xrefs |
| `image` | object | The size of a crop's image: `width`, `height` |
| `individuals` | number | The number of individuals in the file written |
| `input` | string | The file a write command read; `stdin` for `-`. For `combine`, the first file, the one the others are added to; and each input file in its lists |
| `inputs` | array of object | `combine`'s input files, in order |
| `into` | array of string | The lines a substructure was folded into, once every fold into them was done |
| `items` | array of object | `list`'s rows |
| `kept` | string, array of string, object (#195) | What was kept instead: lines (merge, `fold-event`), a CHAN (`keep-latest-chan`), a header value (`combine`) |
| `latitude`, `longitude` | string | A place's coordinates, as written |
| `left`, `top` | number | A crop's offset, in pixels |
| `line` | number | A line number in the input file |
| `lines` | array of string, or array of number (#195) | A structure's lines, as text; line numbers in `keep-latest-chan` |
| `links` | array of object | The media links under citations (`refs --media`) |
| `living` | boolean | Whether gedcom-go presumes the person living |
| `living_date`, `living_event`, `living_event_of`, `living_reason` | string | Why a person is presumed living or not (`list --living-reason`) |
| `maps_added`, `maps_updated`, `maps_removed` | number | MAP structures added, updated or removed |
| `maps_not_permitted` | array of number | The input lines of PLACs that could not take a MAP |
| `matched` | number | The lines a `move-value` row matched |
| `media` | string | A media record's xref |
| `members` | array of array of string | The substructures of a repeated group, each as its lines |
| `merges` | array of object | One report per pair a merge command merged, in order |
| `message` | string | A finding's message |
| `min_severity` | string | The least severe finding `validate` reports |
| `moved` | number, or array of object (#195) | What moved: a count (`hoist`, `move-value`), substructures (merge) |
| `name` | string, or number (#195) | A person's or repository's name; in `edit-name`, the position of the name addressed |
| `new`, `old` | string | The new and the old: `diff`'s files, a date `rewrite-dates` rewrote |
| `no` | number, or string (#195) | A box's number on a chart |
| `normalized` | array of object | Values `convert` changed in form only |
| `noted` | array of object | Conflicts `fold-event` wrote as a NOTE |
| `notes` | array of string | The NOTE values under a CHAN |
| `number`, `parent` | number or null | A descendant's number, and their parent's, in a descendant report |
| `object` | string | The xref of an OBJE record |
| `objects` | array of object | What a `media` command did for each row |
| `occupied` | array of object | Structures that already have a line `retag --add` would add |
| `original`, `result` | string | A value before and after `convert` |
| `output` | string | The file a write command wrote; `stdout` for `-o -` |
| `page` | string | A citation's PAGE |
| `pairs` | array of object | `duplicates`' pairs |
| `partner` | string | The other spouse of a family candidate |
| `partners` | array of string | A family's partners' xrefs (`chart tree`) |
| `path` | string, or array of string (#195) | A tag path (`INDI.BIRT.DATE`), or a media file's path; in `diff`, a hunk's tags |
| `pedi`, `stat` | string | The PEDI and STAT of the birth family link an ancestor was reached through |
| `pedigree`, `via_pedigree` | string | The PEDI of a relative's link, and of the link they were reached through (`relatives`) |
| `people` | array of object | People: `relatives`' people given, `chart tree`'s people |
| `person` | object | The person a `relatives` entry is about |
| `place` | string | A PLAC value |
| `places_rewritten` | number | PLAC lines `places apply` rewrote |
| `pointer` | string | The xref a line points at (`get`) |
| `position` | number | A place among siblings, from 1: a name among a person's names, a pointer among its record's lines |
| `prefix` | string | The text `move-value` puts before a value |
| `preserved` | array of object | Vendor tags `convert` carried through |
| `rated_citations` | number | Citations with a QUAY (`ancestors --evidence`) |
| `reason` | string | Why: a value was dropped or a line refused or skipped |
| `record_types` | map of number | The number of records of each type (`info`) |
| `records` | number, string, array of string or array of object (#195) | Records: a count (`info`, `extract`, `combine`), the fragment file `put` read, the xrefs given (`hoist`, `strip`, `fold-publ`, `keep-latest-chan`, `convert`'s data loss), `get`'s records |
| `records_changed` | number | The records an edit changed |
| `redacted` | boolean | Whether `diff` hid a change's lines |
| `references` | array of object | Pointers to records (`delete`, `refs`); FILE references (`media check`) |
| `refused` | array of object | What an edit refused, which stopped the write |
| `related_xref` | string | Another record a finding names |
| `relationship` | string | How a relative is related to the person |
| `relatives` | array of object | A person's relatives |
| `remapped` | map of string | Each renamed xref of an input, old to new |
| `removed` | number, or array of object (#195) | What was removed: a count (`strip`), CHANs (`keep-latest-chan`), records or lines (`diff`) |
| `renamed` | number | Lines `retag` renamed |
| `replaced` | array of string, or boolean (#195) | The records `put` replaced; whether `put-header` replaced the header |
| `repointed` | array of object | Pointers a merge moved to the kept record |
| `restorable` | boolean | Whether `combine --strategy zip` can put a dropped pointer back |
| `rewritten` | number | DATE lines `rewrite-dates` rewrote |
| `role` | string | A person's role in a family: `partner` or `child` |
| `root` | string | The media folder (`media check`) |
| `row` | number | The table or --batch line of a row |
| `rows` | array of number, or array of object (#195) | Table lines (`add-event`), or per-row results (`move-value`) |
| `same_as` | number or null | The number, or name position, of the first time a repeated person or name was listed |
| `score` | number | A duplicate pair's score, 0 to 1 |
| `see` | string or null, or object or null (#195) | The place a repeated person is drawn in full |
| `segments` | array of object | `chart fan`'s segments |
| `severity` | string | A finding's severity: `error`, `warning` or `info` |
| `skipped` | array of object | What an edit left as read, and why |
| `source` | string | A source's xref; a finding's source, `decode` or `validate` |
| `source_system` | string | The header's SOUR |
| `source_version`, `target_version` | string | The GEDCOM version `convert` read and wrote |
| `spouse` | object or null | A descendant's spouse in a family (`chart descendants`) |
| `stamped` | boolean | Whether a write command stamped the header of the file it wrote |
| `stamped_from` | string or null | The value of the SOUR the stamp replaced; `null` when the header was not stamped or had no SOUR |
| `status` | string | Whether a media FILE resolves: `ok`, `missing`, `empty`, `url`, `absolute`, `outside`, `unreferenced` |
| `strategy` | string | `combine`'s `--strategy` |
| `substructures` | number | Lines `strip` removed with the lines at its path |
| `table` | string | The table file a command read |
| `tag` | string | A line's tag |
| `target` | string | The xref a pointer named; the line that stopped an edit |
| `text` | string | A line's text (`diff`); a note's text (`list note`) |
| `time` | string | A TIME value, as written |
| `title` | string | A TITL value |
| `to` | string | The record a pointer is in or points at: the target (`delete`, `refs`), the record linked from (`media add`) |
| `transformations` | array of object | The kinds of change `convert` made |
| `type` | string | A record's or line's type, or a transformation's |
| `unchanged` | array of string | The records `put` left as they were |
| `unchecked_crops` | array of object | Crops whose image could not be read |
| `unmatched` | array of string, or array of number (#195) | Table rows that matched nothing: places (`places apply`), table lines (`move-value`) |
| `unreferenced` | array of string | Files under `--root` no FILE names (`media check --unreferenced`) |
| `value` | string | A line's value, as written |
| `version` | string | The file's GEDCOM version |
| `with` | map of array of string | A record's values at each `list --with` path |
| `written` | boolean | Whether a write command wrote its output |
| `xref` | string | A record's xref |


Run `make check` before opening a pull request: it runs what CI runs.
