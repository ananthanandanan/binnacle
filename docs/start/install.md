# Install

Binnacle is one binary for macOS and Linux, on Apple silicon, Intel, and ARM. It needs nothing
else: no AWS CLI, no runtime. It reads the AWS profiles you already have.

## With Homebrew (macOS)

```bash
brew install ananthanandanan/tap/binnacle
```

`brew upgrade binnacle` gets the next version. Homebrew clears the download mark that makes macOS
refuse unsigned apps, so you don't see the warning below.

## With Go

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
go install github.com/ananthanandanan/binnacle@latest
```

Go puts `binnacle` in `$(go env GOPATH)/bin`, which is usually `~/go/bin`. If your shell says
`command not found`, add that folder to your `PATH`:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"   # add this line to ~/.zshrc or ~/.bashrc
```

## From a release

Each release on the [Releases page](https://github.com/ananthanandanan/binnacle/releases) has a
`.tar.gz` for each system, named like `binnacle_0.1.0_darwin_arm64.tar.gz`, and a
`checksums.txt`.

| Your machine | Pick |
| --- | --- |
| Mac with Apple silicon (M1 and later) | `darwin_arm64` |
| Mac with Intel | `darwin_amd64` |
| Linux on x86-64 | `linux_amd64` |
| Linux on ARM (Graviton, Raspberry Pi 4 and later) | `linux_arm64` |

Check the download against `checksums.txt`, unpack it, and move `binnacle` to a folder on your
`PATH`:

```bash
FILE=binnacle_0.1.0_darwin_arm64.tar.gz           # the one you downloaded
grep " $FILE\$" checksums.txt | shasum -a 256 -c   # on Linux, sha256sum -c works too; it should say OK
tar -xzf "$FILE" binnacle
sudo mv binnacle /usr/local/bin/
```

!!! warning "macOS says binnacle was Not Opened"

    The release binaries are not signed by Apple. If you downloaded the archive with a browser,
    macOS refuses to run `binnacle` the first time, with a window like this:

    > **"binnacle" Not Opened.** Apple could not verify "binnacle" is free of malware that may
    > harm your Mac or compromise your privacy.

    Older macOS versions say *the developer cannot be verified* instead. Click **Done**, not
    **Move to Bin**, which deletes the file. Then clear the download mark once, on the file where
    it is:

    ```bash
    xattr -d com.apple.quarantine /usr/local/bin/binnacle   # or ./binnacle, before you move it
    ```

    Or, without a terminal: open **System Settings → Privacy & Security**, scroll to the line about
    `binnacle`, and click **Open Anyway**.

    Files downloaded with `curl` or `go install` do not get this mark.

## From source

```bash
git clone https://github.com/ananthanandanan/binnacle.git
cd binnacle
go build -trimpath -ldflags "-s -w"
./binnacle --demo
```

`-trimpath -ldflags "-s -w"` leaves out debug data, so the binary is smaller, like the release
ones. Plain `go build` works too.

`./binnacle` runs the copy in this folder. To run it as `binnacle` from any folder, move it to a
folder on your `PATH`, like `/usr/local/bin` or `~/go/bin`.

## Check it works

```bash
binnacle --version     # binnacle v0.1.0 (commit 1a2b3c4, 2026-12-11)
binnacle --demo        # made-up data, no AWS calls
```

A build from `go install` says the version only, like `binnacle v0.1.0`. A build from source says
`binnacle dev`, with the commit when it comes from a git checkout.

Next: [First run](first-run.md).
