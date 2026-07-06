package fat

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// FAT cluster sentinel values.
const (
	ClusterFree     uint32 = 0x000
	ClusterReserved uint32 = 0xFF0 // FAT12: 0xFF0-0xFF6 reserved
	ClusterBad      uint32 = 0xFF7
	ClusterEnd      uint32 = 0xFF8 // FAT12: 0xFF8-0xFFF end-of-chain
)

// End-of-chain markers for FAT12 and FAT16.
var (
	eocMarker12 uint32 = 0xFF8
	eocMarker16 uint32 = 0xFFF8
	maxCluster12 uint32 = 0xFF7
	maxCluster16 uint32 = 0xFFF7
)

// FATTable manages a FAT12 or FAT16 allocation table.
type FATTable struct {
	FATType   FATType
	fatData   []byte
	entries   uint32
	nextFree  uint32
}

// NewFATTable creates a new FAT table of the given type with the specified
// number of data clusters. The table is initialized with all clusters free.
func NewFATTable(fatType FATType, dataClusters uint32) *FATTable {
	// Number of entries = data clusters + 2 (reserved entries 0 and 1)
	totalEntries := dataClusters + 2
	var fatBytes int
	if fatType == FAT12 {
		fatBytes = (int(totalEntries)*3 + 1) / 2
	} else {
		fatBytes = int(totalEntries) * 2
	}

	// Pad to sector boundary (typically 512 bytes)
	if fatBytes%512 != 0 {
		fatBytes = (fatBytes/512 + 1) * 512
	}

	data := make([]byte, fatBytes)

	// Initialize entry 0 (media descriptor) and entry 1 (reserved 0xFFF/0xFFFF).
	// FAT12 byte layout for entries 0,1: byte0=entry0_low, byte1=entry0_high|entry1_low, byte2=entry1_high
	// FAT16: byte0-1=entry0, byte2-3=entry1
	if fatType == FAT12 {
		data[0] = 0xFF // will be overwritten by SetMediaDescriptor
		data[1] = 0xFF // entry 0 high nibble (0x0F) | entry 1 low nibble (0x0F)
		data[2] = 0xFF // entry 1 high byte (0x0F)
	} else {
		data[0] = 0x00 // will be overwritten by SetMediaDescriptor
		data[1] = 0xFF // entry 0 high byte
		data[2] = 0xFF // entry 1 low byte
		data[3] = 0xFF // entry 1 high byte
	}

	return &FATTable{
		FATType:  fatType,
		fatData:  data,
		entries:  dataClusters,
		nextFree: 2, // clusters start at 2
	}
}

// SetMediaDescriptor sets the media descriptor byte in FAT entry 0.
func (ft *FATTable) SetMediaDescriptor(media byte) {
	ft.fatData[0] = media
}

// get12 reads a FAT12 entry.
func (ft *FATTable) get12(index uint32) uint32 {
	offset := (index * 3) / 2
	if index&1 == 0 {
		return uint32(ft.fatData[offset]) | (uint32(ft.fatData[offset+1]&0x0F) << 8)
	}
	return (uint32(ft.fatData[offset]) >> 4) | (uint32(ft.fatData[offset+1]) << 4)
}

// set12 writes a FAT12 entry.
func (ft *FATTable) set12(index, value uint32) {
	offset := (index * 3) / 2
	if index&1 == 0 {
		ft.fatData[offset] = byte(value & 0xFF)
		ft.fatData[offset+1] = (ft.fatData[offset+1] & 0xF0) | byte((value>>8)&0x0F)
	} else {
		ft.fatData[offset] = (ft.fatData[offset] & 0x0F) | byte((value&0x0F)<<4)
		ft.fatData[offset+1] = byte((value >> 4) & 0xFF)
	}
}

// get16 reads a FAT16 entry.
func (ft *FATTable) get16(index uint32) uint32 {
	offset := index * 2
	return uint32(ft.fatData[offset]) | (uint32(ft.fatData[offset+1]) << 8)
}

// set16 writes a FAT16 entry.
func (ft *FATTable) set16(index, value uint32) {
	offset := index * 2
	ft.fatData[offset] = byte(value & 0xFF)
	ft.fatData[offset+1] = byte((value >> 8) & 0xFF)
}

