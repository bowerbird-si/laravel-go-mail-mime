package laravelmailmime_test

import (
	"fmt"

	laravel "go.laravel.com"

	"github.com/bowerbird-si/laravel-go-mail-mime/laravelmailmime"
)

// ExampleNew shows how to register the MIME parser package in a Laravel for Go
// application with custom bounds.
func ExampleNew() {
	pkg := laravelmailmime.New(func(cfg *laravelmailmime.Config) {
		cfg.MaxInputBytes = 10 << 20
		cfg.MaxDecodedBytes = 5 << 20
		cfg.DefaultFallbackCharset = "UTF-8"
	})
	var _ laravel.Package = pkg
	fmt.Println(pkg != nil)
	// Output: true
}
