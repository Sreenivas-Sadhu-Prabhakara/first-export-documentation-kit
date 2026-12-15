// Command first-export-documentation-kit works out which documents a craft
// export shipment actually needs — from the market it leaves, how it travels,
// how it is paid for and what the goods are made of — and drafts the four that
// can be drafted from the order itself: the commercial invoice, the packing
// list, the certificate-of-origin request, and the data sheet the customs
// declaration is filed from.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and keeps everything in
// one plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no link to any
// government portal, bank or carrier.
//
// It files nothing. The shipping bill and the export declaration are filed by
// a customs broker, the certificate of origin is issued by a chamber or a
// council, and the tool says so on the face of every sheet it prints.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

// fsSubWeb is the embedded interface, rooted at web/. The interface is inside
// the binary so there is nothing to serve from disk and nothing to fetch from
// anywhere else.
func fsSubWeb() (fs.FS, error) {
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("could not open the embedded interface: %w", err)
	}
	return ui, nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./first-export-documentation-kit-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("first-export-documentation-kit: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fsSubWeb()
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("First-Export Documentation Kit")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
