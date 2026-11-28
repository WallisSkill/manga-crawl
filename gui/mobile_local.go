//go:build mobile && !android && !ios

package main

import (
	"fmt"
	"os"
)

// main runs the phone build on a computer, to try it in a browser:
// go run -tags mobile,nodynamic . <data dir> <downloads dir> [address]
func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: <data dir> <downloads dir> [address]")
		os.Exit(2)
	}
	addr := "127.0.0.1:0"
	if len(os.Args) > 3 {
		addr = os.Args[3]
	}
	url := startMobile(os.Args[1], os.Args[2], addr)
	if url == "" {
		os.Exit(1)
	}
	fmt.Println(url)
	select {}
}
