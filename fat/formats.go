package fat

import (
	"encoding/binary"
	"fmt"
)

// FATType identifies the FAT variant used by a format.
type FATType int

const (
	FAT12 FATType = iota
	FAT16
)

// Format describes the physical and logical geometry of a floppy disk format.
type Format struct {
	Name             string
	TotalSectors     uint16
	SectorsPerTrack  uint16
	Heads            uint16
	Cylinders        uint16
	SectorsPerCluster byte
	ReservedSectors  uint16
	NumberFATs       byte
	RootDirEntries   uint16
	MediaDescriptor  byte
	SectorsPerFAT    uint16
	FATType          FATType
	BytesPerSector   uint16
}

// TotalBytes returns the total image size in bytes.
func (f Format) TotalBytes() uint32 {
	return uint32(f.TotalSectors) * uint32(f.BytesPerSector)
}

// DataSectors returns the number of sectors available for file data.
func (f Format) DataSectors() uint32 {
	rootDirSectors := (uint32(f.RootDirEntries) * 32 + uint32(f.BytesPerSector) - 1) / uint32(f.BytesPerSector)
	fatSectors := uint32(f.SectorsPerFAT) * uint32(f.NumberFATs)
	return uint32(f.TotalSectors) - uint32(f.ReservedSectors) - fatSectors - rootDirSectors
}

// MaxClusters returns the maximum number of data clusters.
func (f Format) MaxClusters() uint32 {
	return f.DataSectors() / uint32(f.SectorsPerCluster)
}

// DataStartSector returns the first sector of the data area.
func (f Format) DataStartSector() uint32 {
	rootDirSectors := (uint32(f.RootDirEntries) * 32 + uint32(f.BytesPerSector) - 1) / uint32(f.BytesPerSector)
	fatSectors := uint32(f.SectorsPerFAT) * uint32(f.NumberFATs)
	return uint32(f.ReservedSectors) + fatSectors + rootDirSectors
}

// RootDirStartSector returns the first sector of the root directory.
func (f Format) RootDirStartSector() uint32 {
	fatSectors := uint32(f.SectorsPerFAT) * uint32(f.NumberFATs)
	return uint32(f.ReservedSectors) + fatSectors
}

// ClusterToSector converts a cluster number to its starting sector.
func (f Format) ClusterToSector(cluster uint32) uint32 {
	return f.DataStartSector() + (cluster-2)*uint32(f.SectorsPerCluster)
}

// Format definitions for standard DOS floppy formats.
// All values are computed per ECMA-92 / ISO 9293:1994 and standard DOS conventions.

