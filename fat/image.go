package fat

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// FileInfo describes a file to be included in the image.
type FileInfo struct {
	Path    string // path within the image (e.g. "SUBDIR/FILE.TXT")
	Data    []byte
	IsDir   bool
	ModTime uint16
	ModDate uint16
}

// allocatedFile tracks a file's position in the image after cluster allocation.
type allocatedFile struct {
	info    FileInfo
	cluster uint32
}

// ImageBuilder constructs a raw floppy disk image from a set of files.
type ImageBuilder struct {
	format      Format
	volumeLabel string
	files       []FileInfo
}

// NewImageBuilder creates a new builder for the given floppy format.
func NewImageBuilder(format Format) *ImageBuilder {
	return &ImageBuilder{
		format: format,
	}
}

// SetVolumeLabel sets the volume label (max 11 chars, will be uppercased).
func (ib *ImageBuilder) SetVolumeLabel(label string) {
	ib.volumeLabel = strings.ToUpper(label)
}

// AddFile adds a file to the image at the given path.
func (ib *ImageBuilder) AddFile(imagePath string, data []byte) error {
	if len(imagePath) == 0 {
		return errors.New("empty file path")
	}
	imagePath = strings.ReplaceAll(imagePath, "\\", "/")
	imagePath = path.Clean(imagePath)
	if imagePath == "." || imagePath == "/" {
		return errors.New("invalid file path")
	}

	t, d := CurrentDOSDateTime()
	ib.files = append(ib.files, FileInfo{
		Path:    imagePath,
		Data:    data,
		ModTime: t,
		ModDate: d,
	})
	return nil
}

// AddDirectory adds an empty directory to the image.
func (ib *ImageBuilder) AddDirectory(imagePath string) error {
	if len(imagePath) == 0 {
		return errors.New("empty directory path")
	}
	imagePath = strings.ReplaceAll(imagePath, "\\", "/")
	imagePath = path.Clean(imagePath)
	if imagePath == "." || imagePath == "/" {
		return errors.New("invalid directory path")
	}

	t, d := CurrentDOSDateTime()
	ib.files = append(ib.files, FileInfo{
		Path:    imagePath,
		IsDir:   true,
		ModTime: t,
		ModDate: d,
	})
	return nil
}

// dirNode is an internal tree structure for building the directory hierarchy.
type dirNode struct {
	name     string
	children map[string]*dirNode
	fileIdx  int
	isDir    bool
}

// buildTree constructs a directory tree from the file list.
func (ib *ImageBuilder) buildTree() *dirNode {
	root := &dirNode{name: "", children: make(map[string]*dirNode)}

	for i, f := range ib.files {
		parts := strings.Split(f.Path, "/")
		current := root
		for j, part := range parts {
			if j == len(parts)-1 {
				if _, exists := current.children[part]; !exists {
					current.children[part] = &dirNode{
						name:     part,
						children: make(map[string]*dirNode),
						fileIdx:  i,
						isDir:    f.IsDir,
					}
				}
			} else {
				if _, exists := current.children[part]; !exists {
					current.children[part] = &dirNode{
						name:     part,
						children: make(map[string]*dirNode),
						fileIdx:  -1,
						isDir:    true,
					}
				}
				current = current.children[part]
			}
		}
	}
	return root
}

// countDirs counts the total number of directories in the tree (excluding root).
func (ib *ImageBuilder) countDirs(node *dirNode) int {
	count := 0
	for _, child := range node.children {
		if child.isDir {
			count++
			count += ib.countDirs(child)
		}
	}
	return count
}

