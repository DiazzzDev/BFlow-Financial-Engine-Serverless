package main

import (
	"log"

	"github.com/diazzzdev/bflow-serverless/internal/readapi"
)

func main() {
	if err := readapi.Start(readapi.CategoriesDomain); err != nil {
		log.Fatal(err)
	}
}