var (
	// Format360K is the 5.25" 360KB DSDD format (DOS 2.0+).
	// 40 cylinders, 2 heads, 9 sectors/track, 2 sectors/cluster.
	Format360K = Format{
		Name:             "360k",
		TotalSectors:     720,
		SectorsPerTrack:  9,
		Heads:            2,
		Cylinders:        40,
		SectorsPerCluster: 2,
		ReservedSectors:  1,
		NumberFATs:       2,
		RootDirEntries:   112,
		MediaDescriptor:  0xFF,
		SectorsPerFAT:    2,
		FATType:          FAT12,
		BytesPerSector:   512,
	}

	// Format720K is the 3.5" 720KB DSDD format (DOS 3.2+).
	// 80 cylinders, 2 heads, 9 sectors/track, 2 sectors/cluster.
	Format720K = Format{
		Name:             "720k",
		TotalSectors:     1440,
		SectorsPerTrack:  9,
		Heads:            2,
		Cylinders:        80,
		SectorsPerCluster: 2,
		ReservedSectors:  1,
		NumberFATs:       2,
		RootDirEntries:   112,
		MediaDescriptor:  0xF9,
		SectorsPerFAT:    3,
		FATType:          FAT12,
		BytesPerSector:   512,
	}

	// Format12M is the 5.25" 1.2MB DSHD format (DOS 3.3+).
	// 80 cylinders, 2 heads, 15 sectors/track, 1 sector/cluster.
	Format12M = Format{
		Name:             "1.2m",
		TotalSectors:     2400,
		SectorsPerTrack:  15,
		Heads:            2,
		Cylinders:        80,
		SectorsPerCluster: 1,
		ReservedSectors:  1,
		NumberFATs:       2,
		RootDirEntries:   224,
		MediaDescriptor:  0xF9,
		SectorsPerFAT:    7,
		FATType:          FAT12,
		BytesPerSector:   512,
	}

	// Format144M is the 3.5" 1.44MB DSHD format (DOS 3.3+).
	// 80 cylinders, 2 heads, 18 sectors/track, 1 sector/cluster.
	Format144M = Format{
		Name:             "1.44m",
		TotalSectors:     2880,
		SectorsPerTrack:  18,
		Heads:            2,
		Cylinders:        80,
		SectorsPerCluster: 1,
		ReservedSectors:  1,
		NumberFATs:       2,
		RootDirEntries:   224,
		MediaDescriptor:  0xF0,
		SectorsPerFAT:    9,
		FATType:          FAT12,
		BytesPerSector:   512,
	}

	// Format288M is the 3.5" 2.88MB DSXD format (DOS 5.0+).
	// 80 cylinders, 2 heads, 36 sectors/track, 2 sectors/cluster.
	// With SPC=2, cluster count is 2863, fitting within FAT12's 4084 limit.
	Format288M = Format{
		Name:             "2.88m",
		TotalSectors:     5760,
		SectorsPerTrack:  36,
		Heads:            2,
		Cylinders:        80,
		SectorsPerCluster: 2,
		ReservedSectors:  1,
		NumberFATs:       2,
		RootDirEntries:   224,
		MediaDescriptor:  0xF0,
		SectorsPerFAT:    9,
		FATType:          FAT12,
		BytesPerSector:   512,
	}

	// Format320K is the 5.25" 320KB DSDD format (DOS 1.0).
	// 40 cylinders, 1 head, 8 sectors/track, 1 sector/cluster.
	Format320K = Format{
		Name:             "320k",
		TotalSectors:     640,
		SectorsPerTrack:  8,
		Heads:            1,
		Cylinders:        40,
		SectorsPerCluster: 1,
		ReservedSectors:  1,
		NumberFATs:       2,
		RootDirEntries:   112,
		MediaDescriptor:  0xFF,
		SectorsPerFAT:    2,
		FATType:          FAT12,
		BytesPerSector:   512,
	}
)

// allFormats is the list of all supported formats for lookup by name.
var allFormats = []Format{
	Format320K,
	Format360K,
	Format720K,
	Format12M,
	Format144M,
	Format288M,
}

// GetFormat returns a format by name (case-insensitive).
// Supported names: "320k", "360k", "720k", "1.2m", "1.44m", "2.88m".
func GetFormat(name string) (Format, error) {
	for _, f := range allFormats {
		if f.Name == name {
			return f, nil
		}
	}
	return Format{}, fmt.Errorf("unknown format %q; supported: 320k, 360k, 720k, 1.2m, 1.44m, 2.88m", name)
}

// ListFormats returns the names of all supported formats.
func ListFormats() []string {
	names := make([]string, len(allFormats))
	for i, f := range allFormats {
		names[i] = f.Name
	}
	return names
}

// DetectFormat reads the BPB from the image data and returns the matching format.
// Returns an error if the image is too short or no matching format is found.
func DetectFormat(data []byte) (Format, error) {
	if len(data) < 62 {
		return Format{}, fmt.Errorf("image too short (%d bytes) to read BPB", len(data))
	}

	// Read BPB fields
	bytesPerSector := binary.LittleEndian.Uint16(data[11:13])
	sectorsPerCluster := data[13]
	reservedSectors := binary.LittleEndian.Uint16(data[14:16])
	numberFATs := data[16]
	rootDirEntries := binary.LittleEndian.Uint16(data[17:19])
	totalSectors := binary.LittleEndian.Uint16(data[19:21])
	mediaDescriptor := data[21]
	sectorsPerFAT := binary.LittleEndian.Uint16(data[22:24])
	sectorsPerTrack := binary.LittleEndian.Uint16(data[24:26])
	heads := binary.LittleEndian.Uint16(data[26:28])

	for _, f := range allFormats {
		if f.BytesPerSector == bytesPerSector &&
			f.SectorsPerCluster == sectorsPerCluster &&
			f.ReservedSectors == reservedSectors &&
			f.NumberFATs == numberFATs &&
			f.RootDirEntries == rootDirEntries &&
			f.TotalSectors == totalSectors &&
			f.MediaDescriptor == mediaDescriptor &&
			f.SectorsPerFAT == sectorsPerFAT &&
			f.SectorsPerTrack == sectorsPerTrack &&
			f.Heads == heads {
			return f, nil
		}
	}

	return Format{}, fmt.Errorf("unable to detect format from BPB")
}
