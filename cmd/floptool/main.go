package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"floptools/fat"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "create":
		cmdCreate(os.Args[2:])
	case "list":
		cmdList(os.Args[2:])
	case "info":
		cmdInfo(os.Args[2:])
	case "help", "--help", "-h":
		printUsage()
	case "version":
		fmt.Println("floptool " + version)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `floptool - Create and inspect FAT floppy disk images

Usage:
  floptool <command> [options]

Commands:
  create    Create a new floppy disk image
  list      List files in a floppy disk image
  info      Display information about a floppy disk image
  help      Show this help message
  version   Show version

Run 'floptool <command> --help' for help on a specific command.
`)
}

func cmdCreate(args []string) {
	var (
		formatName string
		outputFile string
		volLabel   string
		showHelp   bool
	)

	// Parse flags
	var positional []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format", "-f":
			if i+1 < len(args) {
				i++
				formatName = args[i]
			}
		case "--output", "-o":
			if i+1 < len(args) {
				i++
				outputFile = args[i]
			}
		case "--label", "-l":
			if i+1 < len(args) {
				i++
				volLabel = args[i]
			}
		case "--help", "-h":
			showHelp = true
		default:
			if !strings.HasPrefix(args[i], "-") {
				positional = append(positional, args[i])
			}
		}
	}

	if showHelp {
		fmt.Fprintf(os.Stderr, `Usage: floptool create [options] <input...>

Create a new FAT12/FAT16 floppy disk image.

Options:
  -f, --format <format>   Floppy format (320k, 360k, 720k, 1.2m, 1.44m, 2.88m)
  -o, --output <file>     Output image file path
  -l, --label <label>     Volume label (max 11 chars, default: derived from input)
  -h, --help              Show this help message

Input:
  A directory path, or one or more file paths.
  When a directory is specified, all files in it are included recursively.

Examples:
  floptool create -f 1.44m -o disk.img ./myfiles
  floptool create -f 360k -o disk.img -l MYDISK file1.txt file2.txt
  floptool create -f 720k -o disk.img -l "DATA DISK" readme.txt prog.com
`)
		return
	}

	if formatName == "" {
		fmt.Fprintln(os.Stderr, "Error: --format is required")
		os.Exit(1)
	}
	if outputFile == "" {
		fmt.Fprintln(os.Stderr, "Error: --output is required")
		os.Exit(1)
	}
	if len(positional) == 0 {
		fmt.Fprintln(os.Stderr, "Error: at least one input file or directory is required")
		os.Exit(1)
	}

	// Get format
	format, err := fat.GetFormat(formatName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Create builder
	builder := fat.NewImageBuilder(format)

	// Set volume label
	if volLabel != "" {
		builder.SetVolumeLabel(volLabel)
	} else {
		// Derive from first input path
		abs, _ := filepath.Abs(positional[0])
		base := filepath.Base(abs)
		if !strings.ContainsAny(base, ".") {
			builder.SetVolumeLabel(base)
		} else {
			builder.SetVolumeLabel("NO NAME")
		}
	}

	// Add inputs
	for _, input := range positional {
		info, err := os.Stat(input)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot access %s: %v\n", input, err)
			os.Exit(1)
		}

		if info.IsDir() {
			err = addDirectory(builder, input, "")
		} else {
			data, err := os.ReadFile(input)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: cannot read %s: %v\n", input, err)
				os.Exit(1)
			}
			err = builder.AddFile(filepath.Base(input), data)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}

	// Build image
	fmt.Fprintf(os.Stderr, "Building %s floppy image...\n", format.Name)
	image, err := builder.Build()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error building image: %v\n", err)
		os.Exit(1)
	}

	// Write output
	if err := os.WriteFile(outputFile, image, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", outputFile, err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "Created %s (%d bytes) -> %s\n", format.Name, len(image), outputFile)
}

// addDirectory recursively adds all files from a directory to the builder.
func addDirectory(builder *fat.ImageBuilder, dirPath, imagePrefix string) error {
	return filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Get relative path from the root directory
		relPath, err := filepath.Rel(dirPath, path)
		if err != nil {
			return err
		}

		// Convert to forward slashes for FAT
		imagePath := strings.ReplaceAll(relPath, string(os.PathSeparator), "/")

		// Skip the root directory itself
		if imagePath == "." {
			return nil
		}

		// Add prefix if specified
		if imagePrefix != "" {
			imagePath = imagePrefix + "/" + imagePath
		}

		if info.IsDir() {
			return builder.AddDirectory(imagePath)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s: %w", path, err)
		}

		return builder.AddFile(imagePath, data)
	})
}

