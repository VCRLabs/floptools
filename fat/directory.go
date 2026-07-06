package fat

import (
	"strings"
)

// Directory entry attribute flags (per ECMA-92 / DOS convention).
const (
	AttrReadOnly  byte = 0x01
	AttrHidden    byte = 0x02
	AttrSystem    byte = 0x04
	AttrVolumeID  byte = 0x08
	AttrDirectory byte = 0x10
	AttrArchive   byte = 0x20
	AttrLFN       byte = 0x0F // long filename entry (VFAT)
)

// DirectoryEntrySize is the size of a single directory entry in bytes.
const DirectoryEntrySize = 32

// DirectoryEntry represents a FAT directory entry (8.3 format).
type DirectoryEntry struct {
	Name          [8]byte
	Extension     [3]byte
	Attr          byte
	NTRes         byte
	CrtTimeTenth  byte
	CrtTime       uint16
	CrtDate       uint16
	LastAccessDate uint16
	ClusHi        uint16 // high word of first cluster (FAT32 only, 0 for FAT12/16)
	ModTime       uint16
	ModDate       uint16
	ClusLo        uint16 // low word of first cluster
	FileSize      uint32
}

// Name83 returns the full 8.3 filename as a single string (e.g. "README.TXT").
func (de *DirectoryEntry) Name83() string {
	nameBytes := de.Name[:]
	extBytes := de.Extension[:]

	// Find end of name (first null or space)
	nameEnd := 8
	for i := 0; i < 8; i++ {
		if nameBytes[i] == 0 || nameBytes[i] == ' ' {
			nameEnd = i
			break
		}
	}
	name := string(nameBytes[:nameEnd])

	// Find end of extension (first null or space)
	extEnd := 3
	for i := 0; i < 3; i++ {
		if extBytes[i] == 0 || extBytes[i] == ' ' {
			extEnd = i
			break
		}
	}
	ext := string(extBytes[:extEnd])

	if ext == "" {
		return name
	}
	return name + "." + ext
}

// IsEndOfDir returns true if this entry marks the end of the directory
// (first byte of name is 0x00).
func (de *DirectoryEntry) IsEndOfDir() bool {
	return de.Name[0] == 0x00
}

// IsDeleted returns true if this entry is deleted (first byte of name is 0xE5).
func (de *DirectoryEntry) IsDeleted() bool {
	return de.Name[0] == 0xE5
}

// IsVolumeLabel returns true if this entry is a volume label.
func (de *DirectoryEntry) IsVolumeLabel() bool {
	return de.Attr&AttrVolumeID != 0
}

// IsDirectory returns true if this entry is a subdirectory.
func (de *DirectoryEntry) IsDirectory() bool {
	return de.Attr&AttrDirectory != 0
}

// IsLFN returns true if this is a VFAT long filename entry.
func (de *DirectoryEntry) IsLFN() bool {
	return de.Attr&AttrLFN == AttrLFN
}

// FirstCluster returns the starting cluster number for this entry.
func (de *DirectoryEntry) FirstCluster() uint32 {
	return uint32(de.ClusHi)<<16 | uint32(de.ClusLo)
}

// SetFirstCluster sets the starting cluster number for this entry.
func (de *DirectoryEntry) SetFirstCluster(cluster uint32) {
	de.ClusHi = uint16(cluster >> 16)
	de.ClusLo = uint16(cluster & 0xFFFF)
}

// Bytes serializes the directory entry to a 32-byte slice.
func (de *DirectoryEntry) Bytes() []byte {
	buf := make([]byte, DirectoryEntrySize)
	copy(buf[0:8], de.Name[:])
	copy(buf[8:11], de.Extension[:])
	buf[11] = de.Attr
	buf[12] = de.NTRes
	buf[13] = de.CrtTimeTenth
	buf[14] = byte(de.CrtTime)
	buf[15] = byte(de.CrtTime >> 8)
	buf[16] = byte(de.CrtDate)
	buf[17] = byte(de.CrtDate >> 8)
	buf[18] = byte(de.LastAccessDate)
	buf[19] = byte(de.LastAccessDate >> 8)
	buf[20] = byte(de.ClusHi)
	buf[21] = byte(de.ClusHi >> 8)
	buf[22] = byte(de.ModTime)
	buf[23] = byte(de.ModTime >> 8)
	buf[24] = byte(de.ModDate)
	buf[25] = byte(de.ModDate >> 8)
	buf[26] = byte(de.ClusLo)
	buf[27] = byte(de.ClusLo >> 8)
	buf[28] = byte(de.FileSize)
	buf[29] = byte(de.FileSize >> 8)
	buf[30] = byte(de.FileSize >> 16)
	buf[31] = byte(de.FileSize >> 24)
	return buf
}

// ParseDirectoryEntry parses a 32-byte slice into a DirectoryEntry.
func ParseDirectoryEntry(data []byte) DirectoryEntry {
	if len(data) < DirectoryEntrySize {
		return DirectoryEntry{}
	}
	de := DirectoryEntry{}
	copy(de.Name[:], data[0:8])
	copy(de.Extension[:], data[8:11])
	de.Attr = data[11]
	de.NTRes = data[12]
	de.CrtTimeTenth = data[13]
	de.CrtTime = uint16(data[14]) | uint16(data[15])<<8
	de.CrtDate = uint16(data[16]) | uint16(data[17])<<8
	de.LastAccessDate = uint16(data[18]) | uint16(data[19])<<8
	de.ClusHi = uint16(data[20]) | uint16(data[21])<<8
	de.ModTime = uint16(data[22]) | uint16(data[23])<<8
	de.ModDate = uint16(data[24]) | uint16(data[25])<<8
	de.ClusLo = uint16(data[26]) | uint16(data[27])<<8
	de.FileSize = uint32(data[28]) | uint32(data[29])<<8 | uint32(data[30])<<16 | uint32(data[31])<<24
	return de
}