// GetCluster returns the value of the FAT entry for the given cluster.
// Cluster numbers start at 2. FAT entry 0 is the media descriptor,
// entry 1 is reserved, entry 2 corresponds to cluster 2, etc.
func (ft *FATTable) GetCluster(cluster uint32) (uint32, error) {
	if cluster < 2 {
		return 0, fmt.Errorf("invalid cluster %d: must be >= 2", cluster)
	}
	idx := cluster
	if idx >= ft.entries+2 {
		return 0, fmt.Errorf("cluster %d out of range", cluster)
	}
	if ft.FATType == FAT12 {
		return ft.get12(idx), nil
	}
	return ft.get16(idx), nil
}

// SetCluster writes a value to the FAT entry for the given cluster.
func (ft *FATTable) SetCluster(cluster, value uint32) error {
	if cluster < 2 {
		return fmt.Errorf("invalid cluster %d: must be >= 2", cluster)
	}
	idx := cluster
	if idx >= ft.entries+2 {
		return fmt.Errorf("cluster %d out of range", cluster)
	}
	if ft.FATType == FAT12 {
		ft.set12(idx, value)
	} else {
		ft.set16(idx, value)
	}
	return nil
}

// AllocateChain allocates a contiguous chain of clusters and returns the
// starting cluster number. Returns 0 if no space.
func (ft *FATTable) AllocateChain(length uint32) uint32 {
	if length == 0 {
		return 0
	}

	var eoc uint32
	if ft.FATType == FAT12 {
		eoc = eocMarker12
	} else {
		eoc = eocMarker16
	}

	// Scan for free clusters
	start := ft.nextFree
	var chain []uint32
	for uint32(len(chain)) < length {
		c := start
		for {
			if c >= ft.entries+2 {
				// Wrap around
				c = 2
			}
			val, _ := ft.GetCluster(c)
			if val == ClusterFree {
				chain = append(chain, c)
				if uint32(len(chain)) >= length {
					break
				}
			}
			c++
			if c == start {
				// Wrapped all the way around
				return 0
			}
		}
		start = c + 1
	}

	// Link the chain
	for i := 0; i < len(chain)-1; i++ {
		ft.SetCluster(chain[i], chain[i+1])
	}
	ft.SetCluster(chain[len(chain)-1], eoc)

	ft.nextFree = chain[len(chain)-1] + 1
	if ft.nextFree >= ft.entries+2 {
		ft.nextFree = 2
	}

	return chain[0]
}

// FreeChain frees all clusters in the chain starting at the given cluster.
func (ft *FATTable) FreeChain(startCluster uint32) {
	c := startCluster
	for c >= 2 {
		next, _ := ft.GetCluster(c)
		ft.SetCluster(c, ClusterFree)
		if ft.FATType == FAT12 && next >= ClusterEnd && next <= 0xFFF {
			break
		}
		if ft.FATType == FAT16 && next >= eocMarker16 {
			break
		}
		if next == ClusterBad || next < 2 {
			break
		}
		c = next
	}
}

// GetChainLength returns the number of clusters in the chain starting at startCluster.
func (ft *FATTable) GetChainLength(startCluster uint32) uint32 {
	var length uint32
	c := startCluster
	for c >= 2 {
		length++
		next, _ := ft.GetCluster(c)
		if ft.FATType == FAT12 && next >= ClusterEnd && next <= 0xFFF {
			break
		}
		if ft.FATType == FAT16 && next >= eocMarker16 {
			break
		}
		if next == ClusterBad || next < 2 || length > ft.entries+10 {
			break
		}
		c = next
	}
	return length
}

// GetChain returns all cluster numbers in the chain starting at startCluster.
func (ft *FATTable) GetChain(startCluster uint32) []uint32 {
	var chain []uint32
	c := startCluster
	for c >= 2 {
		chain = append(chain, c)
		next, _ := ft.GetCluster(c)
		if ft.FATType == FAT12 && next >= ClusterEnd && next <= 0xFFF {
			break
		}
		if ft.FATType == FAT16 && next >= eocMarker16 {
			break
		}
		if next == ClusterBad || next < 2 || len(chain) > int(ft.entries)+10 {
			break
		}
		c = next
	}
	return chain
}

