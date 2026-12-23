package hive

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type place struct {
	b strings.Builder
	n int
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (p *place) open(class, name string) {
	p.n++
	fmt.Fprintf(&p.b, `<Item class="%s" referent="RBX%d"><Properties><string name="Name">%s</string>`, class, p.n, escape(name))
}

func (p *place) source(code []byte) {
	text := strings.ReplaceAll(string(code), "]]>", "]]]]><![CDATA[>")
	fmt.Fprintf(&p.b, `<ProtectedString name="Source"><![CDATA[%s]]></ProtectedString>`, text)
}

// scriptKind maps a Rojo file name to a script class and instance name.
func scriptKind(file string) (class, name string, ok bool) {
	ext := filepath.Ext(file)
	if ext != ".luau" && ext != ".lua" {
		return "", "", false
	}
	name = strings.TrimSuffix(file, ext)
	switch {
	case strings.HasSuffix(name, ".server"):
		return "Script", strings.TrimSuffix(name, ".server"), true
	case strings.HasSuffix(name, ".client"):
		return "LocalScript", strings.TrimSuffix(name, ".client"), true
	}
	return "ModuleScript", name, true
}

// folder writes a directory; an init file turns the directory into that script.
func (p *place) folder(dir, name string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	class, init, count := "Folder", "", 0
	for _, e := range entries {
		if c, n, ok := scriptKind(e.Name()); ok && !e.IsDir() && n == "init" {
			class, init = c, e.Name()
		}
	}
	p.open(class, name)
	if init != "" {
		if code, err := os.ReadFile(filepath.Join(dir, init)); err == nil {
			p.source(code)
			count++
		}
	}
	p.b.WriteString("</Properties>")
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if !skipDir(e.Name()) {
				count += p.folder(full, e.Name())
			}
			continue
		}
		c, n, ok := scriptKind(e.Name())
		if !ok || e.Name() == init || !e.Type().IsRegular() {
			continue
		}
		code, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		p.open(c, n)
		p.source(code)
		p.b.WriteString("</Properties></Item>")
		count++
	}
	p.b.WriteString("</Item>")
	return count
}

func (p *place) part(class, name string, x, y, z, w, h, d float64) {
	p.open(class, name)
	fmt.Fprintf(&p.b, `<bool name="Anchored">true</bool><Vector3 name="size"><X>%g</X><Y>%g</Y><Z>%g</Z></Vector3>`, w, h, d)
	fmt.Fprintf(&p.b, `<CoordinateFrame name="CFrame"><X>%g</X><Y>%g</Y><Z>%g</Z><R00>1</R00><R01>0</R01><R02>0</R02><R10>0</R10><R11>1</R11><R12>0</R12><R20>0</R20><R21>0</R21><R22>1</R22></CoordinateFrame>`, x, y, z)
	p.b.WriteString("</Properties></Item>")
}

// BuildPlace turns the standard src/ layout into a place file Studio can open.
func BuildPlace(dir string) ([]byte, int, error) {
	p := &place{}
	p.b.WriteString(`<roblox version="4">`)
	service := func(class string, body func()) {
		p.open(class, class)
		p.b.WriteString("</Properties>")
		body()
		p.b.WriteString("</Item>")
	}
	count := 0
	service("Workspace", func() {
		p.part("Part", "Baseplate", 0, -8, 0, 512, 16, 512)
		p.part("SpawnLocation", "SpawnLocation", 0, 0.5, 0, 12, 1, 12)
	})
	service("ReplicatedStorage", func() { count += p.folder(filepath.Join(dir, "src", "shared"), "Shared") })
	service("ServerScriptService", func() { count += p.folder(filepath.Join(dir, "src", "server"), "Server") })
	service("StarterPlayer", func() {
		service("StarterPlayerScripts", func() { count += p.folder(filepath.Join(dir, "src", "client"), "Client") })
	})
	p.b.WriteString("</roblox>")
	if count == 0 {
		return nil, 0, errors.New("no scripts found in src/shared, src/server or src/client yet")
	}
	return []byte(p.b.String()), count, nil
}
