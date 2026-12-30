// Package fixture is a disposable in-memory 1Password used by tests and the
// op-handoff-fixture binary. The distributed binary does not link it.
package fixture

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

const (
	SigningToken  = "ops_fixture_signing"
	AgentToken    = "ops_fixture_agent"
	Secret        = "disposable-fixture-secret"
	Key           = "disposable fixture key, not a real key\n"
	SigningVault  = "fxsigning"
	WorkVault     = "fxwork"
	AgentVaultID  = "fxagent"
	PrivateVault  = "fxprivate"
	DocumentItem  = "fxdocument"
	ServiceItem   = "fxservice"
	ServiceTitle  = "Example Service"
	DocumentTitle = "Example Signing Key"
)

type Item struct {
	ID, Title string
	Archived  bool
	vault.Item
	Data []byte
}

type State struct {
	Vaults []vault.Vault
	Items  map[string][]*Item
	Access map[string][]string // token or account -> vault IDs
	Next   int
	// FailCreateAfter simulates a lost response: the item is created, then an error returns.
	FailCreateAfter bool
	Writes          int
}

func NewState() *State {
	return &State{
		Vaults: []vault.Vault{
			{ID: SigningVault, Title: "Release Signing", Custom: true},
			{ID: WorkVault, Title: "Work", Custom: true},
			{ID: AgentVaultID, Title: "Agent API", Custom: true},
			{ID: PrivateVault, Title: "Private"},
		},
		Items: map[string][]*Item{
			SigningVault: {{ID: DocumentItem, Title: DocumentTitle, Data: []byte(Key),
				Item: vault.Item{DocumentName: "example.key"}}},
			WorkVault: {{ID: ServiceItem, Title: ServiceTitle, Item: vault.Item{Fields: []vault.Field{
				{ID: "username", Title: "username", Type: vault.Text, Value: "fixture-user"},
				{ID: "password", Title: "password", Type: vault.Concealed, Value: "fixture-password"},
				{ID: "f1", Title: "api key", Type: vault.Concealed, Value: Secret},
				{ID: "f2", Title: "website", Type: "Url", Value: "https://example.invalid"},
			}}}},
		},
		Access: map[string][]string{
			SigningToken: {SigningVault},
			AgentToken:   {AgentVaultID},
			"Fixture":    {SigningVault, WorkVault, AgentVaultID, PrivateVault},
		},
	}
}

type Store struct {
	S   *State
	Who string
}

// Open accepts a token or desktop account name known to the state.
func (s *State) Open(who string) (vault.Store, error) {
	if _, ok := s.Access[who]; !ok {
		return nil, errors.New("fixture: unknown credential")
	}
	return &Store{s, who}, nil
}

func (s *Store) can(v string) error {
	if !slices.Contains(s.S.Access[s.Who], v) {
		return errors.New("fixture: no access to vault")
	}
	return nil
}

func (s *Store) find(v, id string) (*Item, error) {
	if err := s.can(v); err != nil {
		return nil, err
	}
	for _, it := range s.S.Items[v] {
		if it.ID == id {
			return it, nil
		}
	}
	return nil, vault.ErrNotFound
}

func (s *Store) Vaults(context.Context) (out []vault.Vault, err error) {
	for _, v := range s.S.Vaults {
		if s.can(v.ID) == nil {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *Store) Items(_ context.Context, v string) (out []vault.Summary, err error) {
	if err := s.can(v); err != nil {
		return nil, err
	}
	for _, it := range s.S.Items[v] {
		out = append(out, vault.Summary{ID: it.ID, Title: it.Title, Tags: it.Tags, Archived: it.Archived})
	}
	return out, nil
}

func (s *Store) Get(_ context.Context, v, id string) (vault.Item, error) {
	it, err := s.find(v, id)
	if err != nil {
		return vault.Item{}, err
	}
	out := it.Item
	out.Fields, out.Tags = slices.Clone(it.Fields), slices.Clone(it.Tags)
	return out, nil
}

func (s *Store) ReadDocument(_ context.Context, v, id string) (string, []byte, error) {
	it, err := s.find(v, id)
	if err != nil {
		return "", nil, err
	}
	return it.DocumentName, slices.Clone(it.Data), nil
}

func (s *Store) CreateSecret(_ context.Context, v, title string, tags []string, value string) (string, error) {
	if err := s.can(v); err != nil {
		return "", err
	}
	s.S.Next++
	s.S.Writes++
	id := fmt.Sprintf("fxnew%d", s.S.Next)
	s.S.Items[v] = append(s.S.Items[v], &Item{ID: id, Title: title, Item: vault.Item{Tags: tags, Fields: []vault.Field{
		{ID: vault.SecretFieldID, Title: vault.SecretFieldID, Type: vault.Concealed, Value: value},
	}}})
	if s.S.FailCreateAfter {
		s.S.FailCreateAfter = false
		return "", errors.New("fixture: connection lost")
	}
	return id, nil
}

func (s *Store) SetSecret(_ context.Context, v, id, value string) error {
	it, err := s.find(v, id)
	if err != nil {
		return err
	}
	for i := range it.Fields {
		if it.Fields[i].ID == vault.SecretFieldID {
			it.Fields[i].Value = value
			s.S.Writes++
			return nil
		}
	}
	return vault.ErrNotFound
}

func (s *Store) Delete(_ context.Context, v, id string) error {
	if _, err := s.find(v, id); err != nil {
		return err
	}
	s.S.Items[v] = slices.DeleteFunc(s.S.Items[v], func(it *Item) bool { return it.ID == id })
	s.S.Writes++
	return nil
}
