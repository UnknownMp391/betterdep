package betterdep

import "sync"

type Dependency[T any] struct {
	Identifier string
	Resolver   func(*DependencyManager) (T, func(), error)
}

type DependencyManager struct {
	Cache        sync.Map
	DisposeFuncs []func()
}

func NewDependencyManager() *DependencyManager {
	return &DependencyManager{
		Cache: sync.Map{},
	}
}

func (dp *DependencyManager) Dispose() {
	for _, dispose := range dp.DisposeFuncs {
		if dispose != nil {
			dispose()
		}
	}

	dp.DisposeFuncs = nil

	dp.Cache = sync.Map{}
}

func (dp *DependencyManager) PreRegister(dep Dependency[any]) {
	if _, exists := dp.Cache.Load(dep.Identifier); !exists {
		instance, dispose, err := dep.Resolver(dp)
		if err != nil {
			panic(err)
		}

		dp.Cache.Store(dep.Identifier, instance)
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}
}

func (dp *DependencyManager) Register(dep Dependency[any], instance any, dispose func()) {
	if _, exists := dp.Cache.Load(dep.Identifier); !exists {
		dp.Cache.Store(dep.Identifier, instance)
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}
}

func (dp *DependencyManager) Provide(dep *Dependency[any]) (any, error) {
	if cached, ok := dp.Cache.Load(dep.Identifier); ok {
		return cached, nil
	}

	instance, dispose, err := dep.Resolver(dp)
	if err != nil {
		var zero any
		return zero, err
	}

	if dispose != nil {
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}

	dp.Cache.Store(dep.Identifier, instance)

	return instance, nil
}

func Provide[T any](dp *DependencyManager, dep *Dependency[T]) (T, error) {
	instance, err := dp.Provide(&Dependency[any]{
		Identifier: dep.Identifier,
		Resolver: func(dm *DependencyManager) (any, func(), error) {
			return dep.Resolver(dm)
		},
	})
	if err != nil {
		var zero T
		return zero, err
	}

	return instance.(T), nil
}

func PreRegister[T any](dp *DependencyManager, dep Dependency[T]) error {
	if _, exists := dp.Cache.Load(dep.Identifier); !exists {
		instance, dispose, err := dep.Resolver(dp)
		if err != nil {
			return err
		}
		dp.Cache.Store(dep.Identifier, instance)
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}
	return nil
}

func Register[T any](dp *DependencyManager, dep Dependency[T], instance T, dispose func()) {
	if _, exists := dp.Cache.Load(dep.Identifier); !exists {
		dp.Cache.Store(dep.Identifier, instance)
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}
}
