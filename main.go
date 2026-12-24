package main

import "fmt"
import "net/http"
// Entry points to our code
func main() {
	fmt.Println("Starting up server")
	http.ListenAndServe(":8080", nil)

}

