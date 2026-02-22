package main

import "github.com/ikopke23/larder/cmd"

var version = "dev"

func main() {
	cmd.Execute(version)
}
