package fat

import (
	"testing"
)

func TestNameTo83(t *testing.T) {
	tests := []struct {
		input    string
		wantName [8]byte
		wantExt  [3]byte
	}{
		{"README.TXT", [8]byte{'R', 'E', 'A', 'D', 'M', 'E', ' ', ' '}, [3]byte{'T', 'X', 'T'}},
		{"file.txt", [8]byte{'F', 'I', 'L', 'E', ' ', ' ', ' ', ' '}, [3]byte{'T', 'X', 'T'}},
		{"test", [8]byte{'T', 'E', 'S', 'T', ' ', ' ', ' ', ' '}, [3]byte{' ', ' ', ' '}},
		{"longfilename.dat", [8]byte{'L', 'O', 'N', 'G', 'F', 'I', 'L', 'E'}, [3]byte{'D', 'A', 'T'}},
		{"a.b", [8]byte{'A', ' ', ' ', ' ', ' ', ' ', ' ', ' '}, [3]byte{'B', ' ', ' '}},
		{"MY DOCUMENT.DOC", [8]byte{'M', 'Y', 'D', 'O', 'C', 'U', 'M', 'E'}, [3]byte{'D', 'O', 'C'}},
		{"test.file.txt", [8]byte{'T', 'E', 'S', 'T', 'F', 'I', 'L', 'E'}, [3]byte{'T', 'X', 'T'}},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			name, ext := NameTo83(tt.input)
			if name != tt.wantName {
				t.Errorf("NameTo83(%q) name = %v, want %v", tt.input, name, tt.wantName)
			}
			if ext != tt.wantExt {
				t.Errorf("NameTo83(%q) ext = %v, want %v", tt.input, ext, tt.wantExt)
			}
		})
	}
}

func TestFAT12ReadWrite(t *testing.T) {
	fat := NewFATTable(FAT12, 100)

	// Test setting and getting a cluster value
	err := fat.SetCluster(2, 0x123)
	if err != nil {
		t.Fatalf("SetCluster(2, 0x123) error: %v", err)
	}

	val, err := fat.GetCluster(2)
	if err != nil {
		t.Fatalf("GetCluster(2) error: %v", err)
	}
	if val != 0x123 {
		t.Errorf("GetCluster(2) = 0x%x, want 0x123", val)
	}

	// Test odd cluster
	err = fat.SetCluster(3, 0x456)
	if err != nil {
		t.Fatalf("SetCluster(3, 0x456) error: %v", err)
	}

	val, err = fat.GetCluster(3)
	if err != nil {
		t.Fatalf("GetCluster(3) error: %v", err)
	}
	if val != 0x456 {
		t.Errorf("GetCluster(3) = 0x%x, want 0x456", val)
	}

	// Verify first cluster is still correct (test adjacent entry independence)
	val, err = fat.GetCluster(2)
	if err != nil {
		t.Fatalf("GetCluster(2) re-read error: %v", err)
	}
	if val != 0x123 {
		t.Errorf("GetCluster(2) after writing cluster 3 = 0x%x, want 0x123", val)
	}
}

func TestFAT12EdgeValues(t *testing.T) {
	fat := NewFATTable(FAT12, 100)

	tests := []struct {
		cluster uint32
		value   uint32
	}{
		{2, 0x000},  // free
		{3, 0x001},  // next cluster
		{4, 0xFF7},  // bad cluster
		{5, 0xFF8},  // end of chain
		{6, 0xFFF},  // max end of chain
		{7, 0xABC},  // arbitrary value
		{8, 0x123},  // typical cluster chain
		{9, 0xFFF},  // end of chain
		{10, 0x555}, // alternating bits
		{11, 0xAAA}, // alternating bits
	}

	for _, tt := range tests {
		if err := fat.SetCluster(tt.cluster, tt.value); err != nil {
			t.Fatalf("SetCluster(%d, 0x%x) error: %v", tt.cluster, tt.value, err)
		}
	}

	for _, tt := range tests {
		val, err := fat.GetCluster(tt.cluster)
		if err != nil {
			t.Fatalf("GetCluster(%d) error: %v", tt.cluster, err)
		}
		if val != tt.value {
			t.Errorf("GetCluster(%d) = 0x%x, want 0x%x", tt.cluster, val, tt.value)
		}
	}
}

