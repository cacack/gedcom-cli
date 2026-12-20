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
| Command names, flags, JSON keys and JSON shapes change only on purpose. | Golden files in `internal/cli/testdata/golden/` | `TestSurfaceGolden` (every command and flag) and `TestJSONGolden` (each command's `--format json`) in `golden_test.go`: add the command to `TestJSONGolden`'s table, which fails for a command with no row, with an input that gives a non-empty report. A change meant to show rewrites the golden files with `go test ./internal/cli -run 'TestSurfaceGolden\|TestJSONGolden' -update`; review their diff |
| `--redact-living` is honored, or rejected, never ignored. | Decode through `openDocument` (`living.go`). A command that must see the whole file (`validate`), or that writes one, redacts its results with `hiddenRecords` instead. Only `extract` and `combine` redact the file they write (README "Conventions"). A command with nothing to redact is listed in `withoutRedaction` (`living.go`), which rejects the flag with a usage error. | `TestRedactLiving` (`living_test.go`): add the command to its table; the test fails for a command with no row and not in `withoutRedaction`, whose commands `TestRedactLivingRejected` runs. A new write command also goes in `TestRedactLivingWholeFiles`, or redacts its file and says so in the README |
| `-` reads the file from stdin, and may stand for one argument only. | Decode through `decodeFileWithOptions` (`root.go`), which every decode path ends in; name the input in a report with `inputName` and the output with `outputName` (`write.go`). List the arguments that read stdin in `stdinArgs` (`root.go`); the help note and the usage error come from it. | `TestStdinFile` and `TestStdinArgs` (`stdin_test.go`): add the command to `TestStdinFile`'s table; both fail for a command with no row |
| An input file is never written to; a command that changes data writes a new file. | `addOutputFlag`, `outputPath` and `writeOutput` (`write.go`) | The command's own tests |
| A write command keeps the file's layout: with no change requested, its output is byte-identical (CONSTITUTION.md C2). | Decode with `decodeForWrite`, encode with `encodeDocument` (`write.go`) | `TestRoundTripByteIdentical` (`roundtrip_test.go`): add the command to `writeCommands`. A command that always changes the file goes in `changingWriteCommands` instead, naming its own test that only the lines it means to change differ. `TestWriteCommandsListed` fails for a command with an `--output` flag in neither; a `chart` command, which writes a graph, not GEDCOM, is exempt. |
| What a command acts on is an argument, in this order: the file, then xrefs, tag paths or a table. A choice is a flag, required only when no default is safe (`convert --to`, `combine --strategy`). `--batch <tsv>` is the many-rows form of a command's own arguments, and with it the file is given alone. | `Use` and `Args` on the `cobra.Command` | Review |
| Test data is synthetic: no real people. | Fixtures in `internal/cli/testdata/` | Review |

Document the command in README "Usage" as well.

Run `make check` before opening a pull request: it runs what CI runs.