// Build constructs the raw floppy disk image.
func (ib *ImageBuilder) Build() ([]byte, error) {
	if len(ib.files) == 0 {
		return nil, errors.New("no files to image")
	}

	tree := ib.buildTree()

	var totalDataBytes uint64
	for _, f := range ib.files {
		if !f.IsDir {
			totalDataBytes += uint64(len(f.Data))
		}
	}

	clusterSize := uint64(ib.format.SectorsPerCluster) * uint64(ib.format.BytesPerSector)
	fileClusters := (totalDataBytes + clusterSize - 1) / clusterSize
	dirCount := ib.countDirs(tree)
	dirClusters := uint64(dirCount)

	totalClusters := fileClusters + dirClusters
	maxClusters := ib.format.MaxClusters()
	if totalClusters > uint64(maxClusters) {
		return nil, fmt.Errorf("files require %d clusters but format only supports %d", totalClusters, maxClusters)
	}

	imageSize := uint32(ib.format.TotalSectors) * uint32(ib.format.BytesPerSector)
	image := make([]byte, imageSize)

	volLabel := ib.volumeLabel
	if volLabel == "" {
		volLabel = "NO NAME"
	}
	bootSector := BootSector(ib.format, volLabel)
	copy(image[0:ib.format.BytesPerSector], bootSector)

	fatTable := NewFATTable(ib.format.FATType, maxClusters)
	fatTable.SetMediaDescriptor(ib.format.MediaDescriptor)

	var allocated []allocatedFile
	nextFreeCluster := uint32(2)

	for _, f := range ib.files {
		if f.IsDir {
			cluster := nextFreeCluster
			nextFreeCluster++
			fatTable.SetCluster(cluster, eocMarkerForType(ib.format.FATType))
			allocated = append(allocated, allocatedFile{info: f, cluster: cluster})
		} else {
			dataSize := uint64(len(f.Data))
			clustersNeeded := (dataSize + clusterSize - 1) / clusterSize
			if clustersNeeded == 0 {
				clustersNeeded = 1
			}

			chain := make([]uint32, clustersNeeded)
			for i := uint64(0); i < clustersNeeded; i++ {
				chain[i] = nextFreeCluster
				nextFreeCluster++
			}

			for i := 0; i < len(chain)-1; i++ {
				fatTable.SetCluster(chain[i], chain[i+1])
			}
			fatTable.SetCluster(chain[len(chain)-1], eocMarkerForType(ib.format.FATType))

			allocated = append(allocated, allocatedFile{info: f, cluster: chain[0]})
		}
	}

	// Write file data to image
	for _, a := range allocated {
		if a.info.IsDir {
			continue
		}
		chain := fatTable.GetChain(a.cluster)
		fileData := a.info.Data

		for i, c := range chain {
			sectorOffset := ib.format.ClusterToSector(c) * uint32(ib.format.BytesPerSector)
			dataOffset := i * int(clusterSize)
			dataEnd := dataOffset + int(clusterSize)
			if dataEnd > len(fileData) {
				dataEnd = len(fileData)
			}
			if dataOffset < len(fileData) {
				copy(image[sectorOffset:sectorOffset+uint32(dataEnd-dataOffset)], fileData[dataOffset:dataEnd])
			}
		}
	}

	// Write root directory
	rootDirStart := ib.format.RootDirStartSector() * uint32(ib.format.BytesPerSector)
	rootDirEnd := rootDirStart + uint32(ib.format.RootDirEntries)*DirectoryEntrySize

	volEntry := MakeVolumeLabel(volLabel, 0)
	copy(image[rootDirStart:], volEntry.Bytes())
	offset := uint32(DirectoryEntrySize)

	rootOffset := rootDirStart + offset
	for _, child := range tree.children {
		if rootOffset+DirectoryEntrySize > rootDirEnd {
			return nil, errors.New("root directory full")
		}

		childPath := child.name
		var alloc *allocatedFile
		for i := range allocated {
			if allocated[i].info.Path == childPath {
				alloc = &allocated[i]
				break
			}
		}

		if alloc == nil {
			continue
		}

		var entry DirectoryEntry
		if child.isDir {
			entry = MakeDirEntry(child.name, alloc.cluster, alloc.info.ModTime, alloc.info.ModDate)
		} else {
			entry = MakeFileEntry(child.name, alloc.cluster, uint32(len(alloc.info.Data)), alloc.info.ModTime, alloc.info.ModDate)
		}

		copy(image[rootOffset:], entry.Bytes())
		rootOffset += DirectoryEntrySize
		offset += DirectoryEntrySize
	}

	if rootOffset+DirectoryEntrySize <= rootDirEnd {
		eod := MakeEndOfDir()
		copy(image[rootOffset:], eod.Bytes())
	}

	// Write subdirectory contents
	for _, a := range allocated {
		if !a.info.IsDir {
			continue
		}
		ib.writeSubdirContent(image, fatTable, tree, a, allocated)
	}

	// Write FAT copies
	fatData := fatTable.Bytes()
	fatStart := uint32(ib.format.ReservedSectors) * uint32(ib.format.BytesPerSector)
	for i := byte(0); i < ib.format.NumberFATs; i++ {
		fatOffset := fatStart + uint32(i)*uint32(ib.format.SectorsPerFAT)*uint32(ib.format.BytesPerSector)
		copy(image[fatOffset:fatOffset+uint32(len(fatData))], fatData)
	}

	return image, nil
}