func TestFAT16ReadWrite(t *testing.T) {
	fat := NewFATTable(FAT16, 100)

	// Test setting and getting a cluster value
	err := fat.SetCluster(2, 0x1234)
	if err != nil {
		t.Fatalf("SetCluster(2, 0x1234) error: %v", err)
	}

	val, err := fat.GetCluster(2)
	if err != nil {
		t.Fatalf("GetCluster(2) error: %v", err)
	}
	if val != 0x1234 {
		t.Errorf("GetCluster(2) = 0x%x, want 0x1234", val)
	}

	// Test adjacent cluster independence
	err = fat.SetCluster(3, 0x5678)
	if err != nil {
		t.Fatalf("SetCluster(3, 0x5678) error: %v", err)
	}

	val, _ = fat.GetCluster(2)
	if val != 0x1234 {
		t.Errorf("GetCluster(2) after writing cluster 3 = 0x%x, want 0x1234", val)
	}

	val, _ = fat.GetCluster(3)
	if val != 0x5678 {
		t.Errorf("GetCluster(3) = 0x%x, want 0x5678", val)
	}
}

func TestAllocateChain(t *testing.T) {
	fat := NewFATTable(FAT12, 100)

	// Allocate a chain of 3 clusters
	start := fat.AllocateChain(3)
	if start == 0 {
		t.Fatal("AllocateChain(3) returned 0")
	}

	// Verify chain
	chain := fat.GetChain(start)
	if len(chain) != 3 {
		t.Errorf("chain length = %d, want 3", len(chain))
	}

	// Verify the chain is linked
	for i := 0; i < len(chain)-1; i++ {
		val, _ := fat.GetCluster(chain[i])
		if val != chain[i+1] {
			t.Errorf("cluster %d -> 0x%x, want %d", chain[i], val, chain[i+1])
		}
	}

	// Verify end of chain
	val, _ := fat.GetCluster(chain[len(chain)-1])
	if val != eocMarker12 {
		t.Errorf("last cluster -> 0x%x, want 0x%x", val, eocMarker12)
	}
}

func TestFreeChain(t *testing.T) {
	fat := NewFATTable(FAT12, 100)

	start := fat.AllocateChain(3)
	chain := fat.GetChain(start)

	// Free the chain
	fat.FreeChain(start)

	// Verify all clusters are free
	for _, c := range chain {
		val, _ := fat.GetCluster(c)
		if val != ClusterFree {
			t.Errorf("cluster %d after free = 0x%x, want 0x%x", c, val, ClusterFree)
		}
	}
}

func TestFormatDefinitions(t *testing.T) {
	tests := []struct {
		name    string
		format  Format
		wantSec uint32
	}{
		{"320k", Format320K, 640},
		{"360k", Format360K, 720},
		{"720k", Format720K, 1440},
		{"1.2m", Format12M, 2400},
		{"1.44m", Format144M, 2880},
		{"2.88m", Format288M, 5760},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.format.TotalSectors != uint16(tt.wantSec) {
				t.Errorf("TotalSectors = %d, want %d", tt.format.TotalSectors, tt.wantSec)
			}
			if tt.format.BytesPerSector != 512 {
				t.Errorf("BytesPerSector = %d, want 512", tt.format.BytesPerSector)
			}
			// Verify total bytes
			wantBytes := tt.wantSec * 512
			if tt.format.TotalBytes() != wantBytes {
				t.Errorf("TotalBytes() = %d, want %d", tt.format.TotalBytes(), wantBytes)
			}
		})
	}
}

func TestGetFormat(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"320k", false},
		{"360k", false},
		{"720k", false},
		{"1.2m", false},
		{"1.44m", false},
		{"2.88m", false},
		{"invalid", true},
		{"", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := GetFormat(tt.name)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetFormat(%q) error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}

