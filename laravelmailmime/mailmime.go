package laravelmailmime

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

// Package installs MIME email parsing and attachment storage helpers into a
// Laravel for Go application. Its zero value installs [DefaultConfig].
type Package struct {
	configure []func(cfg *Config)
}

// New returns a [*Package]. Each configure callback runs after MAIL_MIME_*
// environment variables have been read.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register validates configuration and registers the MIME parser service in app.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return errors.New("laravelmailmime: package is nil; construct it with New")
	}
	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	if err := app.Env().Err(); err != nil {
		return fmt.Errorf("laravelmailmime: %w", err)
	}
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("laravelmailmime: %w", err)
	}
	svc := &service{
		parser: mailmime.NewParser(mailmime.WithLimits(cfg.ToLimits())),
		config: cfg,
	}
	app.Services(svc)
	return nil
}

type service struct {
	parser *mailmime.Parser
	config Config
}

func serviceFrom(ctx context.Context) *service {
	return laravel.ServicesOf[*service](ctx)
}

// From returns the application's registered [*mailmime.Parser].
// Panics if ctx carries no application that registered [Package].
func From(ctx context.Context) *mailmime.Parser {
	return serviceFrom(ctx).parser
}

// ConfigFrom returns a copy of the application's validated [Config].
func ConfigFrom(ctx context.Context) Config {
	return serviceFrom(ctx).config
}

func defaultDisk(ctx context.Context) *storage.Disk {
	svc := serviceFrom(ctx)
	d := storage.From(ctx)
	if svc.config.Disk != "" {
		return d.Disk(svc.config.Disk)
	}
	return d
}

// ParseRequest parses an incoming raw RFC 5322 / MIME email directly from r's
// HTTP request body using the application's configured parser.
func ParseRequest(r *web.Request) (*mailmime.Message, error) {
	if r == nil || r.Request == nil {
		return nil, errors.New("laravelmailmime: request is nil")
	}
	return ParseHTTPRequest(r, r.Request)
}

// ParseHTTPRequest parses an incoming raw email from an [*http.Request] body
// using the parser registered on ctx.
func ParseHTTPRequest(ctx context.Context, r *http.Request) (*mailmime.Message, error) {
	if r == nil || r.Body == nil {
		return nil, errors.New("laravelmailmime: request body is nil")
	}
	return From(ctx).Parse(r.Body)
}

// ParseUpload parses an uploaded [*web.Upload] email file using the
// application's configured parser.
func ParseUpload(ctx context.Context, upload *web.Upload) (*mailmime.Message, error) {
	if upload == nil {
		return nil, errors.New("laravelmailmime: upload is nil")
	}
	f, err := upload.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return From(ctx).Parse(f)
}

// ParseStored streams a stored email file from the application's configured
// storage disk (or default disk) and parses it.
func ParseStored(ctx context.Context, filePath string) (*mailmime.Message, error) {
	return ParseStoredOn(ctx, defaultDisk(ctx), filePath)
}