// writeSubdirContent writes the . and .. entries plus children for a subdirectory.
func (ib *ImageBuilder) writeSubdirContent(image []byte, fatTable *FATTable, tree *dirNode, a allocatedFile, allAllocated []allocatedFile) {
	chain := fatTable.GetChain(a.cluster)
	if len(chain) == 0 {
		return
	}

	parts := strings.Split(a.info.Path, "/")
	node := tree
	for _, part := range parts {
		if child, ok := node.children[part]; ok {
			node = child
		} else {
			return
		}
	}

	sectorSize := uint32(ib.format.BytesPerSector)
	dirOffset := ib.format.ClusterToSector(chain[0]) * sectorSize

	dotEntry := MakeDotEntry(chain[0])
	copy(image[dirOffset:], dotEntry.Bytes())
	entriesOffset := uint32(DirectoryEntrySize)

	parentCluster := uint32(0)
	parentPath := path.Dir(a.info.Path)
	if parentPath != "." && parentPath != "" {
		for _, alloc := range allAllocated {
			if alloc.info.Path == parentPath && alloc.info.IsDir {
				parentCluster = alloc.cluster
				break
			}
		}
	}
	dotDotEntry := MakeDotDotEntry(parentCluster)
	copy(image[dirOffset+entriesOffset:], dotDotEntry.Bytes())
	entriesOffset += DirectoryEntrySize

	for _, child := range node.children {
		childPath := child.name
		if a.info.Path != "" {
			childPath = a.info.Path + "/" + child.name
		}

		var childAlloc *allocatedFile
		for i := range allAllocated {
			if allAllocated[i].info.Path == childPath {
				childAlloc = &allAllocated[i]
				break
			}
		}

		if childAlloc == nil {
			continue
		}

		if dirOffset+entriesOffset+DirectoryEntrySize > ib.format.ClusterToSector(chain[0]+1)*sectorSize {
			break
		}

		var entry DirectoryEntry
		if child.isDir {
			entry = MakeDirEntry(child.name, childAlloc.cluster, childAlloc.info.ModTime, childAlloc.info.ModDate)
		} else {
			entry = MakeFileEntry(child.name, childAlloc.cluster, uint32(len(childAlloc.info.Data)), childAlloc.info.ModTime, childAlloc.info.ModDate)
		}

		copy(image[dirOffset+entriesOffset:], entry.Bytes())
		entriesOffset += DirectoryEntrySize
	}

	eod := MakeEndOfDir()
	copy(image[dirOffset+entriesOffset:], eod.Bytes())
}

// eocMarkerForType returns the end-of-chain marker for the given FAT type.
func eocMarkerForType(fatType FATType) uint32 {
	if fatType == FAT12 {
		return eocMarker12
	}
	return eocMarker16
}
