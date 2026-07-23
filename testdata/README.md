# testdata

Drop a real CS2 `.dem` file here to exercise the parser/pipeline against
real data. Files in this directory are gitignored (`testdata/*.dem`) —
they're large binaries and not meant to be committed.

`internal/processing/parse_real_test.go` automatically picks up the first
`*.dem` file found here and runs the parser against it; the test is skipped
if the directory is empty.