// Bytes returns the raw FAT data, ready to be written to the image.
func (ft *FATTable) Bytes() []byte {
	return ft.fatData
}

// ReadFAT creates a FATTable from raw bytes.
func ReadFAT(data []byte, fatType FATType, dataClusters uint32) (*FATTable, error) {
	if len(data) < 3 {
		return nil, errors.New("FAT data too short")
	}
	ft := &FATTable{
		FATType: fatType,
		fatData: make([]byte, len(data)),
		entries: dataClusters,
	}
	copy(ft.fatData, data)
	return ft, nil
}

// BPB writes the BIOS Parameter Block fields into the provided byte slice
// at the standard offsets. The slice must be at least 62 bytes.
func WriteBPB(buf []byte, f Format) {
	if len(buf) < 62 {
		panic("BPB buffer too small")
	}

	// OEM identifier (8 bytes at offset 3)
	copy(buf[3:11], []byte("MSDOS5.0"))

	// BPB fields (offset 11)
	binary.LittleEndian.PutUint16(buf[11:13], f.BytesPerSector)
	buf[13] = f.SectorsPerCluster
	binary.LittleEndian.PutUint16(buf[14:16], f.ReservedSectors)
	buf[16] = f.NumberFATs
	binary.LittleEndian.PutUint16(buf[17:19], f.RootDirEntries)
	binary.LittleEndian.PutUint16(buf[19:21], f.TotalSectors)
	buf[21] = f.MediaDescriptor
	binary.LittleEndian.PutUint16(buf[22:24], f.SectorsPerFAT)
	binary.LittleEndian.PutUint16(buf[24:26], f.SectorsPerTrack)
	binary.LittleEndian.PutUint16(buf[26:28], f.Heads)
	binary.LittleEndian.PutUint32(buf[28:32], 0) // hidden sectors
	binary.LittleEndian.PutUint32(buf[32:36], 0) // total sectors 32 (use 16-bit field)

	// Extended BPB (DOS 3.4+)
	buf[36] = 0x00 // drive number (0x00 for floppy A:)
	buf[37] = 0x00 // reserved
	buf[38] = 0x29 // boot signature (extended boot record)

	// Volume serial number (4 bytes at offset 39) - use a fixed value
	binary.LittleEndian.PutUint32(buf[39:43], 0x12345678)

	// Volume label (11 bytes at offset 43)
	copy(buf[43:54], []byte("NO NAME    "))

	// Filesystem type (8 bytes at offset 54)
	if f.FATType == FAT12 {
		copy(buf[54:62], []byte("FAT12   "))
	} else {
		copy(buf[54:62], []byte("FAT16   "))
	}
}

// SetVolumeLabelInBPB sets the volume label in the BPB extended boot record.
func SetVolumeLabelInBPB(buf []byte, label string) {
	if len(buf) < 54 {
		return
	}
	// Pad or truncate to 11 bytes
	padded := make([]byte, 11)
	copy(padded, []byte("           "))
	copy(padded, []byte(label))
	copy(buf[43:54], padded)
}

// BootSector generates a complete boot sector for the given format.
// It includes a valid BPB, minimal boot code, and the 0x55AA signature.
func BootSector(f Format, volumeLabel string) []byte {
	sector := make([]byte, f.BytesPerSector)

	// JMP SHORT + NOP (jump over BPB to boot code at offset 0x3E)
	sector[0] = 0xEB // JMP SHORT
	sector[1] = 0x3C // offset = 60 (jump to offset 62 = 0x3E)
	sector[2] = 0x90 // NOP

	// Write BPB
	WriteBPB(sector, f)

	// Set volume label in BPB
	if volumeLabel != "" {
		SetVolumeLabelInBPB(sector, volumeLabel)
	} else {
		SetVolumeLabelInBPB(sector, "NO NAME")
	}

	// Minimal boot code at offset 0x3E (62)
	// Just INT 18h (ROM basic / next boot device) + HLT
	// This makes the sector valid but non-bootable.
	sector[0x3E] = 0xCD // INT
	sector[0x3F] = 0x18 // 18h
	sector[0x40] = 0xF4 // HLT

	// Boot signature
	sector[f.BytesPerSector-2] = 0x55
	sector[f.BytesPerSector-1] = 0xAA

	return sector
}