// NameTo83 converts a filename string to 8.3 format.
// Returns the name (8 bytes) and extension (3 bytes), space-padded.
func NameTo83(filename string) (name [8]byte, ext [3]byte) {
	// Initialize with spaces
	name = [8]byte{' ', ' ', ' ', ' ', ' ', ' ', ' ', ' '}
	ext = [3]byte{' ', ' ', ' '}

	// Split on last dot
	dotIdx := strings.LastIndex(filename, ".")
	var baseName, extension string
	if dotIdx >= 0 {
		baseName = strings.ToUpper(filename[:dotIdx])
		extension = strings.ToUpper(filename[dotIdx+1:])
	} else {
		baseName = strings.ToUpper(filename)
	}

	// Fill name (up to 8 chars, skip spaces and dots)
	nIdx := 0
	for _, r := range baseName {
		if nIdx >= 8 {
			break
		}
		if r == ' ' || r == '.' {
			continue
		}
		if !isValidFATChar(r) {
			continue
		}
		name[nIdx] = byte(r)
		nIdx++
	}

	// Fill extension (up to 3 chars)
	eIdx := 0
	for _, r := range extension {
		if eIdx >= 3 {
			break
		}
		if r == ' ' || r == '.' {
			continue
		}
		if !isValidFATChar(r) {
			continue
		}
		ext[eIdx] = byte(r)
		eIdx++
	}

	return name, ext
}

// isValidFATChar returns true if the character is valid in a FAT filename.
func isValidFATChar(r rune) bool {
	if r >= 'A' && r <= 'Z' {
		return true
	}
	if r >= '0' && r <= '9' {
		return true
	}
	// Valid special characters per FAT spec
	switch r {
	case '!', '#', '$', '%', '&', '\'', '(', ')', '-', '@', '^', '`', '{', '}', '~':
		return true
	}
	return false
}

// MakeVolumeLabel creates a volume label directory entry.
func MakeVolumeLabel(label string, cluster uint32) DirectoryEntry {
	name, ext := NameTo83(label)
	return DirectoryEntry{
		Name:    name,
		Extension: ext,
		Attr:    AttrVolumeID,
		ClusLo:  uint16(cluster & 0xFFFF),
		ClusHi:  uint16(cluster >> 16),
	}
}

// MakeFileEntry creates a directory entry for a file.
func MakeFileEntry(filename string, cluster uint32, size uint32, modTime, modDate uint16) DirectoryEntry {
	name, ext := NameTo83(filename)
	return DirectoryEntry{
		Name:      name,
		Extension: ext,
		Attr:      AttrArchive,
		ModTime:   modTime,
		ModDate:   modDate,
		ClusLo:    uint16(cluster & 0xFFFF),
		ClusHi:    uint16(cluster >> 16),
		FileSize:  size,
	}
}

// MakeDirEntry creates a directory entry for a subdirectory.
func MakeDirEntry(dirname string, cluster uint32, modTime, modDate uint16) DirectoryEntry {
	name, ext := NameTo83(dirname)
	return DirectoryEntry{
		Name:      name,
		Extension: ext,
		Attr:      AttrDirectory,
		ModTime:   modTime,
		ModDate:   modDate,
		ClusLo:    uint16(cluster & 0xFFFF),
		ClusHi:    uint16(cluster >> 16),
	}
}

// MakeDotEntry creates the "." entry for a subdirectory.
func MakeDotEntry(cluster uint32) DirectoryEntry {
	name := [8]byte{'.', ' ', ' ', ' ', ' ', ' ', ' ', ' '}
	ext := [3]byte{' ', ' ', ' '}
	return DirectoryEntry{
		Name:      name,
		Extension: ext,
		Attr:      AttrDirectory,
		ClusLo:    uint16(cluster & 0xFFFF),
		ClusHi:    uint16(cluster >> 16),
	}
}

// MakeDotDotEntry creates the ".." entry for a subdirectory.
func MakeDotDotEntry(parentCluster uint32) DirectoryEntry {
	name := [8]byte{'.', '.', ' ', ' ', ' ', ' ', ' ', ' '}
	ext := [3]byte{' ', ' ', ' '}
	return DirectoryEntry{
		Name:      name,
		Extension: ext,
		Attr:      AttrDirectory,
		ClusLo:    uint16(parentCluster & 0xFFFF),
		ClusHi:    uint16(parentCluster >> 16),
	}
}

// MakeEndOfDir creates an end-of-directory marker entry.
func MakeEndOfDir() DirectoryEntry {
	return DirectoryEntry{} // Name[0] == 0x00
}

// CurrentDOSDateTime returns current time/date in DOS format.
func CurrentDOSDateTime() (time, date uint16) {
	// Use a fixed date for reproducibility: 2024-01-01 12:00:00
	// DOS time: hours<<11 | minutes<<5 | seconds/2
	time = 12<<11 | 0<<5 | 0 // 12:00:00
	// DOS date: (year-1980)<<9 | month<<5 | day
	date = (2024-1980)<<9 | 1<<5 | 1 // 2024-01-01
	return
}
