package laravelmailmime_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
	"github.com/bowerbird-si/laravel-go-mail-mime/laravelmailmime"
)

func sampleMultipartRaw() string {
	return strings.Join([]string{
		"From: Alice <alice@example.com>",
		"To: Inbox <inbox@example.test>",
		"Subject: =?UTF-8?Q?Invoice_=2342?=",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="b1"`,
		"",
		"--b1",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		"Attached are two copies.",
		"--b1",
		"Content-Type: application/pdf",
		`Content-Disposition: attachment; filename="../../etc/invoice.pdf"`,
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte("%PDF-first")),
		"--b1",
		"Content-Type: application/pdf",
		`Content-Disposition: attachment; filename="invoice.pdf"`,
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte("%PDF-second")),
		"--b1--",
		"",
	}, "\r\n")
}

type emlUploadForm struct {
	Email *web.Upload `json:"email"`
}

func (f *emlUploadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required),
	)
}

func newTestClient(t *testing.T, pkg *laravelmailmime.Package, env map[string]string) *laraveltest.Client {
	t.Helper()
	opts := laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/inbound", func(r *web.Request) *web.Response {
					msg, err := laravelmailmime.ParseRequest(r)
					if err != nil {
						if errors.Is(err, mailmime.ErrInputTooLarge) {
							return web.Text(err.Error()).WithStatus(http.StatusRequestEntityTooLarge)
						}
						return web.Text(err.Error()).WithStatus(http.StatusBadRequest)
					}
					stored, err := laravelmailmime.StoreAttachments(r, msg, "inbound/42")
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusInternalServerError)
					}
					return web.JSON(map[string]any{
						"subject": msg.Subject(),
						"count":   len(stored),
						"first":   stored[0].Path,
						"second":  stored[1].Path,
					})
				})
				route.Post("/upload", func(r *web.Request) *web.Response {
					form, err := r.Validate[emlUploadForm]()
					if err != nil {
						return web.Fail(err)
					}
					msg, err := laravelmailmime.ParseUpload(r, form.Email)
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadRequest)
					}
					return web.JSON(map[string]any{
						"subject":     msg.Subject(),
						"attachments": msg.AttachmentCount(),
					})
				})
			},
		},
	}
	testOpts := []laraveltest.Option{laraveltest.FakeDisk("local")}
	if len(env) > 0 {
		testOpts = append(testOpts, laraveltest.Env(env))
	}
	return laraveltest.New(t, opts, testOpts...)
}

func TestParseRequestAndStoreAttachments(t *testing.T) {
	t.Parallel()
	app := newTestClient(t, laravelmailmime.New(), nil)

	res := app.PostBody("/api/inbound", "message/rfc822", []byte(sampleMultipartRaw()))
	res.AssertOK()
	res.AssertSee(`"subject":"Invoice #42"`).
		AssertSee(`"first":"inbound/42/invoice.pdf"`).
		AssertSee(`"second":"inbound/42/invoice-2.pdf"`)

	ctx := app.Context()
	got1, err := storage.From(ctx).Get(ctx, "inbound/42/invoice.pdf")
	if err != nil || string(got1) != "%PDF-first" {
		t.Fatalf("stored first = %q, err=%v", string(got1), err)
	}
	got2, err := storage.From(ctx).Get(ctx, "inbound/42/invoice-2.pdf")
	if err != nil || string(got2) != "%PDF-second" {
		t.Fatalf("stored second = %q, err=%v", string(got2), err)
	}
}

func TestParseUpload(t *testing.T) {
	t.Parallel()
	app := newTestClient(t, laravelmailmime.New(), nil)

	res := app.WithHeader("Accept", "application/json").Upload("/api/upload", nil,
		webtest.File{Field: "email", Name: "incoming.eml", Content: []byte(sampleMultipartRaw())},
	)
	res.AssertOK().AssertSee(`"subject":"Invoice #42"`).AssertSee(`"attachments":2`)
}

func TestParseStoredAndStoreSinglePart(t *testing.T) {
	t.Parallel()
	app := newTestClient(t, laravelmailmime.New(), nil)
	ctx := app.Context()

	if err := storage.From(ctx).Put(ctx, "raw/msg-1.eml", []byte(sampleMultipartRaw())); err != nil {
		t.Fatalf("storage.Put: %v", err)
	}
	msg, err := laravelmailmime.ParseStored(ctx, "raw/msg-1.eml")
	if err != nil {
		t.Fatalf("ParseStored: %v", err)
	}
	if msg.Subject() != "Invoice #42" {
		t.Fatalf("Subject = %q", msg.Subject())
	}
	att := msg.AttachmentPart(0)
	info, err := laravelmailmime.StoreAttachment(ctx, att, "extracted")
	if err != nil {
		t.Fatalf("StoreAttachment: %v", err)
	}
	if info.Path != "extracted/invoice.pdf" || info.SafeFilename != "invoice.pdf" || info.Size != 10 {
		t.Fatalf("StoredAttachment = %+v", info)
	}

	// Rejects traversal paths in dir and StorePart.
	if _, err := laravelmailmime.StoreAttachment(ctx, att, "../escape"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected fs.ErrInvalid on traversal dir, got %v", err)
	}
	if _, err := laravelmailmime.StorePart(ctx, att, "/etc/passwd"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected fs.ErrInvalid on absolute path, got %v", err)
	}
}

func TestConfigEnvLimitsAndValidation(t *testing.T) {
	t.Parallel()
	app := newTestClient(t, laravelmailmime.New(), map[string]string{
		"MAIL_MIME_MAX_INPUT_BYTES":  "32",
		"MAIL_MIME_FALLBACK_CHARSET": "UTF-8",
	})
	ctx := app.Context()

	cfg := laravelmailmime.ConfigFrom(ctx)
	if cfg.MaxInputBytes != 32 || cfg.DefaultFallbackCharset != "UTF-8" {
		t.Fatalf("ConfigFrom = %+v", cfg)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/inbound", bytes.NewReader([]byte(sampleMultipartRaw())))
	if _, err := laravelmailmime.ParseHTTPRequest(ctx, req); !errors.Is(err, mailmime.ErrInputTooLarge) {
		t.Fatalf("expected ErrInputTooLarge, got %v", err)
	}

	bad := laravelmailmime.DefaultConfig()
	bad.DefaultFallbackCharset = "NO-SUCH-CHARSET"
	if err := bad.Validate(); !errors.Is(err, mailmime.ErrUnsupportedCharset) {
		t.Fatalf("Validate invalid charset = %v, want ErrUnsupportedCharset", err)
	}
}

func TestStoreAttachmentsAggregateBudgetAndLongSuffixDeduplication(t *testing.T) {
	app := laraveltest.New(t,
		laravel.Options{Packages: []laravel.Package{laravelmailmime.New()}},
		laraveltest.FakeDisk("local"),
	)
	ctx := app.Context()

	// 1. Aggregate decoded-byte budget across batch attachment storage.
	p := mailmime.NewParser(mailmime.WithMaxDecodedBytes(80))
	msg, err := p.ParseString("MIME-Version: 1.0\r\nContent-Type: text/plain\r\n\r\nbody")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	msg.AddAttachmentPart(bytes.Repeat([]byte("a"), 50), "application/octet-stream", mailmime.AttachmentOptions{Filename: "one.bin"})
	msg.AddAttachmentPart(bytes.Repeat([]byte("b"), 50), "application/octet-stream", mailmime.AttachmentOptions{Filename: "two.bin"})

	stored, err := laravelmailmime.StoreAttachments(ctx, msg, "msg-budget")
	if !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
		t.Fatalf("StoreAttachments over aggregate budget err = %v, want ErrDecodedSizeLimit", err)
	}
	if len(stored) != 1 {
		t.Fatalf("stored count = %d, want 1 before hitting aggregate budget", len(stored))
	}

	// 2. Duplicate 255-byte filenames stay <= 255 UTF-8 bytes after numeric suffixing.
	longName := strings.Repeat("x", 251) + ".pdf"
	msg2 := mailmime.NewMessage()
	msg2.AddAttachmentPart([]byte("1"), "application/pdf", mailmime.AttachmentOptions{Filename: longName})
	msg2.AddAttachmentPart([]byte("2"), "application/pdf", mailmime.AttachmentOptions{Filename: longName})

	stored2, err := laravelmailmime.StoreAttachments(ctx, msg2, "msg-long")
	if err != nil {
		t.Fatalf("StoreAttachments long names: %v", err)
	}
	if len(stored2) != 2 {
		t.Fatalf("len(stored2) = %d, want 2", len(stored2))
	}
	for i, s := range stored2 {
		if len(s.SafeFilename) > 255 {
			t.Fatalf("stored2[%d].SafeFilename len = %d, want <= 255", i, len(s.SafeFilename))
		}
	}
	if stored2[0].SafeFilename == stored2[1].SafeFilename {
		t.Fatalf("duplicate long filenames were not deduplicated: %q", stored2[0].SafeFilename)
	}

	// 3. Storing an attached multipart/* part exports the full serialized MIME entity.
	nested := mailmime.NewMessage()
	nested.SetTextPart("inner text", "utf-8")
	nested.SetHTMLPart("<p>inner html</p>", "utf-8")
	n, err := laravelmailmime.StorePart(ctx, nested.Part, "msg-nested/embedded.eml")
	if err != nil {
		t.Fatalf("StorePart multipart: %v", err)
	}
	if n == 0 {
		t.Fatal("StorePart multipart wrote 0 bytes")
	}
	disk := storage.From(ctx).Disk("local")
	got, err := disk.Get(ctx, "msg-nested/embedded.eml")
	if err != nil {
		t.Fatalf("disk.Get: %v", err)
	}
	if !bytes.Contains(got, []byte("inner text")) || !bytes.Contains(got, []byte("inner html")) {
		t.Fatalf("stored multipart missing child content:\n%s", string(got))
	}
}
