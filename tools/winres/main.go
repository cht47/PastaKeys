// winres erzeugt die Windows-Ressourcen für pastakeys.exe als .syso-Datei, die
// "go build" automatisch dazulinkt (nur für GOOS=windows, siehe Dateiname):
// Programmsymbol, Manifest (moderne Bedienelemente, scharf bei jeder Skalierung)
// und Versionsangaben (Name im Task-Manager und in Benachrichtigungen).
// Außerdem das Symbol als .ico für den Installer. Nur Standardbibliothek.
//
//	go run ./tools/winres -version 1.2.0 -o rsrc_windows_amd64.syso -ico dist/pastakeys.ico
//
// Das Symbol kommt von "go run . icon" (icons.go), Autor und Copyright aus den
// Konstanten in main.go – es gibt sie also nur an einer Stelle.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"pastakeys/internal/svgraster"
)

func main() {
	version := flag.String("version", "", "Versionsnummer, z.B. 1.2.0")
	out := flag.String("o", "rsrc_windows_amd64.syso", "Ausgabe (.syso)")
	ico := flag.String("ico", "", "zusätzlich das Symbol als .ico schreiben")
	arch := flag.String("arch", "amd64", "Zielarchitektur: amd64, arm64 oder 386")
	dir := flag.String("dir", ".", "Quellordner von PastaKeys")
	flag.Parse()
	if err := run(*version, *out, *ico, *arch, *dir); err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
}

func run(version, out, icoPath, arch, dir string) error {
	if version == "" {
		return fmt.Errorf("-version fehlt")
	}
	info, err := appInfo(filepath.Join(dir, "main.go"))
	if err != nil {
		return err
	}
	svg, err := appIconSVG(dir)
	if err != nil {
		return err
	}
	var pngs [][]byte
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 256}
	for _, s := range sizes {
		img, err := svgraster.Render(svg, s)
		if err != nil {
			return fmt.Errorf("Symbol %d: %w", s, err)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return err
		}
		pngs = append(pngs, b.Bytes())
	}

	var res []resource
	for i, p := range pngs {
		res = append(res, resource{typ: rtIcon, id: uint16(i + 1), data: p})
	}
	res = append(res,
		resource{typ: rtGroupIcon, id: 1, data: iconDir(sizes, pngs, true)},
		resource{typ: rtVersion, id: 1, data: versionInfo(version, info)},
		resource{typ: rtManifest, id: 1, data: []byte(manifest(version))},
	)
	obj, err := coff(arch, res)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, obj, 0644); err != nil {
		return err
	}
	if icoPath != "" {
		if err := os.WriteFile(icoPath, iconDir(sizes, pngs, false), 0644); err != nil {
			return err
		}
	}
	return nil
}

// appInfo liest die String-Konstanten app* aus main.go.
func appInfo(path string) (map[string]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i < len(vs.Values) {
					if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						m[n.Name], _ = strconv.Unquote(lit.Value)
					}
				}
			}
		}
	}
	for _, k := range []string{"appAuthor", "appCopyright", "appComment"} {
		if m[k] == "" {
			return nil, fmt.Errorf("%s: Konstante %s fehlt", path, k)
		}
	}
	return m, nil
}

// appIconSVG holt das App-Symbol über "go run . icon" – für das Betriebssystem,
// auf dem gebaut wird (GOOS/GOARCH aus der Umgebung gelten hier nicht).
func appIconSVG(dir string) ([]byte, error) {
	cmd := exec.Command("go", "run", ".", "icon")
	cmd.Dir = dir
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GOOS=") && !strings.HasPrefix(e, "GOARCH=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Stderr = os.Stderr
	svg, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go run . icon: %w", err)
	}
	return svg, nil
}

// ---------------------------------------------------------------------------
// Ressourcen
// ---------------------------------------------------------------------------

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
	langGerman  = 0x0407
)

type resource struct {
	typ, id uint16
	data    []byte
}

// iconDir baut den Kopf einer .ico-Datei (file=true: mit Daten) bzw. einer
// RT_GROUP_ICON-Ressource (Verweise auf die RT_ICON-Nummern 1…n).
func iconDir(sizes []int, pngs [][]byte, group bool) []byte {
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	w(uint16(0))
	w(uint16(1))
	w(uint16(len(pngs)))
	offset := 6 + 16*len(pngs)
	for i, p := range pngs {
		dim := uint8(sizes[i]) // 256 -> 0
		w(dim)
		w(dim)
		w(uint8(0))   // Farben
		w(uint8(0))   // reserviert
		w(uint16(1))  // Ebenen
		w(uint16(32)) // Bit je Pixel
		w(uint32(len(p)))
		if group {
			w(uint16(i + 1))
		} else {
			w(uint32(offset))
			offset += len(p)
		}
	}
	if !group {
		for _, p := range pngs {
			b.Write(p)
		}
	}
	return b.Bytes()
}

