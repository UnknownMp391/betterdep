// Package betterdep 是一个基于 map 与 Go 泛型实现的轻量依赖注入 (DI) 系统。
//
// 它支持全局单例与请求级作用域两种典型用法, 并通过 Dispose 机制统一释放
// 依赖持有的资源。泛型 API(Provide[T]、PreRegister[T]、Register[T])
// 保证类型安全; 对应的非泛型方法内部使用 any 实现。
package betterdep

import (
	"fmt"
	"sync"
)

// Dependency 描述一个依赖。
//
// 泛型参数 T 是依赖实例的类型。Resolver 负责创建实例, 并可选地返回一个
// dispose 函数, 供 DependencyManager.Dispose 在释放阶段统一调用。
type Dependency[T any] struct {
	// Identifier 是依赖在管理器中的唯一标识。
	//
	// Provide / PreRegister / Register 均以 Identifier 为准进行缓存与查找,
	// 相同 Identifier 的依赖在同一个 DependencyManager 中只会被解析一次。
	Identifier string

	// Resolver 创建依赖实例。
	//
	// 签名: func(*DependencyManager) (T, func(), error)。
	// 第一个返回值是依赖实例; 第二个返回值是 dispose 函数, 可为 nil;
	// 第三个返回值是错误, 非 nil 时上层调用会原样返回该错误。
	// Resolver 内部可以通过 Provide 继续解析其他依赖, 实现依赖组合。
	Resolver func(*DependencyManager) (T, func(), error)
}

// DependencyManager 管理一组依赖: 缓存已解析的实例, 并收集 dispose 函数。
//
// 每次调用 NewDependencyManager 创建一个独立的作用域, 互不共享缓存。
type DependencyManager struct {
	// Cache 存储已解析的依赖实例, 以依赖的 Identifier 为 key。
	Cache sync.Map

	// DisposeFuncs 按注册顺序保存所有 dispose 函数, Dispose 时依次调用。
	DisposeFuncs []func()
}

// NewDependencyManager 创建一个空的依赖管理器。
//
// 典型用法: 进程级 manager 提供全局单例, 或每个请求新建 manager 配合
// defer Dispose 提供请求级单例。
func NewDependencyManager() *DependencyManager {
	return &DependencyManager{
		Cache: sync.Map{},
	}
}

// Dispose 依次调用所有已注册的 dispose 函数, 然后清空缓存与 dispose 列表。
//
// 调用后管理器回到空状态, 可以继续复用。nil 的 dispose 函数会被安全跳过。
func (dp *DependencyManager) Dispose() {
	for _, dispose := range dp.DisposeFuncs {
		if dispose != nil {
			dispose()
		}
	}

	dp.DisposeFuncs = nil

	dp.Cache = sync.Map{}
}

// PreRegister 立即解析并缓存一个依赖(非泛型版本, 内部使用 any 实现)。
//
// dep 的 Resolver 会被立刻调用一次: 成功则缓存实例并登记 dispose 函数;
// 失败则返回 Resolver 的错误, 且不缓存任何内容。已缓存的 Identifier
// 不会被重复解析。
//
// 需要类型安全的版本请使用包级函数 PreRegister[T]。
func (dp *DependencyManager) PreRegister(dep Dependency[any]) error {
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

// Register 直接缓存一个已构建好的实例(非泛型版本, 内部使用 any 实现)。
//
// 不调用 Resolver。仅当 Identifier 尚未被缓存时才写入, 已存在的
// Identifier 会被忽略。dispose 可为 nil。
//
// 需要类型安全的版本请使用包级函数 Register[T]。
func (dp *DependencyManager) Register(dep Dependency[any], instance any, dispose func()) {
	if _, exists := dp.Cache.Load(dep.Identifier); !exists {
		dp.Cache.Store(dep.Identifier, instance)
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}
}

// Provide 解析并缓存一个依赖(非泛型版本, 内部使用 any 实现)。
//
// 命中缓存时直接返回缓存实例; 否则调用 Resolver: 出错则原样返回错误,
// 成功则缓存实例(并登记非 nil 的 dispose 函数)后返回。返回值类型为
// any, 需要调用方自行断言。
//
// 需要类型安全的版本请使用包级函数 Provide[T]。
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

// Provide 解析并缓存一个类型安全的依赖。
//
// 内部委托给非泛型版本 DependencyManager.Provide, 并对结果做类型断言:
//   - Resolver 返回 error 时, 原样返回该 error;
//   - 缓存中实例的实际类型与 T 不一致时, 返回类型不匹配的 error。
//
// 同一 Identifier 在同一 manager 中只会被解析一次, 后续调用直接命中缓存。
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

	if v, ok := instance.(T); ok {
		return v, nil
	}

	var zero T
	return zero, fmt.Errorf("betterdep: dependency %q type mismatch: got %T, want %T", dep.Identifier, instance, zero)
}

// PreRegister 立即解析并缓存一个类型安全的依赖。
//
// 与 DependencyManager.PreRegister 行为一致, 但依赖类型由泛型参数 T
// 保证, 缓存结果与后续 Provide[T] 的类型保持一致。Resolver 出错时
// 返回该错误, 且不缓存任何内容。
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

// Register 直接缓存一个已构建好的类型安全实例。
//
// 与 DependencyManager.Register 行为一致, 但实例类型由泛型参数 T
// 保证, 缓存结果与后续 Provide[T] 的类型保持一致。不调用 Resolver,
// 已存在的 Identifier 会被忽略。dispose 可为 nil。
func Register[T any](dp *DependencyManager, dep Dependency[T], instance T, dispose func()) {
	if _, exists := dp.Cache.Load(dep.Identifier); !exists {
		dp.Cache.Store(dep.Identifier, instance)
		dp.DisposeFuncs = append(dp.DisposeFuncs, dispose)
	}
}
