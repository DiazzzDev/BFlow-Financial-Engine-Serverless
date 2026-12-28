package users

import (
	"context"
	"errors"
	"testing"
)

func TestSyncRequiresCognitoEmail(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository, nil)
	if _, err := service.Sync(context.Background(), Identity{Subject: "sub"}, ""); !errors.Is(err, ErrEmailRequired) {
		t.Fatalf("Sync() error = %v, want ErrEmailRequired", err)
	}
	if repository.syncCalls != 0 {
		t.Fatalf("repository Sync called %d times, want 0", repository.syncCalls)
	}
}

func TestSyncBootstrapsResponseAfterRepositorySync(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository, nil)
	result, err := service.Sync(context.Background(), Identity{Subject: "sub", Email: "ada@example.test"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if repository.syncCalls != 1 || repository.responseCalls != 1 {
		t.Fatalf("repository calls sync=%d response=%d, want 1 each", repository.syncCalls, repository.responseCalls)
	}
	if result == nil {
		t.Fatal("Sync() returned nil response")
	}
}

func TestUpdateProfileValidatesAndNormalizesFields(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository, nil)
	email := "  person@example.test  "
	name := "Taylor"
	language := " en "
	_, err := service.UpdateProfile(context.Background(), "sub", ProfilePatch{Email: &email, Name: &name, Language: &language})
	if err != nil {
		t.Fatal(err)
	}
	if repository.patch.Email == nil || *repository.patch.Email != "person@example.test" {
		t.Fatalf("normalized email = %v", repository.patch.Email)
	}
	if repository.patch.Language == nil || *repository.patch.Language != "EN" {
		t.Fatalf("normalized language = %v", repository.patch.Language)
	}
}

func TestUpdateProfileRejectsInvalidValuesBeforeRepository(t *testing.T) {
	tests := []struct {
		name  string
		patch ProfilePatch
		want  error
	}{
		{name: "long name", patch: ProfilePatch{Name: pointer(repeat("x", 121))}, want: ErrProfileNameTooLong},
		{name: "invalid email", patch: ProfilePatch{Email: pointer("not-an-email")}, want: ErrProfileEmailInvalid},
		{name: "unsupported language", patch: ProfilePatch{Language: pointer("fr")}, want: ErrProfileLanguageInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{}
			service := NewService(repository, nil)
			if _, err := service.UpdateProfile(context.Background(), "sub", test.patch); !errors.Is(err, test.want) {
				t.Fatalf("UpdateProfile() error = %v, want %v", err, test.want)
			}
			if repository.updateCalls != 0 {
				t.Fatalf("repository UpdateProfile called %d times, want 0", repository.updateCalls)
			}
		})
	}
}

type fakeRepository struct {
	syncCalls     int
	responseCalls int
	updateCalls   int
	patch         ProfilePatch
}

func (repository *fakeRepository) Sync(_ context.Context, _ Identity) (string, bool, error) {
	repository.syncCalls++
	return "user-id", true, nil
}

func (repository *fakeRepository) SyncResponse(context.Context, string, bool) (any, error) {
	repository.responseCalls++
	return SyncResponse{}, nil
}

func (*fakeRepository) Profile(context.Context, string, bool) (Profile, error) {
	return Profile{}, nil
}

func (repository *fakeRepository) UpdateProfile(_ context.Context, _ string, patch ProfilePatch) (Profile, error) {
	repository.updateCalls++
	repository.patch = patch
	return Profile{}, nil
}

func pointer(value string) *string { return &value }

func repeat(value string, count int) string {
	result := ""
	for range count {
		result += value
	}
	return result
}
