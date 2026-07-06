# floptools

[![code quality 100% vibed](https://img.shields.io/badge/code_quality-100%25_vibed-orange)](#quality)

A Go library and CLI tool for creating and inspecting FAT12/FAT16 floppy disk images.

## Supported Formats

| Format | Size  | Type |
|--------|-------|------|
| 320k   | 320KB | 5.25" DSDD |
| 360k   | 360KB | 5.25" DSDD |
| 720k   | 720KB | 3.5" DSDD |
| 1.2m   | 1.2MB | 5.25" DSHD |
| 1.44m  | 1.44MB| 3.5" DSHD |
| 2.88m  | 2.88MB| 3.5" DSXD |

## Usage

### CLI

```
floptool create -f <format> -o <output> <input...>
floptool list <image>
floptool info <image>
```

**Examples:**

```bash
# Create an image from a directory
floptool create -f 1.44m -o disk.img ./myfiles

# Create with a volume label
floptool create -f 360k -o disk.img -l MYDISK file1.txt file2.txt

# List files in an image
floptool list disk.img

# Display image info
floptool info disk.img
```

## Building

```bash
make build   # Build the floptool binary
make test    # Run tests
make install # Install to $GOPATH/bin
```

## Quality

This project is almost entirely vibe-coded with **zero code review** for correctness, 
soundless of implementation, security etc... Use it how you will with that context in mind.