// ParseStoredOn streams a stored email file from disk and parses it.
func ParseStoredOn(ctx context.Context, disk *storage.Disk, filePath string) (*mailmime.Message, error) {
	if disk == nil {
		return nil, errors.New("laravelmailmime: storage disk is nil")
	}
	f, err := disk.ReadStream(ctx, filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return From(ctx).Parse(f)
}

// StoredAttachment describes an attachment saved to Laravel storage.
type StoredAttachment struct {
	// Path is the relative storage path where the attachment was written.
	Path string
	// OriginalFilename is the raw declared filename from the MIME part.
	OriginalFilename string
	// SafeFilename is the sanitised basename written to storage.
	SafeFilename string
	// ContentType is the MIME content type of the part.
	ContentType string
	// Size is the number of decoded bytes written.
	Size int64
}

// StorePart writes part's transfer-decoded binary content to destPath on the
// application's configured storage disk. Returns the number of bytes written.
func StorePart(ctx context.Context, part *mailmime.Part, destPath string) (int64, error) {
	return StorePartOn(ctx, defaultDisk(ctx), part, destPath)
}

// StorePartOn writes part's transfer-decoded binary content to destPath on disk.
func StorePartOn(ctx context.Context, disk *storage.Disk, part *mailmime.Part, destPath string) (int64, error) {
	if disk == nil {
		return 0, errors.New("laravelmailmime: storage disk is nil")
	}
	if part == nil {
		return 0, mailmime.ErrPartNotFound
	}
	if err := validateStoragePath(destPath); err != nil {
		return 0, err
	}
	var data []byte
	var err error
	if part.IsMultiPart() || (!part.HasContent() && part.ChildCount(nil) > 0) {
		maxBytes := part.Limits().MaxDecodedBytes
		if maxBytes <= 0 {
			maxBytes = mailmime.DefaultMaxDecodedBytes
		}
		data, err = part.BytesBounded(maxBytes)
	} else {
		data, err = part.BinaryContent()
	}
	if err != nil {
		return 0, err
	}
	if err := disk.Put(ctx, destPath, data); err != nil {
		return 0, err
	}
	return int64(len(data)), nil
}

// StoreAttachment writes a single attachment part into dir on the application's
// configured storage disk using [mailmime.Part.SafeFilename] (falling back to
// "attachment" when the part has no safe filename).
//
// Existing objects at the derived key are overwritten; applications sharing a
// storage disk across messages should pass a fresh, application-generated
// directory per message (for example, using a UUID).
func StoreAttachment(ctx context.Context, part *mailmime.Part, dir string) (StoredAttachment, error) {
	return StoreAttachmentOn(ctx, defaultDisk(ctx), part, dir)
}

// StoreAttachmentOn writes a single attachment part into dir on disk using its
// sanitised filename. Existing objects at the derived key are overwritten; pass
// a unique per-message directory when sharing a disk across messages.
func StoreAttachmentOn(ctx context.Context, disk *storage.Disk, part *mailmime.Part, dir string) (StoredAttachment, error) {
	if part == nil {
		return StoredAttachment{}, mailmime.ErrPartNotFound
	}
	cleanDir, err := cleanStorageDir(dir)
	if err != nil {
		return StoredAttachment{}, err
	}
	safe := part.SafeFilename()
	if safe == "" {
		safe = "attachment"
	}
	dest := safe
	if cleanDir != "" {
		dest = cleanDir + "/" + safe
	}
	n, err := StorePartOn(ctx, disk, part, dest)
	if err != nil {
		return StoredAttachment{}, err
	}
	return StoredAttachment{
		Path:             dest,
		OriginalFilename: part.Filename(),
		SafeFilename:     safe,
		ContentType:      part.ContentType(),
		Size:             n,
	}, nil
}

// StoreAttachments writes every attachment of msg into dir on the application's
// configured storage disk. Duplicate sanitised filenames within the same call
// receive numeric suffixes ("report-2.pdf") while remaining within 255 UTF-8
// bytes. Total decoded bytes written across the batch are bounded by
// msg.Limits().MaxDecodedBytes.
//
// Existing objects already stored in dir from earlier calls may be overwritten;
// pass a fresh application-generated directory per message when sharing storage.
func StoreAttachments(ctx context.Context, msg *mailmime.Message, dir string) ([]StoredAttachment, error) {
	return StoreAttachmentsOn(ctx, defaultDisk(ctx), msg, dir)
}

// StoreAttachmentsOn writes every attachment of msg into dir on disk with
// sanitised filenames deduplicated within the call and bounded in aggregate by
// msg.Limits().MaxDecodedBytes. Pass a unique per-message directory to avoid
// overwriting objects from earlier messages.
func StoreAttachmentsOn(ctx context.Context, disk *storage.Disk, msg *mailmime.Message, dir string) ([]StoredAttachment, error) {
	if msg == nil {
		return nil, mailmime.ErrPartNotFound
	}
	if disk == nil {
		return nil, errors.New("laravelmailmime: storage disk is nil")
	}
	cleanDir, err := cleanStorageDir(dir)
	if err != nil {
		return nil, err
	}
	atts := msg.AllAttachmentParts()
	if len(atts) == 0 {
		return nil, nil
	}
	maxTotal := msg.Limits().MaxDecodedBytes
	if maxTotal <= 0 {
		maxTotal = mailmime.DefaultMaxDecodedBytes
	}
	var totalBytes int64
	used := make(map[string]int, len(atts))
	stored := make([]StoredAttachment, 0, len(atts))
	for _, att := range atts {
		base := att.SafeFilename()
		if base == "" {
			base = "attachment"
		}
		unique := deduplicateFilename(base, used)
		dest := unique
		if cleanDir != "" {
			dest = cleanDir + "/" + unique
		}
		if err := validateStoragePath(dest); err != nil {
			return stored, err
		}
		var data []byte
		if att.IsMultiPart() || (!att.HasContent() && att.ChildCount(nil) > 0) {
			remaining := maxTotal - totalBytes
			if remaining < 0 {
				return stored, mailmime.ErrDecodedSizeLimit
			}
			data, err = att.BytesBounded(remaining)
		} else {
			data, err = att.BinaryContent()
		}
		if err != nil {
			return stored, err
		}
		if totalBytes+int64(len(data)) > maxTotal {
			return stored, mailmime.ErrDecodedSizeLimit
		}
		if err := disk.Put(ctx, dest, data); err != nil {
			return stored, err
		}
		totalBytes += int64(len(data))
		stored = append(stored, StoredAttachment{
			Path:             dest,
			OriginalFilename: att.Filename(),
			SafeFilename:     unique,
			ContentType:      att.ContentType(),
			Size:             int64(len(data)),
		})
	}
	return stored, nil
}

const maxStorageFilenameBytes = 255

func deduplicateFilename(name string, used map[string]int) string {
	lower := strings.ToLower(name)
	if used[lower] == 0 {
		used[lower] = 1
		return name
	}
	ext := path.Ext(name)
	if len(ext) > 32 {
		ext = ""
	}
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem = "attachment"
	}
	for n := used[lower] + 1; ; n++ {
		suffix := fmt.Sprintf("-%d%s", n, ext)
		budget := maxStorageFilenameBytes - len(suffix)
		trimmedStem := stem
		if budget < 1 {
			suffix = fmt.Sprintf("-%d", n)
			budget = maxStorageFilenameBytes - len(suffix)
		}
		if len(trimmedStem) > budget {
			trimmedStem = truncateUTF8Bytes(trimmedStem, budget)
			if trimmedStem == "" {
				trimmedStem = "a"
			}
		}
		candidate := trimmedStem + suffix
		candLower := strings.ToLower(candidate)
		if used[candLower] == 0 {
			used[lower] = n
			used[candLower] = 1
			return candidate
		}
	}
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	end := 0
	for i, r := range s {
		w := utf8.RuneLen(r)
		if i+w > maxBytes {
			break
		}
		end = i + w
	}
	return s[:end]
}

func validateStoragePath(p string) error {
	if p == "" || strings.ContainsRune(p, 0) || strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') {
		return fmt.Errorf("%w: %w", fs.ErrInvalid, mailmime.ErrInvalidFilename)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: %w", fs.ErrInvalid, mailmime.ErrInvalidFilename)
		}
	}
	return nil
}

func cleanStorageDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "." {
		return "", nil
	}
	if strings.ContainsRune(dir, 0) || strings.HasPrefix(dir, "/") || strings.ContainsRune(dir, '\\') {
		return "", fmt.Errorf("%w: %w", fs.ErrInvalid, mailmime.ErrInvalidFilename)
	}
	trimmed := strings.TrimRight(dir, "/")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: %w", fs.ErrInvalid, mailmime.ErrInvalidFilename)
		}
	}
	return trimmed, nil
}
