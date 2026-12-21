package main

import (
	"log"

	"github.com/diazzzdev/bflow-serverless/internal/readapi"
)

func main() {
	if err := readapi.Start(readapi.DashboardDomain); err != nil {
		log.Fatal(err)
	}
}
