package main

import "fmt"

func main() {
	s := "abcabc"
	for _, ch := range s {
		fmt.Println(ch)
	}
}
