package vault

import (
	"context"
	"errors"
	"regexp"
	"strings"

	op "github.com/1password/onepassword-sdk-go"
)

type sdkStore struct {
	client *op.Client
	redact []string
}

// NewServiceAccount uses the service-account core embedded in this binary.
func NewServiceAccount(ctx context.Context, token, version string) (Store, error) {
	return newStore(ctx, []string{token}, op.WithServiceAccountToken(token), op.WithIntegrationInfo("op-handoff", version))
}

// CheckEmbeddedCore expects the pinned SDK's local decode error for a malformed token.
func CheckEmbeddedCore(ctx context.Context, version string) error {
	_, err := NewServiceAccount(ctx, "ops_invalid", version)
	if err == nil || !strings.Contains(err.Error(), "service account token base64 decoding failed") {
		return errors.New("the embedded SDK did not return the expected token validation error")
	}
	return nil
}

// NewDesktop asks the 1Password desktop app for approval.
func NewDesktop(ctx context.Context, account, version string) (Store, error) {
	return newStore(ctx, []string{account}, op.WithDesktopAppIntegration(account), op.WithIntegrationInfo("op-handoff", version))
}

func newStore(ctx context.Context, redact []string, opts ...op.ClientOption) (Store, error) {
	client, err := op.NewClient(ctx, opts...)
	if err != nil {
		return nil, safeError(err, redact)
	}
	return &sdkStore{client: client, redact: redact}, nil
}

var sensitive = regexp.MustCompile(`ops_[A-Za-z0-9_\-=+/]+|op://\S+|[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+|https?://\S+|\b[a-zA-Z0-9]{26}\b|\b[0-9a-fA-F]{8}-[0-9a-fA-F-]{27}\b`)

// safeError strips identifiers and credentials before an SDK error can be shown.
func safeError(err error, redact []string, more ...string) error {
	var rate *op.RateLimitExceededError
	if errors.As(err, &rate) {
		return errors.New("1Password rate limit exceeded; wait before retrying")
	}
	msg := err.Error()
	for _, s := range append(append([]string{}, redact...), more...) {
		if len(s) >= 3 {
			msg = strings.ReplaceAll(msg, s, "[redacted]")
		}
	}
	msg = sensitive.ReplaceAllString(msg, "[redacted]")
	if len(msg) > 300 {
		msg = msg[:300] + "..."
	}
	return errors.New(msg)
}

func (s *sdkStore) fail(err error, ids ...string) error { return safeError(err, s.redact, ids...) }

func (s *sdkStore) Vaults(ctx context.Context) ([]Vault, error) {
	list, err := s.client.Vaults().List(ctx)
	if err != nil {
		return nil, s.fail(err)
	}
	out := make([]Vault, len(list))
	for i, v := range list {
		out[i] = Vault{ID: v.ID, Title: v.Title, Custom: v.VaultType == op.VaultTypeUserCreated}
	}
	return out, nil
}

func (s *sdkStore) Items(ctx context.Context, vaultID string) ([]Summary, error) {
	filter := op.NewItemListFilterTypeVariantByState(&op.ItemListFilterByStateInner{Active: true, Archived: true})
	list, err := s.client.Items().List(ctx, vaultID, filter)
	if err != nil {
		return nil, s.fail(err, vaultID)
	}
	out := make([]Summary, len(list))
	for i, it := range list {
		out[i] = Summary{ID: it.ID, Title: it.Title, Tags: it.Tags, Archived: it.State == op.ItemStateArchived}
	}
	return out, nil
}

func (s *sdkStore) get(ctx context.Context, vaultID, itemID string) (op.Item, error) {
	it, err := s.client.Items().Get(ctx, vaultID, itemID)
	if err != nil {
		return it, s.fail(err, vaultID, itemID)
	}
	return it, nil
}

func (s *sdkStore) Get(ctx context.Context, vaultID, itemID string) (Item, error) {
	it, err := s.get(ctx, vaultID, itemID)
	if err != nil {
		return Item{}, err
	}
	sections := map[string]string{}
	for _, sec := range it.Sections {
		sections[sec.ID] = sec.Title
	}
	out := Item{Tags: it.Tags}
	for _, f := range it.Fields {
		field := Field{ID: f.ID, Title: f.Title, Type: string(f.FieldType), Value: f.Value}
		if f.SectionID != nil {
			field.Section, field.SectionTitle = *f.SectionID, sections[*f.SectionID]
		}
		out.Fields = append(out.Fields, field)
	}
	if it.Document != nil {
		out.DocumentName = it.Document.Name
	}
	return out, nil
}

func (s *sdkStore) ReadDocument(ctx context.Context, vaultID, itemID string) (string, []byte, error) {
	it, err := s.get(ctx, vaultID, itemID)
	if err != nil {
		return "", nil, err
	}
	if it.Document == nil {
		return "", nil, errors.New("the configured item is not a Document")
	}
	data, err := s.client.Items().Files().Read(ctx, vaultID, itemID, *it.Document)
	if err != nil {
		return "", nil, s.fail(err, vaultID, itemID, it.Document.ID)
	}
	return it.Document.Name, data, nil
}

func (s *sdkStore) CreateSecret(ctx context.Context, vaultID, title string, tags []string, value string) (string, error) {
	it, err := s.client.Items().Create(ctx, op.ItemCreateParams{
		Category: op.ItemCategoryAPICredentials,
		VaultID:  vaultID,
		Title:    title,
		Tags:     tags,
		Fields: []op.ItemField{{
			ID: SecretFieldID, Title: SecretFieldID, FieldType: op.ItemFieldTypeConcealed, Value: value,
		}},
	})
	if err != nil {
		return "", s.fail(err, vaultID, value)
	}
	return it.ID, nil
}

func (s *sdkStore) SetSecret(ctx context.Context, vaultID, itemID, value string) error {
	it, err := s.get(ctx, vaultID, itemID)
	if err != nil {
		return err
	}
	for i, f := range it.Fields {
		if f.ID == SecretFieldID && f.FieldType == op.ItemFieldTypeConcealed {
			it.Fields[i].Value = value
			if _, err := s.client.Items().Put(ctx, it); err != nil {
				return s.fail(err, vaultID, itemID, value)
			}
			return nil
		}
	}
	return errors.New("the managed item no longer has its concealed credential field")
}

func (s *sdkStore) Delete(ctx context.Context, vaultID, itemID string) error {
	if err := s.client.Items().Delete(ctx, vaultID, itemID); err != nil {
		return s.fail(err, vaultID, itemID)
	}
	return nil
}
