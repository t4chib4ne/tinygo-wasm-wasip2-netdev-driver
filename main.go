package main

import (
	"io"
	"log"
	"net/http"
	"runtime"

	tinygonetdev "tinygo.org/x/drivers/netdev"
)

func launch() {
	tinygonetdev.UseNetdev(New())

	log.Printf("GOMAXPROCS = %d\n", runtime.GOMAXPROCS(0))

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.URL)
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		log.Println("/echo invoked")
		n, err := io.Copy(w, r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			log.Println(err)
			return
		}

		log.Printf("Answered with %d bytes.", n)
	})

	log.Println("Starting ...")
	log.Println(http.ListenAndServe("127.0.0.1:8080", mux))
	log.Println("Exiting ...")
}

func main() {
	launch()
}
