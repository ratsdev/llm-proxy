package core

import "errors"

// Sentinel errors returned by the store and mapped by the console handlers.
// They live in the domain package so transport code can classify failures
// without importing the persistence layer.
var (
	// ErrNotFound is returned when a record does not exist.
	ErrNotFound = errors.New("record not found")
	// ErrAdminExists is returned when administrator registration is attempted
	// after the first administrator has already been created.
	ErrAdminExists = errors.New("an administrator account already exists")
	// ErrUserIDTaken is returned when an account registration reuses an
	// existing id.
	ErrUserIDTaken = errors.New("user id is already in use")
)
