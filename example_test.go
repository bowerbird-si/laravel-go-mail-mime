package mailmime_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-mail-mime"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	raw := "From: Alice <alice@example.com>\r\n" +
		"Subject: =?UTF-8?Q?Caf=C3=A9_report?=\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Hello from mailmime."

	msg, err := mailmime.ParseString(raw)
	if err != nil {
		panic(err)
	}
	text, err := msg.TextContent()
	if err != nil {
		panic(err)
	}
	fmt.Println(msg.HeaderValue(mailmime.HeaderFrom))
	fmt.Println(msg.Subject())
	fmt.Println(text)
	// Output:
	// alice@example.com
	// Café report
	// Hello from mailmime.
}
