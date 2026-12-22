package outpost_test

import (
	"fmt"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func ExampleRootFile() {
	host := testsupport.Ubuntu()
	settings := outpost.RootFile("/etc/webapp.conf", "mode=dev\n")

	pending, message, err := settings.Inspect(host)
	if err != nil {
		panic(err)
	}
	fmt.Println(pending, message)
	// Output: true Create /etc/webapp.conf (root:root 0644).
}
