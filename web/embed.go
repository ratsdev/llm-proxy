// Package web embeds the browser console sources that live beside this file.
//
// The console has no build step: the files under console/ are served as-is.
// The embed directive has to live in a package whose directory contains the
// assets, which is why this small package sits at the module root instead of
// inside internal/http/webui.
package web

import "embed"

// Console is the console document, stylesheets and ES modules.
//
//go:embed all:console
var Console embed.FS