func TestDirectoryEntry(t *testing.T) {
	name, ext := NameTo83("TEST.TXT")
	entry := MakeFileEntry("TEST.TXT", 5, 1024, 0x4800, 0x2701)

	if entry.Name != name {
		t.Errorf("Name = %v, want %v", entry.Name, name)
	}
	if entry.Extension != ext {
		t.Errorf("Extension = %v, want %v", entry.Extension, ext)
	}
	if entry.Attr != AttrArchive {
		t.Errorf("Attr = 0x%x, want 0x%x", entry.Attr, AttrArchive)
	}
	if entry.FileSize != 1024 {
		t.Errorf("FileSize = %d, want 1024", entry.FileSize)
	}
	if entry.FirstCluster() != 5 {
		t.Errorf("FirstCluster() = %d, want 5", entry.FirstCluster())
	}

	// Test serialization round-trip
	data := entry.Bytes()
	if len(data) != 32 {
		t.Fatalf("Bytes() length = %d, want 32", len(data))
	}

	parsed := ParseDirectoryEntry(data)
	if parsed.Name83() != "TEST.TXT" {
		t.Errorf("ParseDirectoryEntry Name83() = %q, want %q", parsed.Name83(), "TEST.TXT")
	}
	if parsed.FileSize != 1024 {
		t.Errorf("ParseDirectoryEntry FileSize = %d, want 1024", parsed.FileSize)
	}
	if parsed.FirstCluster() != 5 {
		t.Errorf("ParseDirectoryEntry FirstCluster() = %d, want 5", parsed.FirstCluster())
	}
}

func TestVolumeLabelEntry(t *testing.T) {
	entry := MakeVolumeLabel("MYDISK", 0)
	if entry.Attr != AttrVolumeID {
		t.Errorf("Attr = 0x%x, want 0x%x", entry.Attr, AttrVolumeID)
	}
	if entry.Name83() != "MYDISK" {
		t.Errorf("Name83() = %q, want %q", entry.Name83(), "MYDISK")
	}
}

func TestDotEntries(t *testing.T) {
	dot := MakeDotEntry(5)
	if dot.Name83() != "." {
		t.Errorf("dot Name83() = %q, want %q", dot.Name83(), ".")
	}
	if dot.FirstCluster() != 5 {
		t.Errorf("dot FirstCluster() = %d, want 5", dot.FirstCluster())
	}

	dotdot := MakeDotDotEntry(10)
	if dotdot.Name83() != ".." {
		t.Errorf("dotdot Name83() = %q, want %q", dotdot.Name83(), "..")
	}
	if dotdot.FirstCluster() != 10 {
		t.Errorf("dotdot FirstCluster() = %d, want 10", dotdot.FirstCluster())
	}
}

func TestBootSector(t *testing.T) {
	sector := BootSector(Format144M, "TESTDISK")
	if len(sector) != 512 {
		t.Fatalf("BootSector() length = %d, want 512", len(sector))
	}

	// Check boot signature
	if sector[510] != 0x55 || sector[511] != 0xAA {
		t.Errorf("Boot signature = 0x%02X%02X, want 0x55AA", sector[510], sector[511])
	}

	// Check JMP SHORT + NOP
	if sector[0] != 0xEB || sector[1] != 0x3C || sector[2] != 0x90 {
		t.Errorf("JMP+NOP = 0x%02X%02X%02X, want 0xEB3C90", sector[0], sector[1], sector[2])
	}

	// Check OEM
	oem := string(sector[3:11])
	if oem != "MSDOS5.0" {
		t.Errorf("OEM = %q, want %q", oem, "MSDOS5.0")
	}

	// Check volume label
	label := string(sector[43:54])
	if label != "TESTDISK   "[:11] {
		t.Errorf("Volume label = %q, want %q", label, "TESTDISK   ")
	}

	// Check filesystem type
	fstype := string(sector[54:62])
	if fstype != "FAT12   " {
		t.Errorf("FS type = %q, want %q", fstype, "FAT12   ")
	}
}

func TestImageBuilderSmall(t *testing.T) {
	builder := NewImageBuilder(Format144M)
	builder.SetVolumeLabel("TEST")

	err := builder.AddFile("HELLO.TXT", []byte("Hello, World!"))
	if err != nil {
		t.Fatalf("AddFile error: %v", err)
	}

	image, err := builder.Build()
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}

	if len(image) != 1474560 {
		t.Errorf("Image size = %d, want 1474560", len(image))
	}

	// Check boot signature
	if image[510] != 0x55 || image[511] != 0xAA {
		t.Errorf("Boot signature invalid")
	}

	// Check volume label in root directory
	rootStart := Format144M.RootDirStartSector() * uint32(Format144M.BytesPerSector)
	entry := ParseDirectoryEntry(image[rootStart : rootStart+32])
	if entry.Name83() != "TEST" {
		t.Errorf("Volume label = %q, want %q", entry.Name83(), "TEST")
	}
}
