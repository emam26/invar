package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"invar/internal/demotarget"
)

func main() {
	broken := flag.Bool("broken", false, "Use the synthetic handler with delivery bugs")
	port := flag.Uint("port", 8080, "Loopback port")
	flag.Parse()
	if *port == 0 || *port > 65535 {
		log.Fatal("port must be between 1 and 65535")
	}
	server := &http.Server{
		Addr:              fmt.Sprintf("127.0.0.1:%d", *port),
		Handler:           demotarget.Handler(!*broken),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       3 * time.Second,
		WriteTimeout:      3 * time.Second,
	}
	log.Printf("Listening at http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