func manifest(version string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="PastaKeys" version="` + strings.Join(versionParts(version), ".") + `" processorArchitecture="*"/>
  <description>PastaKeys</description>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
`
}

// versionParts: "1.2.0~rc1" -> ["1","2","0","0"] (vier Zahlen, wie Windows sie will)
func versionParts(v string) []string {
	parts := []string{"0", "0", "0", "0"}
	fields := strings.Split(v, ".")
	for i := 0; i < 4 && i < len(fields); i++ {
		p, n := fields[i], 0
		for _, c := range p {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		parts[i] = strconv.Itoa(min(n, 65535))
	}
	return parts
}

// versionInfo baut VS_VERSIONINFO: jeder Knoten = Länge, Wertlänge, Typ,
// UTF-16-Schlüssel, Füllbytes, Wert, Kinder (alles auf 4 Byte ausgerichtet).
func versionInfo(version string, info map[string]string) []byte {
	var nums [4]uint16
	for i, p := range versionParts(version) {
		n, _ := strconv.Atoi(p)
		nums[i] = uint16(n)
	}
	var fixed bytes.Buffer
	for _, v := range []uint32{
		0xFEEF04BD, 0x00010000, // Signatur, Strukturversion
		uint32(nums[0])<<16 | uint32(nums[1]), uint32(nums[2])<<16 | uint32(nums[3]), // Dateiversion
		uint32(nums[0])<<16 | uint32(nums[1]), uint32(nums[2])<<16 | uint32(nums[3]), // Produktversion
		0x3F, 0, // Flag-Maske, Flags
		0x00040004, // VOS_NT_WINDOWS32
		1, 0,       // VFT_APP
		0, 0, // Datum
	} {
		binary.Write(&fixed, binary.LittleEndian, v)
	}
	str := func(k, v string) []byte {
		u := append(utf16.Encode([]rune(v)), 0)
		return node(k, 1, uint16(len(u)), utf16Bytes(u))
	}
	keys := map[string]string{
		"CompanyName":      info["appAuthor"],
		"FileDescription":  "PastaKeys",
		"FileVersion":      version,
		"InternalName":     "pastakeys",
		"LegalCopyright":   info["appCopyright"],
		"OriginalFilename": "pastakeys.exe",
		"ProductName":      "PastaKeys",
		"ProductVersion":   version,
		"Comments":         info["appComment"],
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	var strs [][]byte
	for _, k := range names {
		strs = append(strs, str(k, keys[k]))
	}
	table := node(fmt.Sprintf("%04X04B0", langGerman), 1, 0, nil, strs...)
	sfi := node("StringFileInfo", 1, 0, nil, table)
	var tr bytes.Buffer
	binary.Write(&tr, binary.LittleEndian, uint16(langGerman))
	binary.Write(&tr, binary.LittleEndian, uint16(1200)) // Unicode
	vfi := node("VarFileInfo", 1, 0, nil, node("Translation", 0, 4, tr.Bytes()))
	return node("VS_VERSION_INFO", 0, uint16(fixed.Len()), fixed.Bytes(), sfi, vfi)
}

func utf16Bytes(u []uint16) []byte {
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

func node(key string, typ, valueLen uint16, value []byte, children ...[]byte) []byte {
	var b bytes.Buffer
	b.Write(make([]byte, 6)) // Länge, Wertlänge, Typ – unten eingetragen
	b.Write(utf16Bytes(append(utf16.Encode([]rune(key)), 0)))
	pad4(&b)
	b.Write(value)
	for _, c := range children {
		pad4(&b)
		b.Write(c)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[2:], valueLen)
	binary.LittleEndian.PutUint16(out[4:], typ)
	return out
}

// ---------------------------------------------------------------------------
// COFF-Objektdatei mit einem Abschnitt .rsrc (so liest der Go-Linker .syso)
// ---------------------------------------------------------------------------

func coff(arch string, res []resource) ([]byte, error) {
	var machine, relType uint16
	switch arch {
	case "amd64":
		machine, relType = 0x8664, 0x0003 // IMAGE_REL_AMD64_ADDR32NB
	case "arm64":
		machine, relType = 0xAA64, 0x0002 // IMAGE_REL_ARM64_ADDR32NB
	case "386":
		machine, relType = 0x014C, 0x0007 // IMAGE_REL_I386_DIR32NB
	default:
		return nil, fmt.Errorf("Architektur %q nicht unterstützt", arch)
	}
	sec, relocs := rsrcSection(res)

	const fileHeader, sectionHeader = 20, 40
	dataOff := fileHeader + sectionHeader
	relocOff := dataOff + len(sec)
	symOff := relocOff + 10*len(relocs)

	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	// Dateikopf
	w(machine)
	w(uint16(1)) // Abschnitte
	w(uint32(0)) // Zeitstempel
	w(uint32(symOff))
	w(uint32(1)) // Symbole
	w(uint16(0)) // optionaler Kopf
	w(uint16(0)) // Merkmale
	// Abschnittskopf
	b.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0)) // VirtualSize
	w(uint32(0)) // VirtualAddress
	w(uint32(len(sec)))
	w(uint32(dataOff))
	w(uint32(relocOff))
	w(uint32(0)) // Zeilennummern
	w(uint16(len(relocs)))
	w(uint16(0))
	w(uint32(0x40000040)) // initialisierte Daten, lesbar
	b.Write(sec)
	// Relokationen: Feld OffsetToData = Abschnittsadresse + Inhalt
	for _, r := range relocs {
		w(uint32(r))
		w(uint32(0)) // Symbol 0 = .rsrc
		w(relType)
	}
	// Symboltabelle: nur der Abschnitt selbst
	b.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0)) // Wert
	w(uint16(1)) // Abschnitt 1
	w(uint16(0)) // Typ
	w(uint8(3))  // IMAGE_SYM_CLASS_STATIC
	w(uint8(0))  // keine Hilfssymbole
	w(uint32(4)) // Stringtabelle: nur ihre Länge
	return b.Bytes(), nil
}

// rsrcSection legt den Ressourcenbaum Typ -> Nummer -> Sprache an. relocs sind
// die Stellen der OffsetToData-Felder, die der Linker zu Adressen ergänzt.
func rsrcSection(res []resource) (sec []byte, relocs []int) {
	sort.Slice(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	var types []uint16
	byType := map[uint16][]resource{}
	for _, r := range res {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}
	dirSize := func(n int) int { return 16 + 8*n }
	// Größen: Wurzel, je Typ ein Verzeichnis, je Ressource ein Sprachverzeichnis,
	// dann die Datenbeschreibungen, dann die Daten.
	off := dirSize(len(types))
	typeOff := map[uint16]int{}
	for _, t := range types {
		typeOff[t] = off
		off += dirSize(len(byType[t]))
	}
	langOff := make([]int, len(res))
	for i := range res {
		langOff[i] = off
		off += dirSize(1)
	}
	entryOff := make([]int, len(res))
	for i := range res {
		entryOff[i] = off
		off += 16
	}
	dataOff := make([]int, len(res))
	for i, r := range res {
		off = (off + 7) &^ 7
		dataOff[i] = off
		off += len(r.data)
	}
	buf := make([]byte, off)
	le := binary.LittleEndian
	dir := func(at, n int) { le.PutUint16(buf[at+14:], uint16(n)) } // nur Nummern-Einträge
	entry := func(at int, id uint32, target int, subdir bool) {
		le.PutUint32(buf[at:], id)
		t := uint32(target)
		if subdir {
			t |= 0x80000000
		}
		le.PutUint32(buf[at+4:], t)
	}
	dir(0, len(types))
	idx := 0
	for ti, t := range types {
		entry(16+8*ti, uint32(t), typeOff[t], true)
		dir(typeOff[t], len(byType[t]))
		for ri, r := range byType[t] {
			entry(typeOff[t]+16+8*ri, uint32(r.id), langOff[idx], true)
			dir(langOff[idx], 1)
			entry(langOff[idx]+16, langGerman, entryOff[idx], false)
			e := entryOff[idx]
			le.PutUint32(buf[e:], uint32(dataOff[idx])) // + Abschnittsadresse (Relokation)
			le.PutUint32(buf[e+4:], uint32(len(r.data)))
			relocs = append(relocs, e)
			copy(buf[dataOff[idx]:], r.data)
			idx++
		}
	}
	return buf, relocs
}
