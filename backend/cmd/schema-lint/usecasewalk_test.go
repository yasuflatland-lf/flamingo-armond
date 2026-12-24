package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestUsecaseWalk(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("testdata", "usecasewalk")
	all, err := UsecaseWalk(dir)
	if err != nil {
		t.Fatalf("UsecaseWalk(%q): unexpected error: %v", dir, err)
	}

	want := map[string][]UsecaseMethod{
		"emits-validation.go":                      {{ReceiverType: "*cardUsecase", Method: "Create", EmitsTypedError: true}},
		"emits-forbidden.go":                       {{ReceiverType: "*adminRoleUsecase", Method: "Delete", EmitsTypedError: true}},
		"emits-unauth.go":                          {{ReceiverType: "*userUsecase", Method: "Me", EmitsTypedError: true}},
		"no-emit.go":                               {{ReceiverType: "*learnUsecase", Method: "NextDueCards"}},
		"no-emit-unrelated-ucerr-call.go":          {{ReceiverType: "*reportUsecase", Method: "Generate"}},
		"no-emit-foreign-package-newvalidation.go": {{ReceiverType: "*auditUsecase", Method: "Save"}},
	}
	for file, methods := range want {
		for i := range methods {
			methods[i].File = file
		}
	}
	got := make(map[string][]UsecaseMethod)
	for _, m := range all {
		got[m.File] = append(got[m.File], m)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("UsecaseWalk (-want +got):\n%s", diff)
	}
}

func TestUsecaseWalkNonExistentDir(t *testing.T) {
	t.Parallel()
	_, err := UsecaseWalk("nonexistent")
	if err == nil {
		t.Fatal("UsecaseWalk: expected error for non-existent directory, got nil")
	}
	if !strings.Contains(err.Error(), "usecasewalk: usecase dir") {
		t.Errorf("UsecaseWalk: error %q does not contain expected layer prefix", err.Error())
	}
}

func TestUsecaseWalkEmptyDir(t *testing.T) {
	t.Parallel()

	emptyDir := t.TempDir()
	_, err := UsecaseWalk(emptyDir)
	if err == nil {
		t.Fatal("UsecaseWalk: expected error for empty directory, got nil")
	}
	if !strings.Contains(err.Error(), "no Go packages found") {
		t.Errorf("UsecaseWalk: error %q does not contain expected substring", err.Error())
	}
}
