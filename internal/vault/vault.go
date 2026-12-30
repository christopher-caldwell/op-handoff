// Package vault is the narrow slice of 1Password that op-handoff uses.
package vault

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("not found")

type Vault struct {
	ID, Title string
	// Custom is true only for user-created vaults (not Personal/Private/Everyone).
	Custom bool
}

type Summary struct {
	ID, Title string
	Tags      []string
	Archived  bool
}

type Field struct {
	ID, Title, Section, SectionTitle, Type, Value string
}

const (
	Concealed = "Concealed"
	Text      = "Text"
)

type Item struct {
	Tags         []string
	Fields       []Field
	DocumentName string // empty when the item is not a Document
}

type Store interface {
	Vaults(ctx context.Context) ([]Vault, error)
	// Items lists active and archived items.
	Items(ctx context.Context, vaultID string) ([]Summary, error)
	Get(ctx context.Context, vaultID, itemID string) (Item, error)
	ReadDocument(ctx context.Context, vaultID, itemID string) (name string, content []byte, err error)
	// CreateSecret creates an item holding exactly one concealed field.
	CreateSecret(ctx context.Context, vaultID, title string, tags []string, value string) (itemID string, err error)
	// SetSecret updates only that concealed field.
	SetSecret(ctx context.Context, vaultID, itemID, value string) error
	Delete(ctx context.Context, vaultID, itemID string) error
}

// SecretFieldID is the field CreateSecret writes.
const SecretFieldID = "credential"
