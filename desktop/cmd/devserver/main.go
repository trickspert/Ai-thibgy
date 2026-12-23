// devserver runs the real engine behind a local web page for UI tests.
// It is not shipped: the app itself never opens a network port.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"hiveportal/internal/hive"
)

type host struct{}

func (host) PickFolder(done func(string)) { done(os.Getenv("HIVE_PICK")) }
func (host) Open(target string) error     { log.Println("open", target); return nil }
func (host) Terminal(p, a string) error   { log.Println("terminal", p, a); return nil }
func (host) Shortcut() error              { return nil }

func main() {
	addr := flag.String("addr", "127.0.0.1:8777", "listen address (loopback only)")
	data := flag.String("data", "", "data folder")
	flag.Parse()
	if h, _, err := net.SplitHostPort(*addr); err != nil || h != "127.0.0.1" || *data == "" {
		log.Fatal("need -data and a 127.0.0.1 address")
	}
	packed, err := os.ReadFile("knowledge.json.gz")
	if err != nil {
		log.Fatal(err)
	}
	know, err := hive.LoadKnowledge(packed)
	if err != nil {
		log.Fatal(err)
	}
	engine, err := hive.New(*data+"/state", *data+"/projects", know, host{})
	if err != nil {
		log.Fatal(err)
	}
	engine.CheckClaude()
	page, err := os.ReadFile("portal.html")
	if err != nil {
		log.Fatal(err)
	}
	shim := `<script>window.hive=async(t,m,a)=>{const r=await fetch('/call',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({m,a})});const j=await r.json();if(!r.ok)throw j.error;return j.result}</script>`
	html := strings.Replace(string(page), "<head>", "<head>"+shim, 1)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != *addr {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(html))
	})
	http.HandleFunc("/call", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != *addr || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		var body struct{ M, A string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		result, err := engine.Call(body.M, body.A)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"result": result})
	})
	log.Println("http://" + *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
