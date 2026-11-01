// Package store owns the SQLite database: schema migrations, snapshot loading
// and the CRUD operations behind the console. It depends on core for the
// configuration model but knows nothing about HTTP.
package store