func cmdList(args []string) {
	var (
		formatName string
		showHelp   bool
	)

	var positional []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format", "-f":
			if i+1 < len(args) {
				i++
				formatName = args[i]
			}
		case "--help", "-h":
			showHelp = true
		default:
			if !strings.HasPrefix(args[i], "-") {
				positional = append(positional, args[i])
			}
		}
	}

	if showHelp {
		fmt.Fprintf(os.Stderr, `Usage: floptool list [options] <image>

List files in a FAT floppy disk image.

Options:
  -f, --format <format>   Floppy format (320k, 360k, 720k, 1.2m, 1.44m, 2.88m)
  -h, --help              Show this help message

If --format is not specified, the format is auto-detected from the image BPB.
`)
		return
	}

	if len(positional) == 0 {
		fmt.Fprintln(os.Stderr, "Error: image file is required")
		os.Exit(1)
	}

	data, err := os.ReadFile(positional[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot read %s: %v\n", positional[0], err)
		os.Exit(1)
	}

	var format fat.Format
	if formatName != "" {
		format, err = fat.GetFormat(formatName)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	} else {
		format, err = fat.DetectFormat(data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot detect format: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Detected format: %s\n", format.Name)
	}

	expectedSize := int(format.TotalBytes())
	if len(data) < expectedSize {
		fmt.Fprintf(os.Stderr, "Warning: image is %d bytes, expected %d for %s format\n",
			len(data), expectedSize, format.Name)
	}

	// Read root directory
	rootStart := format.RootDirStartSector() * uint32(format.BytesPerSector)

	var volumeLabel string
	type fileEntry struct {
		name  string
		size  uint32
		isDir bool
	}
	var dirs []fileEntry
	var files []fileEntry

	for i := uint16(0); i < format.RootDirEntries; i++ {
		entryOffset := rootStart + uint32(i)*fat.DirectoryEntrySize
		if entryOffset+fat.DirectoryEntrySize > uint32(len(data)) {
			break
		}
		entry := fat.ParseDirectoryEntry(data[entryOffset : entryOffset+fat.DirectoryEntrySize])

		if entry.IsEndOfDir() {
			break
		}
		if entry.IsDeleted() {
			continue
		}
		if entry.IsLFN() {
			continue
		}

		name := entry.Name83()
		if entry.IsVolumeLabel() {
			volumeLabel = name
			continue
		}

		if entry.IsDirectory() {
			dirs = append(dirs, fileEntry{name: name, isDir: true})
		} else {
			files = append(files, fileEntry{name: name, size: entry.FileSize})
		}
	}

	if volumeLabel != "" {
		fmt.Printf("Volume Label: %s\n", volumeLabel)
	}

	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToUpper(dirs[i].name) < strings.ToUpper(dirs[j].name)
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToUpper(files[i].name) < strings.ToUpper(files[j].name)
	})

	for _, d := range dirs {
		fmt.Printf("  <DIR>         %s\n", d.name)
	}
	for _, f := range files {
		fmt.Printf("  %10d    %s\n", f.size, f.name)
	}
}

func cmdInfo(args []string) {
	var (
		formatName string
		showHelp   bool
	)

	var positional []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format", "-f":
			if i+1 < len(args) {
				i++
				formatName = args[i]
			}
		case "--help", "-h":
			showHelp = true
		default:
			if !strings.HasPrefix(args[i], "-") {
				positional = append(positional, args[i])
			}
		}
	}

	if showHelp {
		fmt.Fprintf(os.Stderr, `Usage: floptool info [options] <image>

Display information about a FAT floppy disk image.

Options:
  -f, --format <format>   Floppy format (320k, 360k, 720k, 1.2m, 1.44m, 2.88m)
  -h, --help              Show this help message

If --format is not specified, the format is auto-detected from the image BPB.
`)
		return
	}

	if len(positional) == 0 {
		fmt.Fprintln(os.Stderr, "Error: image file is required")
		os.Exit(1)
	}

	data, err := os.ReadFile(positional[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot read %s: %v\n", positional[0], err)
		os.Exit(1)
	}

	var format fat.Format
	if formatName != "" {
		format, err = fat.GetFormat(formatName)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	} else {
		format, err = fat.DetectFormat(data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot detect format: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Printf("Format:         %s\n", format.Name)
	fmt.Printf("Total Size:     %d bytes (%d KB)\n", format.TotalBytes(), format.TotalBytes()/1024)
	fmt.Printf("Geometry:       C=%d H=%d S=%d\n", format.Cylinders, format.Heads, format.SectorsPerTrack)
	fmt.Printf("Bytes/Sector:   %d\n", format.BytesPerSector)
	fmt.Printf("Sectors/Cluster: %d\n", format.SectorsPerCluster)
	fmt.Printf("Cluster Size:   %d bytes\n", int(format.SectorsPerCluster)*int(format.BytesPerSector))
	fmt.Printf("Reserved:       %d sectors\n", format.ReservedSectors)
	fmt.Printf("FATs:           %d\n", format.NumberFATs)
	fmt.Printf("FAT Type:       %s\n", fatTypeString(format.FATType))
	fmt.Printf("Sectors/FAT:    %d\n", format.SectorsPerFAT)
	fmt.Printf("Root Entries:   %d\n", format.RootDirEntries)
	fmt.Printf("Media Desc:     0x%02X\n", format.MediaDescriptor)
	fmt.Printf("Max Clusters:   %d\n", format.MaxClusters())
	fmt.Printf("Data Sectors:   %d\n", format.DataSectors())
	fmt.Printf("Image Size:     %d bytes\n", len(data))

	// Read BPB from image
	if len(data) >= 62 {
		fmt.Printf("\n--- BPB ---\n")
		fmt.Printf("OEM:           %s\n", string(data[3:11]))
		fmt.Printf("FS Type:       %s\n", string(data[54:62]))
		fmt.Printf("Volume Label:  %s\n", strings.TrimRight(string(data[43:54]), " "))
	}
}

func fatTypeString(t fat.FATType) string {
	switch t {
	case fat.FAT12:
		return "FAT12"
	case fat.FAT16:
		return "FAT16"
	default:
		return "Unknown"
	}
}
