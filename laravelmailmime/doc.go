// Package laravelmailmime integrates [mailmime] with Laravel for Go v0.3.0.
//
// Register [Package] in [laravel.Options] to bind a configured [*mailmime.Parser]
// to your application, parse incoming raw emails from HTTP request bodies,
// uploaded files, or [storage.Disk] files, and save decoded attachments safely
// to storage using sanitised filenames.
package laravelmailmime
