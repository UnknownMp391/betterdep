package betterdep

import (
	"errors"
	"testing"
)

func TestProvideResolvesAndCaches(t *testing.T) {
	dp := NewDependencyManager()

	calls := 0
	dep := Dependency[string]{
		Identifier: "greeting",
		Resolver: func(dm *DependencyManager) (string, func(), error) {
			calls++
			return "hello", nil, nil
		},
	}

	v1, err := Provide(dp, &dep)
	if err != nil {
		t.Fatalf("first Provide returned error: %v", err)
	}
	if v1 != "hello" {
		t.Fatalf("first Provide got %q, want %q", v1, "hello")
	}

	v2, err := Provide(dp, &dep)
	if err != nil {
		t.Fatalf("second Provide returned error: %v", err)
	}
	if v2 != "hello" {
		t.Fatalf("second Provide got %q, want %q", v2, "hello")
	}

	if calls != 1 {
		t.Fatalf("resolver called %d times, want 1 (second Provide should hit cache)", calls)
	}
}

func TestProvideReturnsResolverError(t *testing.T) {
	dp := NewDependencyManager()

	wantErr := errors.New("resolver failed")
	dep := Dependency[int]{
		Identifier: "broken",
		Resolver: func(dm *DependencyManager) (int, func(), error) {
			return 0, nil, wantErr
		},
	}

	_, err := Provide(dp, &dep)
	if err == nil {
		t.Fatal("Provide returned nil error, want resolver error")
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("Provide error = %v, want %v", err, wantErr)
	}
}

func TestPreRegisterReturnsResolverError(t *testing.T) {
	dp := NewDependencyManager()

	wantErr := errors.New("resolver failed")
	dep := Dependency[any]{
		Identifier: "broken",
		Resolver: func(dm *DependencyManager) (any, func(), error) {
			return nil, nil, wantErr
		},
	}

	err := dp.PreRegister(dep)
	if err == nil {
		t.Fatal("PreRegister returned nil error, want resolver error")
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("PreRegister error = %v, want %v", err, wantErr)
	}
}

func TestProvideTypeMismatchReturnsError(t *testing.T) {
	dp := NewDependencyManager()

	// Register an int under the identifier, then try to Provide it as a string.
	intDep := Dependency[int]{
		Identifier: "value",
		Resolver: func(dm *DependencyManager) (int, func(), error) {
			return 42, nil, nil
		},
	}
	v, err := Provide(dp, &intDep)
	if err != nil {
		t.Fatalf("Provide int returned error: %v", err)
	}
	if v != 42 {
		t.Fatalf("Provide int got %d, want 42", v)
	}

	stringDep := Dependency[string]{
		Identifier: "value",
		Resolver: func(dm *DependencyManager) (string, func(), error) {
			return "not used", nil, nil
		},
	}

	_, err = Provide(dp, &stringDep)
	if err == nil {
		t.Fatal("Provide with mismatched type returned nil error, want type mismatch error")
	}
}

func TestDisposeCallsRegisteredDisposeFuncs(t *testing.T) {
	dp := NewDependencyManager()

	disposed := 0
	disposeFn := func() {
		disposed++
	}

	dep := Dependency[string]{
		Identifier: "resource",
		Resolver: func(dm *DependencyManager) (string, func(), error) {
			return "resource", disposeFn, nil
		},
	}

	if _, err := Provide(dp, &dep); err != nil {
		t.Fatalf("Provide returned error: %v", err)
	}
	if err := dp.PreRegister(Dependency[any]{
		Identifier: "other",
		Resolver: func(dm *DependencyManager) (any, func(), error) {
			return "other", disposeFn, nil
		},
	}); err != nil {
		t.Fatalf("PreRegister returned error: %v", err)
	}

	dp.Dispose()

	if disposed != 2 {
		t.Fatalf("dispose called %d times, want 2", disposed)
	}
}
