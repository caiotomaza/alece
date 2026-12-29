//go:build ignore

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const appManifestXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity version="1.0.0.0" processorArchitecture="amd64" name="alece.desktop" type="win32"/>
  <description>alece</description>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware>
    </windowsSettings>
  </application>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <!-- Windows 10 e Windows 11 -->
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
</assembly>
`

func main() {
	sizes := []int{256, 64, 48, 32, 16}
	pngs := make([][]byte, len(sizes))
	for i, sz := range sizes {
		img := renderLogo(sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			panic(err)
		}
		pngs[i] = buf.Bytes()
	}

	icoBytes := buildICO(sizes, pngs)

	if err := os.MkdirAll("assets", 0755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join("assets", "alece.ico"), icoBytes, 0644); err != nil {
		panic(err)
	}

	// Save PNG and ICO into both assets/ and docs/assets/ so everything stays in sync.
	if err := os.MkdirAll(filepath.Join("docs", "assets"), 0755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join("docs", "assets", "alece.ico"), icoBytes, 0644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join("docs", "assets", "alece.png"), pngs[0], 0644); err != nil {
		panic(err)
	}

	sysoBytes := buildIconAndManifestSYSO(sizes, pngs, []byte(appManifestXML))
	for _, target := range []string{
		filepath.Join("cmd", "desktop", "rsrc_windows_amd64.syso"),
		filepath.Join("cmd", "server", "rsrc_windows_amd64.syso"),
		filepath.Join("cmd", "installer", "rsrc_windows_amd64.syso"),
	} {
		if err := os.WriteFile(target, sysoBytes, 0644); err != nil {
			panic(err)
		}
	}
	fmt.Println("Generated assets/alece.ico, docs/assets/alece.{ico,png}, and Windows .syso icon+manifest resources from official docs/assets/alece.svg geometry.")
}

// renderLogo renders the exact official docs/assets/alece.svg (viewBox 0 0 64 64):
//
//	<rect width="64" height="64" rx="18" fill="#0E6846"/>
//	<path d="M18 48 29 16h7l11 32h-8l-2-7H27l-2 7h-7zm11-14h6l-3-10-3 10z" fill="#F2FCF6"/>
//	<circle cx="50" cy="15" r="4" fill="#C0E6AD"/>
func renderLogo(size int) *image.NRGBA {
	type pt struct{ x, y float64 }
	outerA := []pt{
		{18, 48}, {29, 16}, {36, 16}, {47, 48},
		{39, 48}, {37, 41}, {27, 41}, {25, 48},
	}
	innerA := []pt{
		{29, 34}, {35, 34}, {32, 24},
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	bg := color.NRGBA{R: 0x0E, G: 0x68, B: 0x46, A: 0xFF}
	letter := color.NRGBA{R: 0xF2, G: 0xFC, B: 0xF6, A: 0xFF}
	dot := color.NRGBA{R: 0xC0, G: 0xE6, B: 0xAD, A: 0xFF}

	scale := 64.0 / float64(size)
	const samples = 4
	invSamples := 1.0 / float64(samples*samples)

	pointInPoly := func(x, y float64, poly []pt) bool {
		inside := false
		j := len(poly) - 1
		for i := 0; i < len(poly); i++ {
			xi, yi := poly[i].x, poly[i].y
			xj, yj := poly[j].x, poly[j].y
			if ((yi > y) != (yj > y)) && (x < (xj-xi)*(y-yi)/(yj-yi)+xi) {
				inside = !inside
			}
			j = i
		}
		return inside
	}

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/float64(samples)) * scale
					y := (float64(py) + (float64(sy)+0.5)/float64(samples)) * scale
					if !inRoundedRect(x, y, 0, 0, 64, 64, 18) {
						continue
					}
					c := bg
					if pointInPoly(x, y, outerA) && !pointInPoly(x, y, innerA) {
						c = letter
					}
					if math.Hypot(x-50, y-15) <= 4.0 {
						c = dot
					}
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
					a += float64(c.A)
				}
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(r * invSamples)),
				G: uint8(math.Round(g * invSamples)),
				B: uint8(math.Round(b * invSamples)),
				A: uint8(math.Round(a * invSamples)),
			})
		}
	}
	return img
}

func inRoundedRect(x, y, rx, ry, w, h, rad float64) bool {
	if x < rx || x > rx+w || y < ry || y > ry+h {
		return false
	}
	cx := math.Max(rx+rad, math.Min(x, rx+w-rad))
	cy := math.Max(ry+rad, math.Min(y, ry+h-rad))
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= rad*rad
}

func distSegment(px, py, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(px-x1, py-y1)
	}
	t := math.Max(0, math.Min(1, ((px-x1)*dx+(py-y1)*dy)/l2))
	return math.Hypot(px-(x1+t*dx), py-(y1+t*dy))
}

func buildICO(sizes []int, pngs [][]byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))          // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))          // type = icon
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes))) // count

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(pngs[i])))
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(pngs[i]))
	}
	for _, p := range pngs {
		buf.Write(p)
	}
	return buf.Bytes()
}

// buildIconAndManifestSYSO builds a COFF x86_64 .rsrc object file containing:
// - RT_ICON (3)
// - RT_GROUP_ICON (14)
// - RT_MANIFEST (24) for Windows Common Controls v6 visual styles & DPI awareness
func buildIconAndManifestSYSO(sizes []int, pngs [][]byte, manifest []byte) []byte {
	// Build GRPICONDIR payload (RT_GROUP_ICON ID=1)
	var grp bytes.Buffer
	_ = binary.Write(&grp, binary.LittleEndian, uint16(0))
	_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
	_ = binary.Write(&grp, binary.LittleEndian, uint16(len(sizes)))
	for i, sz := range sizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		grp.WriteByte(dim)
		grp.WriteByte(dim)
		grp.WriteByte(0)
		grp.WriteByte(0)
		_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
		_ = binary.Write(&grp, binary.LittleEndian, uint16(32))
		_ = binary.Write(&grp, binary.LittleEndian, uint32(len(pngs[i])))
		_ = binary.Write(&grp, binary.LittleEndian, uint16(i+1)) // nID = 1..N
	}
	grpBytes := grp.Bytes()

	type resItem struct {
		typeID uint32
		nameID uint32
		data   []byte
	}
	var items []resItem
	for i, p := range pngs {
		items = append(items, resItem{typeID: 3, nameID: uint32(i + 1), data: p})
	}
	// Emit RT_GROUP_ICON for ID 1 (Windows Explorer/taskbar) and ID 3 (Wails v2 IDI_ICON window titlebar).
	items = append(items, resItem{typeID: 14, nameID: 1, data: grpBytes})
	items = append(items, resItem{typeID: 14, nameID: 3, data: grpBytes})
	items = append(items, resItem{typeID: 24, nameID: 1, data: manifest})

	// Group by typeID (sorted ascending: 3, 14, 24 as required by PE resource directory rules)
	byType := map[uint32][]resItem{}
	var typeIDs []uint32
	for _, it := range items {
		if _, ok := byType[it.typeID]; !ok {
			typeIDs = append(typeIDs, it.typeID)
		}
		byType[it.typeID] = append(byType[it.typeID], it)
	}
	sort.Slice(typeIDs, func(i, j int) bool { return typeIDs[i] < typeIDs[j] })

	var ordered []resItem
	for _, tid := range typeIDs {
		group := byType[tid]
		sort.Slice(group, func(i, j int) bool { return group[i].nameID < group[j].nameID })
		byType[tid] = group
		ordered = append(ordered, group...)
	}

	nTotal := len(ordered)
	rootSize := 16 + len(typeIDs)*8

	nameDirOffs := make(map[uint32]int)
	curOff := rootSize
	for _, tid := range typeIDs {
		nameDirOffs[tid] = curOff
		curOff += 16 + len(byType[tid])*8
	}

	langDirsOff := curOff
	langDirSize := 16 + 1*8
	dataEntriesOff := langDirsOff + nTotal*langDirSize
	rawDataOff := dataEntriesOff + nTotal*16
	if rawDataOff%4 != 0 {
		rawDataOff += 4 - (rawDataOff % 4)
	}

	var rsrc bytes.Buffer
	writeDirHeader := func(numID uint16) {
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // Characteristics
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // TimeDateStamp
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // MajorVersion
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // MinorVersion
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // NumberOfNamedEntries
		_ = binary.Write(&rsrc, binary.LittleEndian, numID)     // NumberOfIdEntries
	}
	writeDirEntry := func(id, off uint32, isDir bool) {
		if isDir {
			off |= 0x80000000
		}
		_ = binary.Write(&rsrc, binary.LittleEndian, id)
		_ = binary.Write(&rsrc, binary.LittleEndian, off)
	}

	// Level 1: Root directory
	writeDirHeader(uint16(len(typeIDs)))
	for _, tid := range typeIDs {
		writeDirEntry(tid, uint32(nameDirOffs[tid]), true)
	}

	// Level 2: Name directories
	itemIdx := 0
	for _, tid := range typeIDs {
		group := byType[tid]
		writeDirHeader(uint16(len(group)))
		for _, it := range group {
			writeDirEntry(it.nameID, uint32(langDirsOff+itemIdx*langDirSize), true)
			itemIdx++
		}
	}

	// Level 3: Lang directories
	for i := 0; i < nTotal; i++ {
		writeDirHeader(1)
		writeDirEntry(0x0409, uint32(dataEntriesOff+i*16), false)
	}

	// Raw payload offsets
	dataOffsets := make([]uint32, nTotal)
	cur := uint32(rawDataOff)
	for i, it := range ordered {
		dataOffsets[i] = cur
		cur += uint32(len(it.data))
		if cur%4 != 0 {
			cur += 4 - (cur % 4)
		}
	}

	// IMAGE_RESOURCE_DATA_ENTRY entries
	relocOffsets := make([]uint32, nTotal)
	for i, it := range ordered {
		relocOffsets[i] = uint32(rsrc.Len())
		_ = binary.Write(&rsrc, binary.LittleEndian, dataOffsets[i])
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(len(it.data)))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // CodePage
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // Reserved
	}

	for rsrc.Len() < rawDataOff {
		rsrc.WriteByte(0)
	}
	for _, it := range ordered {
		rsrc.Write(it.data)
		for rsrc.Len()%4 != 0 {
			rsrc.WriteByte(0)
		}
	}

	rsrcBytes := rsrc.Bytes()

	const (
		coffHdrSize = 20
		secHdrSize  = 40
	)
	ptrToRaw := uint32(coffHdrSize + secHdrSize)
	ptrToReloc := ptrToRaw + uint32(len(rsrcBytes))
	ptrToSym := ptrToReloc + uint32(nTotal*10)

	var coff bytes.Buffer
	// IMAGE_FILE_HEADER
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0x8664)) // AMD64
	_ = binary.Write(&coff, binary.LittleEndian, uint16(1))      // NumberOfSections
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
	_ = binary.Write(&coff, binary.LittleEndian, ptrToSym)
	_ = binary.Write(&coff, binary.LittleEndian, uint32(1))
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))

	// IMAGE_SECTION_HEADER (.rsrc)
	secName := [8]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0}
	coff.Write(secName[:])
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
	_ = binary.Write(&coff, binary.LittleEndian, uint32(len(rsrcBytes)))
	_ = binary.Write(&coff, binary.LittleEndian, ptrToRaw)
	_ = binary.Write(&coff, binary.LittleEndian, ptrToReloc)
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
	_ = binary.Write(&coff, binary.LittleEndian, uint16(nTotal))
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0x40000040))

	coff.Write(rsrcBytes)

	for _, off := range relocOffsets {
		_ = binary.Write(&coff, binary.LittleEndian, off)
		_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
		_ = binary.Write(&coff, binary.LittleEndian, uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}

	coff.Write(secName[:])
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))
	_ = binary.Write(&coff, binary.LittleEndian, int16(1))
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))
	coff.WriteByte(3)
	coff.WriteByte(0)

	_ = binary.Write(&coff, binary.LittleEndian, uint32(4))
	return coff.Bytes()
}
