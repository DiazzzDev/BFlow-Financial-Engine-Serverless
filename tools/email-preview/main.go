package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	locale := flag.String("locale", "en", "template locale: en or es")
	flag.Parse()
	previews, err := renderPreviews(*locale)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, preview := range previews {
		fmt.Printf("\n--- %s | %s | to=%s | %s ---\n%s\n", preview.name, preview.locale, preview.email.To, preview.email.Subject, preview.email.HTML)
	}
}
