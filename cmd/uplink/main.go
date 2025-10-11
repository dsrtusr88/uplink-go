package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	addr := ":5055"
	if v := os.Getenv("PORT"); v != "" { addr = ":" + v }
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Uplink (Go) is running.")
	})
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
