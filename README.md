# gedcom-cli

`gedcom` is a command-line tool for inspecting, validating and correcting
GEDCOM genealogy files. It is a thin wrapper over
[gedcom-go](https://github.com/cacack/gedcom-go), built equally for use at a
terminal and by AI coding agents. See [CONSTITUTION.md](CONSTITUTION.md) for
what it is and is not trying to be.

From v1.0 a breaking change to the command line or the JSON output comes only
in a new major version; [Compatibility](#compatibility) says what that covers.

## Install

**Prebuilt binary.** Download the archive for your platform (linux, darwin or
windows; amd64 or arm64) from the
[latest release](https://github.com/cacack/gedcom-cli/releases/latest), check
it against `checksums.txt`, and put `gedcom` on your `PATH`:

```sh
sha256sum --check --ignore-missing checksums.txt
tar -xzf gedcom_*_linux_amd64.tar.gz gedcom
sudo mv gedcom /usr/local/bin/
```

`checksums.txt` comes from the same release, so it shows the download is intact,
not where it was built. Releases after v0.4.0 carry a build-provenance
attestation; verify an archive against it with the
[GitHub CLI](https://cli.github.com/):

```sh
gh attestation verify gedcom_*_linux_amd64.tar.gz --repo cacack/gedcom-cli
```

**With Go** (1.25+):

```sh
go install github.com/cacack/gedcom-cli/cmd/gedcom@latest
```

`gedcom --version` reports the release either way.

**Shell completion.** `gedcom completion` writes a completion script for bash,
zsh, fish or PowerShell. For bash:

```sh
source <(gedcom completion bash)   # add to ~/.bashrc to keep it
```

`gedcom completion --help` lists the shells, and `gedcom completion <shell>
--help` shows how to install each one for every session.

## Usage

| Command | What it does |
| --- | --- |
| [`info`](#info) | Summarize a file: version, encoding, source system, record counts |
| [`get`](#get) | Print records by xref, or the header |
| [`refs`](#refs) | List the pointers to records by xref: who uses this source, media record or person |
| [`list`](#list) | List the records of one type, the names, places or tag paths, or a tag's values, one per line |
| [`ancestors`](#ancestors-and-descendants) | List a person's ancestors by generation |
| [`descendants`](#ancestors-and-descendants) | List a person's descendants by generation |
| [`relatives`](#relatives) | Print people with their parents, siblings, spouses and children |
| [`chart tree`](#chart-tree) | Write the whole family tree as a Graphviz DOT graph, one row per generation |
| [`chart pedigree`](#chart-pedigree) | Draw a box pedigree chart of a person's ancestors as SVG |
| [`chart fan`](#chart-fan) | Draw a fan chart of a person's ancestors as SVG |
| [`chart descendants`](#chart-descendants) | Draw a drop-line chart of a person's descendants as SVG |
| [`validate`](#validate) | Report what the decoder could not read cleanly and what validation finds |
| [`duplicates`](#duplicates) | Report people in one file who may be the same as people in another |
| [`diff`](#diff) | Compare two versions of a file record by record |
| [`media check`](#media-check) | Report whether each `FILE` reference resolves under a media folder, and each `CROP` lies inside its image |
| [`media add`](#media-add) | Link a media file from a record, writing a new file |
| [`media set`](#media-set) | Set the `FILE` of an existing `OBJE` record, writing a new file |
| [`media title`](#media-title) | Set the `TITL` of an existing `OBJE` record, writing a new file |
| [`places apply`](#places-apply) | Rewrite `PLAC` values and set their coordinates from a place table, writing a new file |
| [`extract`](#extract) | Write a branch of the tree to its own file |
| [`put`](#put) | Replace records by xref, or add new ones, writing a new file |
| [`put-header`](#put-header) | Replace the header, writing a new file |
| [`delete`](#delete) | Delete whole records by xref, writing a new file |
| [`edit-name`](#edit-name) | Edit one of a person's names: reorder it, set its TYPE, value or NICK |
| [`retag`](#retag) | Give every line at one tag path a new tag, writing a new file |
| [`strip`](#strip) | Remove every line at one tag path, with the lines under it, writing a new file |
| [`hoist`](#hoist) | Move every line at one tag path up to its record, with the lines under it, writing a new file |
| [`move-value`](#move-value) | Move event lines' values into their `PLAC`, `ADDR` or a `NOTE` from a table, writing a new file |
| [`fold-publ`](#fold-publ) | Fold a source's `PUBL` `DATE` and `PLAC` into the `PUBL` text, writing a new file |
| [`keep-latest-chan`](#keep-latest-chan) | Keep each record's latest `CHAN` and remove the repeated ones, writing a new file |
| [`add-event`](#add-event) | Add dated, cited events to records from a table, writing a new file |
| [`rewrite-dates`](#rewrite-dates) | Rewrite `DATE` values with capital months and keywords and no leading zeros, writing a new file |
| [`convert`](#convert) | Rewrite a file as GEDCOM 5.5.1 or 7.0, in UTF-8 |
| [`merge people`](#merging-people-and-families) | Fold one individual into another, writing a new file |
| [`merge families`](#merging-people-and-families) | Fold one family into another, writing a new file |
| [`merge sources`](#merging-sources-repositories-and-media) | Fold one source into another, writing a new file |
| [`merge repositories`](#merging-sources-repositories-and-media) | Fold one repository into another, writing a new file |
| [`merge media`](#merging-sources-repositories-and-media) | Fold one multimedia record into another, writing a new file |
| [`repeated-events`](#repeated-events) | Report events a record holds twice, and fold them into one, writing a new file |
| [`repeated-names`](#repeated-names) | Report names a person holds twice, and fold them into one, writing a new file |
| [`fold-event`](#fold-event) | Fold one named event of a record into another, noting the values that lose, writing a new file |
| [`combine`](#combine) | Join files into one, writing a new file |

Each section below says what a command is for and shows a typical run.
`gedcom <command> --help` is the reference for its arguments, flags, output
fields, JSON keys and edge cases, with more examples. `gedcom --help` lists
the commands in six groups: Read, Check, Edit records, Bulk edits by tag
path, Merge and fold, and Files. A mistyped command, or a common synonym of
one (`search`, `show`, `lint`, `compare`), is answered with the command meant,
and a wrong number of arguments with the command's usage line. What holds for
every command is under [Conventions](#conventions).

### info

Summarizes a file: a first look at what an export holds.

```sh
gedcom info family.ged
gedcom info --format json family.ged
```

```text
File:          family.ged
Version:       5.5.1
Encoding:      UTF-8
Source system: Ancestry.com Family Trees
Records:       1272
  FAM   184
  INDI  629
  ...
```

### get

Prints single records by xref, in the order given, as the GEDCOM lines of
each record. Its text output is what [`put`](#put) takes back.

```sh
gedcom get family.ged @I1@
gedcom get family.ged I1 F1          # the @ delimiters are optional
gedcom get family.ged HEAD           # the header
gedcom get --format json family.ged @I1@
gedcom list --format json family.ged fam | jq -r '.items[].xref' | gedcom get family.ged -
```

`-` reads more xrefs from stdin, as for [`extract`](#extract), printed where
`-` stands among the arguments; the file is read once however many there are.
An xref the file does not define, or defines more than once, exits `3` and
prints nothing, as in [`refs`](#refs).
`put` takes records back; [`put-header`](#put-header) takes the header back.

With `--format json` the records are under `records`, each a tree of its
lines, one per argument (abridged):

```json
{
  "records": [
    {
      "type": "INDI",
      "xref": "@I1@",
      "value": null,
      "line": 9,
      "substructures": [
        {
          "tag": "NAME",
          "xref": null,
          "value": "Wren /Example/",
          "pointer": null,
          "line": 10,
          "substructures": [
            { "tag": "GIVN", "xref": null, "value": "Wren", "pointer": null, "line": 11, "substructures": [] }
          ]
        },
        { "tag": "FAMS", "xref": null, "value": null, "pointer": "@F1@", "line": 19, "substructures": [] }
      ]
    }
  ]
}
```

| Key | Holds |
| --- | --- |
| `type` | The record's level-0 tag (`INDI`, `FAM`, `SNOTE`, `_CUSTOM`), or `HEAD` for the header |
| `xref` | The record's xref; on a line beneath it, only a malformed one the decoder recovered |
| `tag` | A line's tag |
| `value` | The line's value as the file writes it (`@@` escapes kept), or the level-0 value of a `NOTE` or `SNOTE` |
| `pointer` | The xref a line points at, in place of `value` |
| `line` | The line's number in the file; `null` on a line `--redact-living` wrote |
| `substructures` | The lines beneath it, `CONT` and `CONC` included |

Every key is always there: a value a line does not have, or has empty, is
`null`, and a line
with nothing beneath it has `"substructures": []`. The tree is generic: every
record type has the same keys, and every line the text output prints is in
it.

### refs

Lists the pointers to records by xref, one per line: the record holding it
(`-` for the header), the tag path to it and the record it points at. It is
the list [`delete`](#delete) refuses with, asked for without writing
anything: who uses this source, this media record, this repository, before a
merge or a cleanup.

```sh
gedcom refs family.ged @O1@
gedcom list --format json family.ged obje | jq -r '.items[].xref' | gedcom refs family.ged -
```

```text
@I1@	INDI.OBJE	@O1@
@F1@	FAM.OBJE	@O1@
```

A record nothing points at lists nothing and exits `0`; an xref the file does
not define exits `3`. `-` reads xrefs from stdin as for `get`. With
`--format json` the pointers are under `references`, each with the keys
`delete` reports: `from`, `path`, `to`. The output is xrefs and tag paths only, so without `--media`,
`--redact-living` does not change it.

`--media` takes source xrefs and lists the media links under their citations
instead: one line per `OBJE` pointer under a `SOUR` line citing the source,
with the record holding the citation, the tag path to the `OBJE`, the source,
the media record and the citation's `PAGE` (empty when it has none), `-` standing
for the header or a record with no xref (in JSON, a `from` of `null`; the path
tells them apart). Which
media hang on citations of this source, on which record and structure:

```sh
gedcom refs --media family.ged @S1@
```

```text
@I1@	INDI.DEAT.SOUR.OBJE	@S1@	@O1@	p. 4
@I1@	INDI.SOUR.OBJE	@S1@	@O2@	
```

A source cited with no `OBJE` under its citations lists nothing; an inline
media link is not listed; an xref that is not a source exits `3`. With
`--format json` the links are under `links`, each with the keys `from`,
`path`, `source`, `media`, `page` (`null` when the citation has none). With `--redact-living`, the `PAGE` of a citation a living person or
their family holds reads `Living`.

### list

Prints one line per record of a type (`indi`, `fam`, `sour`, `repo`, `obje`,
`subm`, or the shared notes `note` in GEDCOM 5.x and `snote` in 7.0),
tab-separated and in file order. That is every record type but `SUBN` and
extension records; `--help` gives each type's fields.

```sh
gedcom list family.ged indi
gedcom list --limit 20 family.ged fam
```

```text
@I1@	Ada /Example/	3 MAR 1901	14 NOV 1978	false
@I2@	Ben /Example/	21 JUL 1999		true
```

The last `indi` field, `living`, is whether gedcom-go presumes the person
living (see [Conventions](#conventions)). With `--format json` the rows are
under `items`, each a flat object whose keys are the fields, a value the
record lacks being `null`, so `jq` does the searching: to leave the living out, or to find
people by surname:

```sh
gedcom list --format json family.ged indi | jq '.items[] | select(.living | not)'
gedcom list --format json family.ged indi | jq '.items[] | select(.name | test("/Example/"))'
```

`--living-reason` adds why: `living_reason`, the rule that decided (`death`,
`old-event`, `old-family-event`, `old-child-event`, `within-threshold` or
`no-dates`), and the event it went by: `living_event` (its tag),
`living_date` (as written) and `living_event_of` (the person, the family or
the child it is on). For `death` the event is the `DEAT`, or failing one the
`BURI` or `CREM`, so the people dead by burial or cremation only are:

```sh
gedcom list --living-reason --format json family.ged indi | jq '.items[] | select(.living_event == "BURI" or .living_event == "CREM")'
```

`list <file> names` lists each `NAME` line of each individual, one per row in
file order, so a person's later names show too: xref, the name's position
among the person's names, the value, the `GIVN`, `SURN`, `NSFX`, `NICK` and
`TYPE` under it as written (empty when absent; JSON `given`, `surname`,
`suffix`, `nickname` and `type`, `null` when absent), the number of citations
under it (`citation_count`), and `see`, the position of the person's first
earlier name equal to this one (empty if none; JSON `{"position": N}` or
`null`). Two names are equal, by gedcom-go's rule, when their
values hold the same words in the same order, case ignored, with spaces,
punctuation and the surname slashes only separating words: `John /Smith/ Jr.`
equals `john  smith, jr`, but `O'Brien` does not equal `OBrien`.
`--repeated` keeps only the names with a `see`. To fold repeated names
see [`repeated-names`](#repeated-names); `validate --style NAME_PART_MISMATCH`
reports a `GIVN` or `SURN` that disagrees with its name's value:

```sh
gedcom list family.ged names
gedcom list --repeated family.ged names
```

```text
@I1@	1	John /Smith/ Jr.	John	Smith	Jr.			1	
@I1@	2	john smith, jr						2	1
@I1@	3	Jack /Smith/				Jack	aka	0	
```

`list <file> plac` lists places instead of records: each distinct `PLAC`
value exactly as written, with how many times it is used, most used first, so
each variant spelling of a place is its own line:

```sh
gedcom list family.ged plac
```

```text
12	Springfield, Example County, Ohio
3	Springfield,  Example,   Ohio
1	Ohio SPRINGFIELD
```

`list <file> tags` surveys what the file holds: each tag path (the record
type and the tags down to the line, such as `INDI.BIRT.DATE`) with its number
of lines, most used first. The counts cover every line but the header, the
trailer and the records' level-0 lines. `--vendor` keeps only the paths with
an extension tag (starting with `_`) in them. `list <file> values
<path>` lists the distinct values at one path with their counts, as `plac`
does for places:

```sh
gedcom list --vendor family.ged tags
gedcom list family.ged values INDI.EVEN.TYPE
```

```text
14	INDI._MILT
14	INDI._MILT.DATE
2	INDI._UID
```

To see such a value beside the record that holds it, `--with <path>` adds a
column per path to a record type's listing, after its own fields and in the
order given. A column holds every value at the path in file order, joined by
` | `, with `CONT` lines folded in (as spaces in text); it is empty when the
record has none. In JSON each row gets a `with` object from each path to an
array of its values:

```sh
gedcom list --with OBJE.FILE.FORM._SIZE --with OBJE._OID family.ged obje
```

```text
@O1@	Ada, 1920	ada.jpg	image/jpeg	20480	0001
```

### ancestors and descendants

Walk one person's line by generation (1 is parents or children, 2
grandparents or grandchildren), one row per relative in `list indi`'s fields
with the generation first. `--generations N` lists N generations beyond the
person (default all), as on every `chart` command that takes it. These and [`relatives`](#relatives) follow a
family link only when both sides record it: a `FAMS` or `FAMC` on the person,
and a `HUSB`, `WIFE` or `CHIL` naming them on the family. Both follow birth
links only (`PEDI BIRTH` or no `PEDI`): `ancestors` leaves out a step-parent,
adoptive or foster parent and their ancestors, and `descendants` leaves out a
stepchild, adoptive or foster child and everyone reached only through them.
`--all-links` follows every link, whatever its `PEDI`.

`ancestors --number ahnentafel` makes an Ahnentafel report: the person given
is listed as 1, the father of n is 2n and the mother 2n+1, and rows are in
number order with the number first (JSON key `number`). A person's
parents are the husband and wife of their first birth family in `FAMC` order,
so ancestors reached only through a later birth family are not numbered. An
unknown ancestor leaves a gap in the numbers. An ancestor reached by more
than one path, as in a cousin marriage, is listed in full at the lowest
number; each higher number is a row with no dates and a last field `see N` (JSON
`see`, `{"number": N}`, `null` on other rows). It follows birth links only, so it cannot be given with
`--all-links`.

`ancestors --evidence` shows where the pedigree is weakest. Each row gains,
at its end, the number of source citations on the person's record itself
(level-1 `SOUR`, not those under an event or name; JSON `citation_count`),
how many of those carry all of `_SOURCE_QUALITY`, `_INFORMANT_TYPE` and
`_EVIDENCE_TYPE` (`rated_citation_count`), and the person's own parent link:
the family of the first `FAMC` the walk follows, with its `PEDI` and `STAT`
as written (`family`, `pedigree`, `link_status`; `null` when there is none).
It counts only; scoring is left to the reader. It works with `--all-links`
and `--number ahnentafel`, where a "see N" row repeats none of it (every
field empty, JSON `null`), so a sum over the rows counts each person once.

`descendants --number register` or `--number ngsq` makes a numbered
descendant report. The person given is listed first as 1, then each numbered
person's children in number order, family by family, each child with a
lowercase roman numeral (i, ii, iii) that starts again for each family, in
birth order where the children have dates. The rows gain the fields `number`,
`carried_forward` (`+` when the person's children are listed under them),
`child_numeral`, `parent` (the parent's number) and `family` before
`descendants`' fields, and `see` after them; the person given has none of
`child_numeral`, `parent` and `family` (JSON `null`). `ngsq` (the Record system)
numbers every descendant in order of listing; `register` (the NEHGS Register
system) numbers only those carried forward and anyone reached more than
once, and the rest have no number (JSON `null`). A descendant reached by more
than one path, as when descendants marry each other, is listed in full the
first time; each later mention has no number or dates and a last field
`see N` (JSON `see`, `{"number": N}`).

```sh
gedcom ancestors family.ged @I1@
gedcom ancestors --number ahnentafel --generations 4 family.ged @I1@
gedcom descendants --generations 2 family.ged I1
gedcom descendants --number register family.ged @I1@
gedcom ancestors --all-links family.ged @I1@
gedcom descendants --all-links family.ged @I1@
gedcom ancestors --format json family.ged @I1@ | jq '.ancestors[] | select(.generation == 3)'
gedcom ancestors --evidence --format json family.ged @I1@ | jq '.ancestors[] | select(.rated_citation_count == 0)'
```

```text
1	@I2@	Bert /Example/	1920	1990	false
1	@I3@	Cleo /Sample/			true
2	@I4@	Dan /Example/			true
```

### relatives

Prints a person and their immediate family, one per line: the person
(`self`), then parents, siblings, spouses and children. Each line gives the
relationship, the family it comes through, the person, and the child's
pedigree (`PEDI`) in that family where the file gives one, so birth and
adoptive parents, or two marriages, show separately. A sibling or
half-sibling line ends with the `PEDI` of the person's own link through
which the sibling is reached, empty for a birth link, so a half-sibling
through a step-parent (`PEDI OTHER`) is marked `OTHER`:

```sh
gedcom relatives family.ged I1
gedcom relatives --format json family.ged I1 | jq '.people[].relatives[] | select(.relationship == "child")'
```

```text
self		@I1@	Ann /Example/	4 APR 1920	1 JAN 1990
parent	@F1@	@I2@	Bert /Example/	1890		birth
parent	@F2@	@I5@	Earl /Placeholder/			adopted
half-sibling	@F5@	@I8@	Hal /Example/	1930
spouse	@F3@	@I9@	Ivan /Sample/
child	@F3@	@I10@	Jill /Sample/	1945		birth
```

Several people can be given in one call, which reads the file once, and `-`
reads more xrefs from stdin, as for [`extract`](#extract). Each person's lines
follow in turn, each starting with its `self` line. `--format json` lists
under `people` one object per person, for one person as for several, a field
empty in text being `null`:

```sh
gedcom relatives --format json family.ged I1 I2 I3
printf '%s\n' $XREFS | gedcom relatives --format json family.ged -
gedcom duplicates --format json old-export.ged family.ged | jq -r '.pairs[].b.xref' | gedcom relatives --format json family.ged -
```

### chart tree

Writes every person in the file as a [Graphviz](https://graphviz.org) DOT
graph, for `dot` to render; the CLI does not render it. Each person is a box
with their name and birth and death years, filled by `SEX`, and each family is
a small point: the partners' edges go into it and the children's come out of
it. The graph goes to stdout, or to the file `-o` names.

```sh
gedcom chart tree family.ged --home @I1@ | dot -Tsvg -o tree.svg
gedcom chart tree family.ged --home I1 -o tree.dot && dot -Tpdf tree.dot -o tree.pdf
```

Every generation is one row, labeled with its number and the span of its
birth years (`Generation -3 · born c. 1880–1913`). The `--home` person is
generation 0, the first individual in the file without it; partners and
siblings share a generation, parents are one above and children one below.
People not connected to the home person are numbered among themselves and
moved to the rows that match their birth years. A link that contradicts the
numbering, such as a marriage across generations, is drawn anyway and named
in a warning on stderr. `--splines` sets Graphviz's `splines`: the default
`polyline` renders a few thousand people in seconds, `ortho` (elbow
connectors) is far slower. `--format json` writes the numbering instead of
the graph. To chart a branch, cut it first with [`extract`](#extract).

### chart pedigree

Draws a classic box pedigree chart as SVG: the person at the left, parents
to the right, grandparents beyond, one column per generation.
`--generations N` draws N generations beyond the person (default 3, at most
9). The CLI lays it out itself; no Graphviz is needed. Convert the SVG to PDF with `rsvg-convert`, or print it from a
browser.

```sh
gedcom chart pedigree family.ged @I1@ -o chart.svg && rsvg-convert -f pdf -o chart.pdf chart.svg
gedcom chart pedigree --generations 4 --continuations family.ged I1 -o charts/
```

Boxes are numbered as in an Ahnentafel (the person is 1, the father of n is
2n, the mother 2n+1) and hold the name and the birth, death and marriage
dates and places the file holds; the marriage is on the father's box. An
ancestor in the last column with parents in the file is marked "continued on
chart N"; `--continuations` writes those continuation charts too, each reading "from
chart N, no. M", into the existing directory `-o` names (`pedigree-1.svg`, ...) or
under the file prefix it names (`-o smith` writes `smith-1.svg`, ...). An
ancestor reached twice, as in a cousin marriage, is drawn in full once and
elsewhere as a dashed box reading "see chart N, no. M". Only birth links are
followed, as in [`ancestors`](#ancestors-and-descendants). `--format json`
writes the charts' boxes instead of SVG, under `charts`: each box has its
`number`, and a repeat its `see`, `{"chart": N, "number": M}`; a continuation
chart says which box it `continues`. An unknown ancestor has no box.

### chart fan

Draws a fan chart as SVG: the person at the center, each generation of
ancestors in a ring beyond, the father's ancestors on the left half and the
mother's on the right. `--generations N` draws N generations beyond the
person (default 4, at most 7). `--arc`
spans 180 degrees (the default), 240 or 360. Like `chart pedigree` it needs
no Graphviz; convert the SVG to PDF with `rsvg-convert` or print it from a
browser.

```sh
gedcom chart fan family.ged @I1@ -o fan.svg && rsvg-convert -f pdf -o fan.pdf fan.svg
gedcom chart fan --generations 6 --arc 360 --color line family.ged I1 -o fan.svg
```

Each segment is the place of an Ahnentafel number and holds the name and the
years of birth and death; in the outer rings, from the fourth generation
beyond the person on,
the name alone runs along the radius. Text shrinks to fit its segment, and a
name too long for it is cut to the surname. An ancestor not in the file
leaves their segment, and their ancestors', empty but outlined. `--color
generation` (the default) colors each ring; `--color line` colors the four
grandparents' quarters. An ancestor reached twice fills every segment they
hold. Only birth links are followed, as in
[`ancestors`](#ancestors-and-descendants). `--format json` writes the
segments instead of SVG, under `segments`, each with its `number`; an empty
segment is left out, as `chart pedigree` leaves out an unknown ancestor.

### chart descendants

Draws a drop-line descendant chart as SVG: the person at the top, each
generation of descendants in its own row below. `--generations N` draws N
generations beyond the person (default all). Like `chart pedigree` it needs no Graphviz, and the page is as
large as the chart needs; convert the SVG to PDF with `rsvg-convert` or print
it from a browser.

```sh
gedcom chart descendants family.ged @I1@ -o desc.svg && rsvg-convert -f pdf -o desc.pdf desc.svg
gedcom chart descendants --generations 3 family.ged I1 -o desc.svg
```

Each box holds the name and the years of birth and death, filled by `SEX`;
descendants are numbered as in d'Aboville (1, 1.1, 1.2, 1.1.1, ...). A
descendant's spouses sit to their right, joined by a marriage bar, and each
marriage's children hang from a sibling bar below it, in birth order where
dates allow; connectors are horizontal and vertical only. A descendant
reached twice, as when descendants marry each other, is drawn in full once
and elsewhere as a dashed box reading "see N". Only birth links are
followed, as in [`descendants`](#ancestors-and-descendants); `--all-links`
follows the others too. `--format json` writes the chart's places instead of
SVG, under `boxes`: each has its `daboville` number, and a repeat its `see`,
`{"daboville": "1.2.1"}`; each family lists its `children` by xref.

### validate

Reports what the decoder could not read cleanly (`decode`) and what
gedcom-go's validator finds in the records (`validate`), grouped by severity
with a count per group. Each line gives where the finding is, its code, its
message and its source:

```sh
gedcom validate family.ged
gedcom validate --min-severity error family.ged
gedcom validate --format json family.ged | jq .counts
```

```text
error (2)
  @I1@ line 13	INVALID_LEVEL	invalid level number (context: "this line is not GEDCOM")	decode
  @I1@ line 18	ORPHANED_FAMS	FAMS reference to non-existent family @F9@ (related: @F9@)	validate
warning (1)
  @I2@ line 19	MISSING_NAME	Individual record has no NAME	validate
```

Validation includes gedcom-go's grammar check, which holds every structure
against the specification's tables for the version the header declares:
substructures where that version does not permit them, structures repeated
more often than allowed under their parent (a second `SEX` on an individual is
`CARDINALITY_EXCEEDED`), required ones missing, and values outside an
enumeration or datatype. Its findings are errors, except a structure 7.0
deprecates (`DEPRECATED_STRUCTURE`), a warning.

In a 7.0 file, a `DATE` that is a date but is not written as the specification
writes it is reported with the value as written and its written form: a month
or keyword not in capitals (`7 Jun 1882`, `abt 1923`) is a `DATE_CASE`
warning, and a day or year with a leading zero (`07 JUN 1882`) a
`DATE_LEADING_ZERO` info. Neither changes the exit code, but a date that must
be an exact date (under `CHAN`, `CREA` or `HEAD`) and is not in capitals is
also an `INVALID_PAYLOAD` error, which does. [`rewrite-dates`](#rewrite-dates)
fixes both. 5.x files are not checked; the
specification's wording is quoted in
[docs/spec-references.md](docs/spec-references.md#date-values-letter-case-and-leading-zeros).

A family link only one record claims, such as a `FAMS` to a family that does
not name the person as `HUSB` or `WIFE`, is an `UNRECIPROCATED_<tag>` warning,
where `<tag>` is the pointer that is there. It is reported on the individual,
with the family as related xref.

A finding's xref is the record it is about or, for a decode finding, the
record its line is in, ready for `get` and `put`. A decode finding in the
header or outside any record has none. In `--format json` it is the `xref`
key, `null` when there is none, as are a finding's `line`, `related_xref` and
`context` when it has none.

A file with nothing to report prints `family.ged: no findings`. The exit code
is `1` whenever the file has an error-severity finding, with the report still
on stdout and a one-line summary on stderr.

`--style` adds gedcom-go's personal-name style checks: habits that are valid
GEDCOM but usually worth tidying in an imported tree, such as a surname in
capitals, text after the closing slash, a nickname in quotes or a vendor tag
under `NAME`. They are style, not conformance: off by default, reported as
warnings with a `NAME_*` code once per `NAME` line, and they never change the
exit code. Give codes or `all`, and leave some out with `--skip-style`;
`validate --help` lists the checks:

```sh
gedcom validate --style all family.ged
```

```text
warning (2)
  @I1@ line 11	NAME_ALL_CAPS	Name style: a given name or surname with a word of two or more letters all in capitals	validate
  @I2@ line 14	NAME_TEXT_AFTER_SURNAME	Name style: text after the closing slash of the surname	validate
```

To run every check but one:

```sh
gedcom validate --style all --skip-style NAME_TEXT_AFTER_SURNAME family.ged
```

### duplicates

Reports people in one file who may be the same as people in another, for
reconciling overlapping trees. Each line is a candidate pair: the score (0 to
1, from gedcom-go's duplicate detection), then the person from the first file
in `list indi`'s fields, then the one from the second. Pairs are candidates
for review, not conclusions; nothing is merged or written:

```sh
gedcom duplicates old-export.ged family.ged
gedcom duplicates --min-score 0.9 old-export.ged family.ged
gedcom duplicates --format json old-export.ged family.ged | jq '.pairs[] | [.a.xref, .b.xref]'
```

```text
0.90	@I1@	Ada /Example/	3 MAR 1901	14 NOV 1978	false	@I7@	Ada /Example/	1901		false
0.80	@I4@	Ada /Example/	1901		false	@I7@	Ada /Example/	1901		false
0.70	@I2@	Ben /Example/	21 JUL 1899		false	@I1@	Ben /Example/			true
```

Xrefs are each file's own, so `@I1@` can be a different person on each side.

The score sums what the two records agree on: surname, given name, birth year
and sex make up 0.9, and a full birth date, death year and places the rest. A
value one record lacks costs nothing; a contradiction (two different known
sexes, exact birth or death years more than two apart) rules the pair out.
`duplicates --help` lists the weights. Only people with the same surname are
compared, unless `--relatives` is given: it adds spouses' names (0.2) and
shared children's names (0.1 each, up to two) to the score, and compares people
who share a spouse's name whatever their surnames, so a woman under her
married name in one file and her maiden name in the other is found:

```sh
gedcom duplicates --relatives old-export.ged family.ged
```

`--groups` reports groups instead of pairs: the connected components of the
pairs at the chosen `--min-score`, so a person held twice in each file is one
group rather than four pairs. Each group lists its members' xrefs in each
file and the pairs, with scores, that join them; in JSON a group is an object
with `a_xrefs`, `b_xrefs` and `pairs`:

```sh
gedcom duplicates --groups old-export.ged family.ged
gedcom duplicates --groups --format json old-export.ged family.ged | jq -r '.groups[0].b_xrefs[]' | gedcom relatives family.ged -
```

```text
group 1: a @I1@ @I4@; b @I7@
  0.90	@I1@	Ada /Example/	3 MAR 1901	14 NOV 1978	false	@I7@	Ada /Example/	1901		false
  0.80	@I4@	Ada /Example/	1901		false	@I7@	Ada /Example/	1901		false
group 2: a @I2@; b @I1@
  0.70	@I2@	Ben /Example/	21 JUL 1899		false	@I1@	Ben /Example/			true
```

Once a pair is confirmed, [`merge people`](#merging-people-and-families)
folds one into the other.

### diff

Compares two versions of the same tree, such as an earlier export and a
re-download, record by record: records added, removed and changed, matched by
xref and type. Each changed record is followed by its changed lines in GEDCOM
form, grouped by the structure they belong to, with each line's number in its
own file (`-` the old file, `+` the new):

```sh
gedcom diff old-export.ged family.ged
gedcom diff --ignore-tag _USER --ignore-tag _HPID --ignore-tag _WPID old-export.ged family.ged
gedcom diff --format json old-export.ged family.ged | jq '.changed[].xref'
```

```text
added	@I4@	INDI
removed	@I3@	INDI
changed	@I1@	INDI
  in INDI > BIRT
  - line 13: 2 DATE 3 MAR 1901
  + line 13: 2 DATE 4 MAR 1901
```

Only changes in meaning are reported, and the header is left out by default;
the help says what counts. In `--format json` each changed record's hunks give
the structure's tag `path` (`INDI.BIRT`) with the lines `removed` and
`added`, and the files are `old_file` and `new_file`. Finding differences is not a failure: `diff` exits
`0` either way.

### media check

Reports whether each `FILE` reference resolves to a file under a media
folder, and each 7.0 `CROP` on a record's media link that does not lie inside
its image, read from the folder. Crops whose image cannot be read (a missing
file, a URL, or a format other than PNG, JPEG or GIF) are listed as
`crop-unchecked` with the reason (the `FILE`'s status, `no-media-record`,
`no-file` or `not-an-image`), and do not change the exit code: it exits
`1` when any reference is missing or any crop lies outside its image. In
`--format json` they are under `crops_outside` and `unchecked_crops`. The media files are only looked at, never changed:

```sh
gedcom media check --root media family.ged
gedcom media check --root media --unreferenced --format json family.ged
```

```text
ok	@O1@	line 812	photos/ada.jpg
missing	@O2@	line 815	photos/ben.jpg
url	@I4@	line 97	https://example.com/census.jpg
unreferenced			photos/cara.jpg
crop	@I1@	@O1@	photos/ada.jpg	left 10 top 10 width 100 height 100	image 50x50
crop-unchecked	@I4@	@O3@	https://example.com/census.jpg	left 0 top 0	url
```

### media add

Links a file from an individual, family or source, reusing the `OBJE` record
with that path or creating one, and writes the result to a new file. A new
record takes the xref after the highest `@O<n>@` the file defines or points
at, so an xref a deleted or merged record left below the highest one is not
reused. Running it again changes nothing. A tab-separated file of links
(xref, path, an optional title and an optional `FORM`) is applied whole or
not at all. A row's `FORM` is its fourth column, else the one its extension
gives; with `--batch`, `--form` only fills in rows that have neither:

```sh
gedcom media add family.ged @I1@ photos/ada.jpg --title "Ada, 1920" -o out.ged
gedcom media add family.ged --root media --batch links.tsv -o out.ged
```

```text
@I1@	@O2@	created	photos/ada.jpg
```

To link the file from a citation instead of the record, name the source it
cites with `--source` and the structure that holds it with `--in`: a tag path
as `list tags` prints it, where a tag may carry its position among its
parent's lines with that tag (`INDI.BIRT:2` is the second birth, `INDI` the
record level). `--page` picks between citations of one source under one
structure by their `PAGE`. The `OBJE` line goes last under the `SOUR` line
and every other line is written as read. A target that matches no citation,
or more than one, is refused with the record's citations of that source
listed: nothing is written and the command exits `1`, with a `refused` line
for the row (in JSON, `refused`, each with `row`, `xref` and a `reason` of
`no-citation` or `several-citations`); a row that exits `3` comes first, and
refused rows are reported once no row does. In `--batch`, columns five to seven
are the source, the `--in` path and an optional `PAGE`:

```sh
gedcom media add family.ged @I1@ scans/birth.jpg --source @S1@ --in INDI.BIRT -o out.ged
```

```text
@I1@	@O3@	created	scans/birth.jpg	INDI.BIRT:1.SOUR:1
```

A citation's report line carries the citation's path, with every position, as
a fifth column; a record link's line has four. Scripts that read both kinds
can use `--format json`, where it is the `citation` field (`null` for a record
link), beside `from` (the record linked from), `object`, `media_file` and `action`.

### media set

Sets the `FILE`, and with `--form` the `FORM`, of an `OBJE` record that
already exists, such as one an export left with an empty `FILE`, and writes
the result to a new file. The record keeps its xref, its other lines and every
link to it. A `FILE` that holds another path is replaced only with
`--replace`, and a record with more than one `FILE` is refused: nothing is
written and the command exits `1`, with the refused rows reported as
`media add` reports them (reasons `other-file`, `several-files`, `no-file`).
`--root` checks each path as `media add` does. A tab-separated file of xref,
path and an optional `FORM` is applied whole or not at all:

```sh
gedcom media set family.ged --root media @O1@ photos/ada.jpg -o out.ged
gedcom media set family.ged --root media --batch files.tsv -o out.ged
```

```text
@O1@	set	photos/ada.jpg
@O2@	unchanged	photos/ben.jpg
```

### media title

Sets the title (`TITL`) of an `OBJE` record that already exists, such as one
an import left titled with a scan number or a file name, and writes the result
to a new file. An existing title is replaced where it is; a record with none
gets one where the file's version puts it: `2 TITL` under the `FILE` in 5.5.1
and 7.0, `1 TITL` in 5.5. A record with more than one `FILE` is refused unless
`--file` names one by its path; that `FILE` gets its own `2 TITL`, leaving any
record-level `TITL` alone, and a 5.5 record, whose title would be shared, is
refused. A refused row writes nothing and exits `1`, reported as `media add`
reports one; `--help` lists the reasons. A tab-separated file of xref, title
and an optional `FILE` path is applied whole or not at all:

```sh
gedcom media title family.ged @O1@ "Example portrait" -o out.ged
gedcom media title family.ged --batch titles.tsv -o out.ged
```

```text
@O1@	replaced	photos/scan0001.jpg	Example portrait
@O2@	set	photos/scan0002.jpg	Census, 1920
```

### places apply

Applies a place authority list to a file once you have settled what each
place string in `list plac` should read. The table is tab-separated with a
header row: `place` (matched byte for byte), `standard`, and `latitude` and
`longitude` in GEDCOM form; other columns are ignored. Each `PLAC` whose
value is a `place` gets the `standard` name and, when the row has
coordinates, a `MAP` with `LATI` and `LONG`, or the table's coordinates in
the `MAP` it already has. A malformed row is reported by line and nothing is
written:

```sh
gedcom places apply family.ged places.tsv -o out.ged
```

```text
wrote out.ged: 5 PLAC rewritten, 3 MAP added, 1 MAP updated, 3 records changed
  no MAP permitted	line 48
  no MAP permitted	line 51
  unmatched	Nowhere, Example County
```

`MAP` is added only where the file's GEDCOM version permits one, as
gedcom-go's grammar check reads it: not under a place of publication
(`SOUR.PUBL.PLAC`), nor anywhere in a 5.5 file. Every other line is written as
read, so running it again with the same table changes nothing. A `PLAC`
continued on `CONC` or `CONT` lines is left as written.

### extract

Writes a branch of the tree to its own file: the individuals given, every
family one of them is a member of, and the sources, notes, media,
repositories and submitters those records cite. Other individuals are not
pulled in. `-` reads xrefs from stdin, so a branch can come from
`ancestors`, `descendants` or `list` JSON through `jq`:

```sh
gedcom extract tree.ged @I1@ @I2@ -o couple.ged
gedcom descendants --format json tree.ged I1 | jq -r '.descendants[].xref' | gedcom extract tree.ged - -o branch.ged
gedcom extract --redact-living --strip-submitter tree.ged I1 -o share.ged
```

```text
gedcom: warning: dropped pointer @F3@ HUSB @I7@ (restorable)
gedcom: warning: dropped pointer @F3@ WIFE @I8@ (restorable)
wrote couple.ged: 6 records, 2 individuals, 1 family, 2 pointers dropped, header stamped (SOUR was ExampleSoft)
```

A pointer to an individual or family left out (a family's `HUSB` for a
parent not extracted) is removed, so the output has no dangling pointers;
[`combine`](#combine) with `--strategy zip` puts the restorable ones back.
In `--format json` they are under `dropped`, each with `from`, `path` and
`to` as [`delete`](#delete) lists pointers, `restorable` and `position`.
The output carries the input's header, [stamped](#conventions), and its
submitter, contact details included: read the help on what
`--strip-submitter` does and does not remove before sharing a file.

To put the extracts of one master back together in the master's order, save
each one's JSON report and give `combine` the reports of the files after the
first as `--dropped`:

```sh
gedcom extract --format json tree.ged I1 I2 -o a.ged > a.json
gedcom extract --format json tree.ged I3 I4 -o b.ged > b.json
gedcom combine a.ged b.ged --strategy zip --dropped b.json -o tree2.ged
gedcom diff tree.ged tree2.ged
```

Give `--keep-header` to both commands to get the master's header back too
(`gedcom diff --include-header`). Without the reports, a family split between
files gets its `HUSB`, `WIFE` and `CHIL` lines back in one file's order. Either way the round trip
reproduces only the records reachable from the people extracted: a record
nothing cites (a `SUBM`, `REPO` or `SOUR` with no pointer to it) is in no
extract, and so not in the combined file.

### put

Corrects a file from a file of level-0 records, with no header, as `get`
prints them. Each record replaces the one with the same xref, in its place,
or is appended when the xref is new. `get`, edit, `put` is the edit loop:

```sh
gedcom get family.ged @I1@ > i1.ged
$EDITOR i1.ged
gedcom put family.ged i1.ged -o family-edited.ged
```

```text
wrote family-edited.ged: 1 replaced, 0 added, 0 unchanged
  replaced	@I1@
```

Every line `put` was not asked to change is written exactly as it was read,
so a record put back unedited leaves the output byte-identical. What the
decoder could not read cleanly in the records file is reported as `validate`
reports it, with its xref and its line number in that file; an error stops
the write. Pointers are not checked: run `validate` on the output. The header
is written as read; `--stamp` [stamps](#conventions) it. In `--format json`,
`fragment` names the records file, and `replaced`, `added` and `unchanged`
list the records, each with its `xref` and `type`, as `diff` lists them.

### put-header

Replaces a file's header with the lines `get <file> HEAD` prints, edited: to
drop lines another program left in it (`DEST`, `FILE`, `COPR`, `NOTE`), or
to make its `SOUR`, `DATE` and `SUBM` describe the tree itself.

```sh
gedcom get family.ged HEAD > head.ged
$EDITOR head.ged
gedcom put-header family.ged head.ged -o family-edited.ged
gedcom diff --include-header family.ged family-edited.ged
```

```text
wrote family-edited.ged: header replaced
```

Every line outside the header is written exactly as it was read, and a header
put back unedited leaves the output byte-identical. A header whose `GEDC.VERS`
or `CHAR` differs from the file's, as `get` prints it, is refused: that is
`convert`'s job. What the version requires of a header (`SOUR`, `SUBM`) is
not checked: run `validate` on the output. In `--format json`, `fragment`
names the header file and `header_replaced` is `false` for an unchanged one.

### delete

Deletes whole records by xref; [`strip`](#strip) removes lines inside
records by tag path. While other records still point at them, it writes
nothing, lists each pointer (the record holding it, the tag path to it, the
record it points at) and exits `1`:

```sh
gedcom delete family.ged @I2@ -o family-edited.ged
```

```text
family-edited.ged not written: pointers left to @I2@
references (1)
  @F1@	FAM.HUSB	@I2@
```

`--force` deletes anyway, leaving those pointers dangling in the output.
`-` reads more xrefs from stdin, as for [`get`](#get).

### edit-name

Edits one of a person's names, addressed by its position among the person's
`NAME` lines, counted from 1 in file order. It can move the name, with every
line under it, to another position; set or clear its `TYPE` or `NICK`; and
set its value, rewriting the `GIVN`, `SURN` and `NSFX` lines under it to the
text before, between and after the slashes and removing a part left empty.
Citations and notes under the name stay as they are:

```sh
gedcom edit-name family.ged @I1@ 2 --move-to 1 --type birth -o fixed.ged
```

```text
wrote fixed.ged: @I1@ name 2, now name 1
  before	1 NAME Ada /Example/ | 2 SOUR @S1@
  after	1 NAME Ada /Example/ | 2 TYPE birth | 2 SOUR @S1@
```

Which name is right is yours to say; the command infers nothing. The output is
validated before it is written: an edit that adds a finding the input did not
have, such as a `TYPE` GEDCOM 7.0 does not define, writes nothing and exits
`1`. A record the edit leaves unreferenced (`UNREFERENCED_RECORD`) does not
stop the write; `validate --min-severity info` lists those. In `--format json`
the name is at `position` and, after `--move-to`, at `new_position`, with its
lines `lines_before` and `lines_after`.

### retag

Gives every line at one tag path a new tag: the bulk edit for a structure
written with one tag that belongs under another, such as a vendor tag that
has a standard form. The path is one `list <file> tags` prints, a record type
and the tags down to the line, and only lines at exactly that path are
renamed. Each keeps its value and the lines under it; `--add` puts a new line
directly under each, and may be repeated:

```sh
gedcom list --vendor family.ged tags
gedcom retag family.ged INDI._MILT EVEN --add "TYPE Military Service" -o out.ged
```

```text
wrote out.ged: 34 lines INDI._MILT renamed EVEN, 34 lines added, 24 records changed
```

A structure that already has a line `--add` would add is reported with its
xref and line, and nothing is written. In `--format json` the counts are
`lines_renamed`, `lines_added` and `records_changed`. The output is validated before it is
written, as `edit-name` does: an edit that adds a finding the input did not have,
such as an `EXID` under a citation, where GEDCOM 7.0 permits none, writes
nothing and exits `1`. A path no line is at writes the file byte-identical.

### strip

Removes every line at one tag path, with every line under it: the bulk edit
for bookkeeping a record no longer needs, such as an importer's ids and
upload metadata on a media record once its file is matched. The path is one
`list <file> tags` prints, and only lines at exactly that path are removed:
`OBJE._OID` leaves an `_OID` under an `INDI` as it is. Xrefs after the path
limit it to the records they name, and `-` reads more from stdin, as for
[`extract`](#extract); a line starting with `#` is skipped, so a list of
xrefs can carry notes:

```sh
gedcom list --vendor family.ged tags
gedcom strip family.ged OBJE._OID @O1@ @O2@ -o out.ged
```

```text
wrote out.ged: 3 lines OBJE._OID removed, 1 line under them, 2 records changed
```

A named xref the file lacks, or of another record type than the path's, is
an error. The command decides nothing: the output is validated before it is
written, as `retag` does, and a removal that adds a finding the input did not
have, such as a media record left with no `FILE`, writes nothing and exits
`1`. A path no line is at writes the file byte-identical. In `--format json`
the counts are `lines_removed`, `substructures_removed` and
`records_changed`, and `xrefs` lists the xrefs given (`[]` for none).

### hoist

Moves every line at one tag path up to its record, with every line under
it: the bulk edit for a structure written under a line that takes none, such
as a citation of a person's sex from a vendor export, which `validate`
reports as not permitted under `SEX` in GEDCOM 7.0. Each line keeps its tag
and value and goes after the record's last line at level 1, its
substructures each up by as many levels: `INDI.SEX.SOUR` becomes
`INDI.SOUR`. A deeper path still goes to the record, not to the line's
parent: `INDI.BIRT.SOUR.PAGE` puts `PAGE` at level 1 of the `INDI`. A moved
structure equal to one already at the record, with the
same lines under it, is dropped rather than repeated. Xrefs after the path
limit it to the records they name, as for `strip`:

```sh
gedcom hoist family.ged INDI.SEX.SOUR -o out.ged
```

```text
wrote out.ged: 3 lines INDI.SEX.SOUR moved to the record, 1 dropped as repeats, 3 records changed
  @I1@	2 moved	0 dropped
  @I2@	1 moved	0 dropped
  @I3@	0 moved	1 dropped
```

The command decides nothing: the output is validated before it is written,
as `retag` does, and a move that adds a finding the input did not have, such
as a `DATE` moved to an `INDI`, writes nothing and exits `1`. A path no line
is at writes the file byte-identical. In `--format json` the counts are
`lines_moved` and `lines_dropped`, in all and per record `changed`.

### move-value

Moves a value written on the wrong line of an event to the line it belongs
on, as a table says: an `ADDR` that is a building's name to the head of the
`PLAC`, a `PLAC` that is a street address to `ADDR`, or a `PLAC` that is
neither to a `NOTE` that keeps the words. The table is tab-separated with a
header row: `path` (a tag path as `list <file> tags` prints it, or `*.PLAC`
for a `PLAC` under any event), `value` (the whole value, matched byte for
byte), `action` (`prepend PLAC`, `to ADDR`, `to PLAC` or `to NOTE`) and, for
`to NOTE`, a `prefix`:

```sh
gedcom move-value family.ged moves.tsv -o out.ged
```

```text
wrote out.ged: 4 lines moved, 1 MAP removed, 3 records changed
  row 2	INDI.BIRT.ADDR	Example General Hospital	prepend PLAC	1 moved, 1 MAP removed, 1 record changed
  row 3	*.PLAC	at home	to NOTE	3 moved, 0 MAP removed, 3 records changed
  unmatched	row 4	*.ADDR	Nowhere
```

`prepend PLAC` removes the `MAP` under that `PLAC`, since its point was the
old place's. A line the action cannot be applied to is reported with its
record and line, and nothing is written: `to ADDR` or `to PLAC` on an event
that has one already, `prepend PLAC` on an event with no `PLAC` or to a
`PLAC` with a `FORM` or `TRAN` that describes the old value, or a line with
substructures no action accounts for. The command decides nothing:
which values are building names is the table's to say. The output is
validated before it is written, as `retag` does, and a table with no rows
writes the file byte-identical. In `--format json` each table row is under
`moves`, by its `row` (its table line), with its action as written in `move`
and `values_moved`; the rows that matched nothing are `unmatched_rows`, and a
line refused gives its `reason`: `occupied`, `missing`, `conflict`,
`described` or `substructures`.

### fold-publ

Folds the `DATE` and `PLAC` that vendor exports, such as Ancestry's, write
under a source's `PUBL` into the `PUBL` text, where GEDCOM 5.5.1 and 7.0 can
hold them; `validate` reports them as not permitted under `PUBL`. The value
is written in citation order, `<place>: <publisher>, <date>`, leaving out a
part that is missing, and the `DATE` and `PLAC` lines are removed.
Xrefs after the file limit it to the source records they name, as for
`strip`:

```sh
gedcom fold-publ family.ged -o out.ged
```

```text
wrote out.ged: 2 PUBL folded
  folded	@S1@	Example Publishing, Inc	Springfield, Example County, Ohio, USA: Example Publishing, Inc, 2010
  folded	@S2@	Example Press	Example Press, 1901
```

A `PUBL` with two `DATE` or two `PLAC` lines, or a `DATE` or `PLAC` with
lines under it other than its continuation lines, such as a `MAP`, is
reported with its record and line, and nothing is written (JSON `reason`
`repeated` or `substructures`). The output is validated before it is written,
as `retag` does, and a file with no `PUBL` to fold is written byte-identical.
In `--format json` each `PUBL` folded gives its value `before` and `after`.

### keep-latest-chan

Keeps the latest of a record's `CHAN` lines and removes the others, with the
lines under them. A record holds one `CHAN` in GEDCOM 5.5.1 and 7.0, but
merged files and vendor exports can hold several, which `validate` reports
as `CARDINALITY_EXCEEDED`; only the latest says when the record last
changed. The latest is decided by `DATE`, then `TIME`, in every record type.
A removed `CHAN`'s `NOTE` and `SNOTE` lines are reported, a pointer by its
xref, since they may say what the kept one does not. Xrefs after the file limit it to the
records they name, as for `strip`:

```sh
gedcom keep-latest-chan family.ged -o out.ged
```

```text
wrote out.ged: 1 CHAN removed from 1 record, 1 record skipped
  kept	@I1@	line 14	8 DEC 2007 09:54:54
  removed	@I1@	line 10	12 APR 2007 21:32:00
  note	@I1@	line 10	Imported from the old tree
  skipped	@S1@	lines 35, 37	CHAN lines tie for the latest
```

A record with a `CHAN` whose `DATE` is missing or not an exact date, or
whose `TIME` is not a time, or whose latest `CHAN` lines tie, is reported as
skipped and left as read (JSON `reason` `unreadable` or `tie`, with the
`chan_lines`). A record with one `CHAN` is unchanged, and a file with no
repeated `CHAN` is written byte-identical. In `--format json` each record
changed gives the `latest` `CHAN` and those `removed`, each with its `line`,
`date`, `time` and `notes`.

### add-event

Adds an event, with its `DATE` and source citations, to each record a table
names: the bulk edit for marriages, divorces or burials read off a register.
The table is tab-separated with a header row: `xref`, `tag` (such as `BIRT`
or `MARR`), `date`, and optionally `source` (a `SOUR` record's xref) and
`page`. Rows with the same xref, tag and date become one event, with a
citation per row:

```text
xref	tag	date	source	page
@F12@	MARR	3 MAY 1901	@S4@	Ledger, row 17
@F30@	MARR	JUN 1922	@S4@	Ledger, rows 40 and 41
@F30@	MARR	JUN 1922	@S5@	Ledger, row 8
```

```sh
gedcom add-event family.ged events.tsv -o out.ged
```

```text
wrote out.ged: 1 event added, 1 citation, 1 record changed, 1 refused
  added	@F12@	MARR	3 MAY 1901	1 citation	row 2
  refused	@F30@	MARR	JUN 1922	has MARR at line 212	rows 3, 4
```

Each event goes at the end of its record as `1 MARR`, `2 DATE`, `2 SOUR` and
`3 PAGE` lines, the date written as `rewrite-dates` writes it. A record that
already has an event of that tag is refused and named in the report, and the
other events are still added; `--repeat` adds a second one anyway. In JSON,
a refused event's `existing_line` is the input line of the event already
there, or `null` when an earlier event of the table added it, whose table
rows are then its `existing_rows`; the counts are `events_added`,
`citations_added` and `records_changed`. An xref
the file lacks, a source that is not a `SOUR` record, a date gedcom-go does
not parse or a malformed row is reported with its table line, and nothing is
written. The command decides nothing: the output is validated before it is
written, as `retag` does, so a tag the record cannot hold (`MARR` on an
individual, `BIRT` on a family) writes nothing and exits `1`. A table with
no rows writes the file byte-identical.

### rewrite-dates

Rewrites every `DATE` value that is a date into the form GEDCOM 7.0 writes it
in: months and keywords in capitals and, in a 7.0 file, no leading zeros on a
day or year. It is the bulk edit for a file converted from 5.5.1, or exported
by a program that writes `7 Jun 1882`, `abt 1923` or `07 JUN 1882`:

```sh
gedcom rewrite-dates family.ged -o out.ged
```

```text
wrote out.ged: 3 DATE rewritten, 2 skipped, 1 record changed
  skipped	@I2@	line 18	not-a-date	7 June 1882
  skipped	@I2@	line 20	not-a-date	about 1923
```

A value is rewritten only when gedcom-go parses it as a date and parses the
rewritten value to the same date, so only the spelling changes. Anything else
is left as written and listed as skipped, with its xref, line and reason: a
value that is `not-a-date`, such as a month spelled out, a 5.5.1 date
`phrase` in parentheses, or a value `continued` on `CONC` or `CONT` lines.
Making a date of one is an edit for `put`. `--format json` also lists each
rewritten line with its `before` and `after` value.

A 5.5 or 5.5.1 file has its letter case rewritten and keeps its leading zeros:
5.5.1 does not advise against them, and writes the year 96 as `096`. Only
`DATE` lines in records are read: the header's `DATE`, `SDATE`, an extension
tag such as `_DATE`, and the `PHRASE` and `TIME` under a `DATE` are never
changed. Every other line is written as read, so a file already in the form
comes back byte-identical. The specification passages are quoted in
[docs/spec-references.md](docs/spec-references.md#date-values-letter-case-and-leading-zeros).

### convert

Rewrites a file as GEDCOM 5.5.1 or 7.0 with gedcom-go's converter, to a new
file, always in UTF-8. It brings a legacy 5.5 ANSEL file up to the version
and encoding of the rest of a working set:

```sh
gedcom convert legacy.ged --to 5.5.1 -o legacy-utf8.ged
gedcom convert --fail-on-loss legacy.ged --to 7.0 -o legacy-v7.ged
gedcom convert --format json legacy.ged --to 5.5.1 -o out.ged | jq .data_loss
```

```text
legacy.ged: 7.0 -> 5.5.1, wrote out.ged
data loss (1)
  EXID tags	Tag not supported in GEDCOM 5.5.1	@I1@
dropped (1)
  Individual @I1@ > EXID	EXID		Tag not supported in GEDCOM 5.5.1
transformations (2)
  ...
```

The report ends with what validation finds in the output, its errors and
warnings, as `validate` reports them (`counts` and `findings` in JSON). A
conversion that loses data still writes the output and exits `0` unless
asked to fail. 5.5 is not a target, since 5.5 does not allow UTF-8. Text from
an ANSEL file is written decomposed (a letter followed by a combining
accent), as gedcom-go decodes it.

### merge

`gedcom merge` folds one record into another of its type: `merge people`,
`merge families`, `merge sources`, `merge repositories` and `merge media`.

#### Merging people and families

`merge people` folds one individual into another, once you have confirmed
they are the same person (say, a pair [`duplicates`](#duplicates) found);
nothing is merged on its own. The first xref is kept, the second is dropped,
and the result is written to a new file. `merge families` does the same for
two families:

```sh
gedcom merge people family.ged @I1@ @I7@ -o merged.ged
gedcom merge families merged.ged @F1@ @F4@ -o merged2.ged
gedcom merge people --format json family.ged I1 I7 -o merged.ged | jq '.merges[].moved[] | select(.conflict)'
```

```text
conflict	BIRT	1 BIRT | 2 DATE 1802 | 2 SOUR @S1@
moved	DEAT	1 DEAT | 2 DATE 14 NOV 1878
moved	FAMS	1 FAMS @F4@
deduplicated	NAME	1 NAME Ada /Example/
repointed	@F4@	FAM.WIFE
collapsed	@F3@	FAM.CHIL
candidate	@I3@	@F1@	@F4@
```

Each line says what happened to one substructure or pointer. A `conflict`
was moved, but the kept record already held that tag with other lines: one
fact stated two ways, or two facts, so check which. A `candidate` is a pair
of families the kept person is now a spouse in with the same partner, which
`merge people` leaves for `merge families`. Run `validate` on the result.

A line the record may hold only once, such as `SEX`, is folded into the kept
record's when the value is the same and no line under it that may occur once
differs: the lines under the dropped one that the kept one lacks, such as a
citation, are added under it, and the fold is reported as `folded`. Otherwise
it is moved beside the kept one and reported as a `conflict` (a `CHAN` with
another `DATE` is one), and `validate` reports the repeat as
`CARDINALITY_EXCEEDED`.

Two files rarely write one event with the same lines, so a person merged from
several files can end up with one `BIRT` per file. `--fold-events` (on both
commands) folds an event of the dropped record into the kept record's event
of the same tag when their dates are the same date, however written
(`7 DEC 1977`, `07 Dec 1977`), and their places agree or only one has a
place; the kept event gains the other's citations, notes and place. Each fold
is reported as `folded`, with the dropped event's lines and the kept event's
once every fold into it is done. Events that differ in date stay separate and are reported as
conflicts. `--help` gives the full rule.

After [`combine`](#combine), the second file is often trusted for its new
people and their links but not for what it says about people the tree
already has. `merge people --links-only` takes only the dropped person's
family links (`FAMC` and `FAMS`, with the lines under them, such as `PEDI`),
repoints every pointer to them as usual, and reports each other substructure
(names, events, notes, citations) as `discarded`, a line the output lacks:

```sh
gedcom merge people --links-only joined.ged @I1@ @B_I7@ -o merged.ged
```

```text
moved	FAMS	1 FAMS @B_F3@
discarded	NAME	1 NAME John /Doe/
discarded	BIRT	1 BIRT | 2 DATE 1850
repointed	@B_F3@	FAM.HUSB
```

The JSON report lists them under `discarded`, which is present (empty when
nothing was discarded) whenever `--links-only` is given. A dropped person with no
family links is refused: nothing is written and the command exits `1`, with a
`refused` line per pair (JSON `refused`, each with `row`, `keep`, `drop` and
the `reason` `no-family-links`, present whenever `--links-only` is given).
`--links-only` can't be given with `--fold-events`. It works with `--batch`
and several drops.

A record only a discarded line pointed at, such as a source cited under a
discarded birth, stays in the file, and `validate` does not report it. Check
the sources the discarded lines cite with [`refs`](#refs), which lists
nothing for a record nothing points at, and remove the ones you don't need
with [`delete`](#delete).

#### Merging sources, repositories and media

`merge sources` folds one source record into another: a file combined from
two exports of one site often holds the same source many times. Every
citation of the dropped source is repointed to the kept one, with its own
lines (`PAGE`, `DATA`, vendor tags) untouched, and the dropped source is
removed. `merge repositories` does the same for two repositories, repointing
the sources' `REPO` lines:

```sh
gedcom merge sources family.ged @S1@ @S7@ -o merged.ged
gedcom merge repositories merged.ged @R1@ @R2@ -o merged2.ged
gedcom merge sources --format json family.ged S1 S7 -o merged.ged | jq '.merges[].dropped'
```

```text
conflict	_APID	1 _APID 1,5678::0
dropped	TITL	1 TITL Example parish register, 1800-1850	1 TITL Example parish register
deduplicated	REPO	1 REPO @R1@
repointed	@F1@	FAM.SOUR
```

The report is the merge people one, with one more kind of line. A line a
source or repository may hold only once (`TITL`, `AUTH`, `PUBL`, `NAME`,
`ADDR` and so on) is carried when the kept record has none; when the kept
record holds a different one, it stays, and the dropped record's is reported
as `dropped`, beside the kept one, and is not in the output. Other lines
(`NOTE`, `REFN`, vendor tags such as `_APID`) are carried, and reported as a
`conflict` when the kept record already held that tag with other lines.
`--help` lists what each command carries. Run `validate` on the result.

`merge media` does the same for two multimedia (`OBJE`) records, such as one
photo an export wrote twice, repointing every `OBJE` link to the dropped
record:

```sh
gedcom merge media family.ged @O1@ @O2@ -o merged.ged
```

```text
moved	NOTE	1 NOTE Scanned from the family album
folded	FILE	1 FILE photos/ada.jpg | 2 FORM image/jpeg | 2 TITL Ada Example, about 1820	1 FILE photos/ada.jpg | 2 FORM image/jpeg | 2 TITL Ada Example, about 1820
dropped	TITL	2 TITL Ada, 1820	2 TITL Portrait
repointed	@I2@	INDI.BIRT.SOUR.OBJE
repointed	@I2@	INDI.BIRT.OBJE
collapsed	@I1@	INDI.OBJE
```

A `FILE` the kept record holds with the same path is `folded` into it, with
the lines under it the kept one lacks; a `FILE` with another path is carried
beside the kept one and reported as a `conflict`, since the record then names
two files. A record that linked both is left with one link, the other
`collapsed`; a `TITL` (or, in 7.0, a `CROP`) under the removed link that
differs from the kept link's is reported as `dropped`.

One run can merge many pairs, on all five merge commands. Name several drops
after the keep (`-` reads more from stdin), or give `--batch` a
tab-separated file of pairs, one per line: keep, then drop:

```sh
gedcom merge sources family.ged @S1@ @S7@ @S9@ -o merged.ged
gedcom merge sources family.ged --batch pairs.tsv -o merged.ged
```

```text
# pairs.tsv
@S1@	@S7@
@S2@	@S8@
```

The merges run in the order given, each on the result of the one before, so
the output is the file the same pairs give merged one per run, each run on the
last one's output. A record an earlier pair kept may be dropped by a later
one. Every pair is checked first: one that names a missing record or one of
another type, merges a record into itself, or names a record an earlier pair
dropped is reported by argument or by line, and nothing is written: a bad
`--batch` row exits `3`, as a malformed table, and so does a missing record
or one of another type given as an argument; merging a record into itself or
naming a drop twice on the command line exits `2`. The report lists each
pair's lines in turn, each starting with the pair's keep and drop. A single
`<keep> <drop>` prints the report above, unlabeled.
`--format json` gives one report for the file written, with one report per
pair under `merges`, for a single pair too: `keep`, `drop`, and a list per
kind of line, `repointed` and `collapsed` holding pointers with `from`,
`path` and `to` as [`delete`](#delete) lists them, and `moved` each
substructure with its `conflict`, `true` or `false`. On every merge command
`--stamp` [stamps](#conventions) the header, which is otherwise written as
read.

### repeated-events

Reports the events one individual or family already holds twice: what a
file is left with by merges made without `--fold-events`, or by an import.
Two events are the same by the rule `--fold-events` folds by, which
`gedcom repeated-events --help` and `gedcom merge people --help` both give;
an event with no `DATE` (a residence with only an address) is never
reported. `--fold` folds each group into its first event, as `--fold-events`
does, and writes the result to a new file:

```sh
gedcom repeated-events family.ged
gedcom repeated-events family.ged @I1@ @F2@
gedcom repeated-events --fold family.ged -o folded.ged
```

```text
repeated	@I1@	BIRT	1 BIRT | 2 DATE 7 DEC 1977	1 BIRT | 2 DATE 07 Dec 1977 | 2 SOUR @S1@
repeated	@F1@	MARR	1 MARR | 2 DATE 12 JUN 2000 | 2 PLAC Exampletown	1 MARR | 2 DATE 12 JUN 2000
```

With `--fold`, the report lists each event removed as `folded`, with the
record, its lines and those of the event it was folded into, as
`merge people` does. Records with nothing to fold are written as read, and
folding the output again folds nothing.

In `--format json` each group's `members` gives each event's `position` and
`lines`. The position is the event's place among the record's lines with its
tag, from 1: what [`fold-event`](#fold-event) `--keep` and `--drop` take, to
fold one event of a group into another by hand.

### repeated-names

Reports the names one individual holds twice, often with different citations
under each copy, and with `--fold` folds each into the first, writing a new
file. Two names are the same when their values are equal by the rule
`list names` gives `see` by, their `TYPE`s agree (or neither has one),
and each name piece (`GIVN`, `SURN`, `NSFX` and the rest) both have is
written identically; a piece only one has does not keep them apart.
`gedcom repeated-names --help` gives the full rule:

```sh
gedcom repeated-names family.ged
gedcom repeated-names --fold family.ged -o folded.ged
```

```text
repeated	@I1@	NAME	1 NAME John /Example/ | 2 SOUR @S1@ | 3 PAGE 1	1 NAME john example | 2 SOUR @S1@ | 3 PAGE 2
```

The first name keeps its lines and gains each line of the others it lacks,
so a citation both hold line for line is kept once. The report and the rest
of the file behave as for `repeated-events`.

### fold-event

Folds two events of one individual or family that you have decided are one
event, whether or not `repeated-events` finds them the same: two births on
one date, one at a state and one at a town in it, say. Name the record, the
tag and the two events by their positions among the record's lines with that
tag, counted from 1 in file order as `repeated-events` lists them:

```sh
gedcom fold-event family.ged @I1@ BIRT --keep 2 --drop 1 --note-prefix "Also given as " -o out.ged
gedcom fold-event family.ged --batch folds.tsv --note-prefix "Also given as " -o out.ged
```

```text
wrote out.ged: 1 event folded, 1 conflict noted
folded	@I1@	BIRT	1 BIRT | 2 DATE 7 DEC 1977 | 2 PLAC Ohio, USA | 2 SOUR @S1@	1 BIRT | 2 DATE 7 DEC 1977 | 2 PLAC Springfield, Example, Ohio, USA | 2 SOUR @S2@ | 2 SOUR @S1@ | 2 NOTE Also given as PLAC Ohio, USA
noted	@I1@	BIRT	2 PLAC Ohio, USA	2 PLAC Springfield, Example, Ohio, USA
```

Every line the kept event lacks is moved under it, and one both hold
identically is kept once. A line the event may hold only once (`PLAC`,
`DATE`, `TYPE`, `AGE` and the rest) that the kept event holds differently,
or a different value of the event itself, is a conflict: with
`--note-prefix` it is written under the kept event as
`NOTE <prefix><TAG> <value>`; without it, nothing is written and the exit
code is 1, so no value is dropped silently. `--batch` reads tab-separated
rows of xref, tag, keep and drop, counted in the input as read, and applies
every row or none; a bad row exits `3`. The output is validated before it is written, as for
`retag`, and every other line of the file is written as read. In
`--format json` each fold gives its `keep_position` and `drop_position`, and
its `row` in the `--batch` file (`null` without one).

### combine

Joins files into one, in the order given, and writes it to a new file. No
people are merged. The strategy says what to do with an xref two files share:
`zip` for files cut from one master by [`extract`](#extract), where a shared
xref is the same record; `prefix` or `renumber` for unrelated trees. `prefix`
renames every record of each later file, so a record's origin can be read
from its xref; `renumber` renames only a later file's colliding xrefs:

```sh
gedcom combine paternal.ged maternal.ged --strategy zip -o tree.ged
gedcom combine mine.ged cousin.ged --strategy prefix --prefix C_ -o both.ged
```

```text
wrote both.ged: 412 records, 260 individuals, 98 families, header stamped (SOUR was ExampleSoft)
cousin.ged	@F1@	@C_F1@
cousin.ged	@F2@	@C_F2@
cousin.ged	@I1@	@C_I1@
...
```

Each renamed xref is a line (file, old, new). The header is the first
file's, [stamped](#conventions) unless `--keep-header` is given. In
`--format json` the counts of the file written are `record_count`,
`individual_count` and `family_count`; each header value of a later file that
was dropped is under `header_conflicts`, with `kept_value` and
`dropped_value`; and a `zip` conflict gives its `reason`: `type`, `value`,
`lines` or `untagged`.

## Conventions

These hold for every command, so scripts and agents can rely on them:

- **Results go to stdout, diagnostics to stderr.** Stderr is empty on
  success, except for a warning that a result is incomplete (`duplicates`,
  or `combine` dropping a later file's header values) or that a
  pointer was dropped (`extract`). A write command given `-o -` puts the file
  on stdout and its report on stderr; with `--format json` stderr then holds
  only that JSON report, on exit `1` too.
- **A terminal is never sent a file's control characters.** When stdout or
  stderr is a terminal, each control character but the newline and the tab is
  written escaped (`\x1b` for an escape), so a file from someone else cannot
  retitle the terminal or hide lines. Output that is piped or redirected is
  written as it is: `get` still prints what `put` takes back.
- **`--format json`** gives machine-readable output; the default is text.
  Every report is one JSON object, never a bare array, so a key can be added
  to it: a command that lists things puts them under a key (`list`'s under
  `items`). A command that writes a file reports `input` (the file read,
  `stdin` for `-`), `output` (the file written, `stdout` for `-o -`),
  `written`, `stamped` and `stamped_from` (the `SOUR` the stamp replaced, or
  `null`) before its own keys. A key means the same thing, with the same
  type, in every command (the glossary in
  [CONTRIBUTING.md](CONTRIBUTING.md#json-keys)). Every key is always
  present: a list with nothing in it is `[]`, and a value that is not known
  or does not apply, such as a missing date or the header where a record
  would be, is `null`, never `""` or `0`. A `reason` or `action` is a
  lowercase token the command's help lists.
- **The header names who wrote the file.** `extract` and `combine` make a new
  dataset, so they stamp its header: the input's `SOUR` structure is replaced
  by `1 SOUR gedcom-cli`, with `VERS` (what `gedcom --version` prints) and
  `NAME gedcom-cli`, and its `DEST`, `DATE` and `FILE` lines, which describe
  the input's export, are removed. Every other header line is kept.
  `--keep-header` writes the header as read, for a cut to be zipped back
  byte for byte. The other write commands edit a file in place of its author
  and write the header as read; `put` and the merge commands take `--stamp`
  to replace its `SOUR` structure the same way, leaving every other line,
  and `gedcom put --stamp file.ged /dev/null -o out.ged` does that to the
  output of any of them. In a 5.5 or 5.5.1 file the stamp keeps where the
  data came from as `2 DATA` under the new `SOUR`: the input's own `SOUR.DATA`
  with its lines, or else the input's `SOUR` value. GEDCOM 7.0 deprecates
  `HEAD.SOUR.DATA`, so a 7.0 header gets none. The report says when the
  header was stamped and what its `SOUR` was (`stamped` and `stamped_from` in
  JSON; `header stamped (SOUR was ...)` in a summary line, a `stamped HEAD`
  line in a merge report). [docs/spec-references.md](docs/spec-references.md)
  quotes the specification text this rule follows.
- **Exit codes** say whether there is a report to read:

  | Code | Meaning |
  | --- | --- |
  | `0` | The command succeeded. |
  | `1` | The command ran and its report says no: a check found a problem, or an edit was refused and nothing was written. The report is on stdout (on stderr with `-o -`), in the format asked for. |
  | `2` | The command line was wrong. |
  | `3` | The command could not run: an unreadable file, a decode error, no such record or an xref the file defines more than once, a malformed table (any bad row of a `<table.tsv>` or `--batch` file). Stderr says why; there is no report. |

  What makes each command exit `1`:

  | Command | Exits `1` when |
  | --- | --- |
  | `validate` | the file has an error-severity finding |
  | `media check` | a reference is missing, or a crop lies outside its image |
  | `combine` | the files conflict on a record |
  | `convert --fail-on-loss` | the conversion would lose data |
  | `delete` | other records still point at a record to delete |
  | `put`, `put-header` | the records or header given hold an error |
  | `edit-name`, `retag`, `strip`, `hoist`, `move-value`, `fold-publ`, `fold-event`, `add-event` | the edit would add a `validate` finding the input did not have, other than `UNREFERENCED_RECORD` |
  | `retag --add` | a structure already has a line `--add` would add |
  | `move-value`, `fold-publ` | a line cannot take the edit |
  | `fold-event` | the events conflict and no `--note-prefix` is given |
  | `media add` | a citation named is not on the record exactly once |
  | `media set` | a `FILE` holds another path and no `--replace` is given, or the record has no `FILE` or several |
  | `media title` | the record has several `FILE`s and none is named, or the one named is not there exactly once |
  | `merge people --links-only` | a person to drop has no family links |

  A command that lists what it finds exits `0`: `diff`, `duplicates`,
  `repeated-events` and `repeated-names` without `--fold`, `chart tree` with
  people in two generations, `media check --unreferenced` for the files no
  `FILE` names, `convert` without `--fail-on-loss`, and `extract` for the
  pointers it drops. A check (`validate`, `media check`) exits `1` on what it
  is for; a listing leaves the judgment to you.
- **Input files are never modified.** A command that writes a file takes it
  as `-o`, which may not name an input, and replaces an existing file only
  once the whole output is written, keeping that file's permissions. A
  `chart` command's `-o` is optional: its chart goes to stdout without it,
  except under `chart pedigree --continuations`, which writes one file per chart.
- **`-` reads the GEDCOM file from stdin**, for every command that takes
  one, so edits chain without a temporary file:

  ```sh
  gedcom strip family.ged OBJE._OID -o - | gedcom validate -
  gedcom retag family.ged INDI._MILT EVEN -o - | gedcom rewrite-dates - -o out.ged
  ```

  Messages and reports name that input `stdin`, and an output given as
  `-o -` `stdout`. Besides the GEDCOM file, `-` reads from stdin only where a
  command says so in its help and usage: every list of xrefs
  (`<xref|->...`, the merge commands' `<drop|->...`), read as words
  separated by spaces or newlines, a line starting with `#` skipped; the
  records of `put` and the header of `put-header`. A table (`<table.tsv>`,
  `--batch`) is always read from a path. Stdin is read once, so `-` may stand for one of those arguments
  only: given for both the file and the xrefs of `get`, the records of `put`
  or the second file of `diff`, it is a usage error (exit `2`) naming both.
- **Tables are tab-separated files**, in two forms. A command that does one
  thing given as arguments does many with `--batch <tsv>`, with the file
  given alone: one row per line, no header, its columns those arguments in
  order (`merge`, `fold-event`, `media add`, `media set`, `media title`). A
  command that only takes a table takes it as `<table.tsv>`: its first row is
  a header naming the columns, in any order, and columns of other names are
  ignored (`add-event`, `move-value`, `places apply`). In both, cells are not
  quoted, a line that is empty or holds only whitespace is skipped, a line
  starting with `#` is a comment and skipped (before the header too), and a
  `CRLF` line ending is read as `LF`. A bad row (a missing or extra column,
  a value that does not parse, a record the file lacks, a row that repeats
  or undoes another) makes the table malformed: every bad row is reported by
  line, nothing is written and the exit code is `3`. A table with no rows,
  with or without a header, writes the file as read and exits `0`.
- **`--redact-living`** replaces what the output says about a person presumed
  living with `Living`: name, dates, places, notes, addresses, and in `get`
  and the merge reports their raw lines. The xref, sex and family links stay,
  so the structure is still readable. A family with a living spouse keeps
  only its spouses and children, and a note record a hidden person or family
  points to reads `Living`. `validate` and `convert` still check the whole
  file; a finding about a hidden record reads `Living` instead of its message,
  and `diff` lists a changed hidden record with its lines replaced by
  `Living`. A command that writes a file always redacts its report, but only
  `extract` and `combine`, which make a new file to share, redact the file
  too: `edit-name`, `retag`, `strip`, `hoist`, `move-value`, `fold-publ`,
  `keep-latest-chan`, `add-event`, `rewrite-dates`, the merge commands,
  `repeated-events`, `repeated-names`, `fold-event` and `convert` edit or
  rewrite the whole tree and write it unredacted. A command with nothing to
  redact rejects the flag as a usage error (exit `2`) rather than ignore it:
  `put`, `put-header`, `delete`, `media check`, `media add`, `media set`,
  `media title` and `places apply`. Source, media, repository and submitter records are not
  redacted, even when a hidden record cites them, and neither is the header
  (`get HEAD`): check their titles, file names and addresses yourself. `refs` prints xrefs and
  tag paths only, and prints them all. Use it before pasting
  output into an issue, a forum post or a chat.
- **Who is presumed living** is gedcom-go's rule: no death, burial or
  cremation, and no date of the person's, of a family they are a spouse in or
  of their children, more than `--living-years` (default 110) before
  `--reference-year` (default `0`, the current year). A person with no dates
  at all is presumed living. Fix `--reference-year` for reproducible output.

## Compatibility

From v1.0, a change that breaks any of these comes only in a new major
version:

- command and subcommand names;
- positional arguments and their order, and what `-` reads from stdin;
- flag names, what they mean, the values they take and their defaults;
- the input formats: tag paths and the two table forms;
- JSON keys, their types and the shape of each command's `--format json`
  output;
- the `reason` and `action` tokens in JSON: one is never renamed or removed;
- exit codes and their meaning;
- the rest of [Conventions](#conventions): results on stdout and diagnostics
  on stderr, stderr empty on success, inputs never modified;
- the content of a file a command writes, given the same input and flags,
  and text output that is itself data: `get`'s GEDCOM lines, which `put`
  takes back, and a chart written to stdout.

These may change in any release:

- the wording of other text output, its columns included, and of error
  messages on stderr (errors are text even with `--format json`); a script
  should read `--format json`;
- new keys added to a JSON object, and new `reason` and `action` tokens;
- new commands and new flags;
- what `gedcom --version` prints;
- the Go packages: all of them are under `internal/`, so there is no Go API,
  and this promise covers the command line only.

### Results gedcom-go decides

gedcom-go decodes, validates, converts and encodes, and these follow it. A
gedcom-go upgrade may change them in a minor release:

- `validate` finding codes: new ones, reworded messages and what a code
  covers;
- who is presumed living;
- `duplicates` scores;
- how a line is encoded in a written file.

A written file differs from release to release in two places even when the
input and flags are the same: the `VERS` line that `extract` and `combine`
stamp is the release that wrote it, and `convert` writes the header that
gedcom-go's converter gives it rather than the header as read.

### Deprecation

A command, flag or JSON key that is to go keeps working and is marked
deprecated in its `--help` for at least one minor release, then is removed
only in a new major version.

## Development

```sh
make check   # vet, test, gofmt: what CI runs
make build   # ./bin/gedcom
```

[CONTRIBUTING.md](CONTRIBUTING.md) has the rules for adding a command, the
map from each contract to its code and test, and how to develop against a
local gedcom-go.

Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
Releases are cut by release-please from the commits on `main`: `feat` and `fix`
(including Dependabot's `fix(deps)`) and `perf` open or update a release PR,
and merging it tags the release and publishes the binaries. Other types, such
as `docs`, `ci` and `chore`, do not release on their own. A breaking change
(`!` or a `BREAKING CHANGE:` footer) bumps the major version; see
[Compatibility](#compatibility) for what counts as one.

Link issues from the pull request description (`Closes #N`, or `Refs #N` for
partial work), not from commit messages. release-please writes any issue a
commit mentions into the release PR as "closes", so the release would close an
issue that was only referenced.

Write pull request titles as plain prose (`Add a validate command`), not as
conventional commits. A merge commit carries the PR title as its body, and
release-please would count a conventional title as a second copy of the
change. CI checks the title; Dependabot's titles are rewritten automatically.

## License

[MIT](LICENSE)
