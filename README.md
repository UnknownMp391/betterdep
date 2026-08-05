# betterdep | 基于 map + Go 泛型的轻量依赖注入 (DI) 系统

轻量, 简单, 零第三方依赖

*内部就是一张 sync.Map, 仅此而已*

## 开始使用

``` sh
go get github.com/UnknownMp391/betterdep
```

要求 Go 1.18+(泛型)。

## 特性

### 创建依赖: Dependency[T]

用 `betterdep.Dependency[T]{Identifier, Resolver}` 描述一个依赖, 泛型参数 T 是依赖实例的类型。

`Resolver` 签名: `func(*DependencyManager) (T, func(), error)`, 第三个返回值是 dispose 函数, 可为 nil

``` go
type DB struct {
    dsn string
}

func (db *DB) Close() {
    fmt.Println("db closed")
}

// 无资源需要释放时, dispose 函数返回 nil
var ConfigProvider betterdep.Dependency[string] = betterdep.Dependency[string]{
    Identifier: "config",
    Resolver: func(dp *betterdep.DependencyManager) (string, func(), error) {
        return "app.db", nil, nil
    },
}

// 持有资源的依赖, 返回 dispose 函数, Dispose 时统一调用
var DBProvider betterdep.Dependency[*DB] = betterdep.Dependency[*DB]{
    Identifier: "db",
    Resolver: func(dp *betterdep.DependencyManager) (*DB, func(), error) {
        // Resolver 内部可以继续解析其他依赖, 实现依赖组合
        dsn, err := betterdep.Provide(dp, &ConfigProvider)
        if err != nil {
            return nil, nil, err
        }

        db := &DB{dsn: dsn}
        return db, func() { db.Close() }, nil
    },
}
```

### 解析依赖: Provide

`betterdep.Provide(manager, &dep)` 解析并缓存依赖, 同一个 Identifier 的 resolver 只会被调用一次。

- resolver 出错时, 原样返回该 error
- 缓存中的实例类型与 T 不一致时, 返回类型不匹配的 error

``` go
dp := betterdep.NewDependencyManager()
defer dp.Dispose()

calls := 0
var CounterProvider betterdep.Dependency[int] = betterdep.Dependency[int]{
    Identifier: "counter",
    Resolver: func(dp *betterdep.DependencyManager) (int, func(), error) {
        calls++
        return calls, nil, nil
    },
}

v1, err := betterdep.Provide(dp, &CounterProvider)
if err != nil {
    log.Fatal(err)
}

v2, _ := betterdep.Provide(dp, &CounterProvider) // 命中缓存, resolver 不再执行

fmt.Println(v1, v2) // 1 1
```

### 预注册与手动注册: PreRegister / Register

- `PreRegister`: 立即调用 resolver 解析并缓存依赖, 启动阶段提前暴露配置错误, resolver 出错时返回 error
- `Register`: 实例已构建好, 直接存入缓存, 不调用 resolver

``` go
type Config struct {
    DSN string
}

dp := betterdep.NewDependencyManager()
defer dp.Dispose()

// 预注册: 启动时提前解析, 尽早暴露错误
if err := betterdep.PreRegister(dp, DBProvider); err != nil {
    log.Fatal(err)
}

// 手动注册: 跳过 resolver, 直接使用已有实例
betterdep.Register(dp, betterdep.Dependency[Config]{
    Identifier: "app-config",
}, Config{DSN: "app.db"}, nil)
```

### 释放资源: Dispose

`Dispose` 按注册顺序调用所有 dispose 函数, 然后清空缓存与 dispose 列表, 管理器可复用。

``` go
disposed := 0

var ResProvider betterdep.Dependency[string] = betterdep.Dependency[string]{
    Identifier: "resource",
    Resolver: func(dp *betterdep.DependencyManager) (string, func(), error) {
        return "resource", func() { disposed++ }, nil
    },
}

dp := betterdep.NewDependencyManager()
if _, err := betterdep.Provide(dp, &ResProvider); err != nil {
    log.Fatal(err)
}

dp.Dispose() // 调用所有注册的 dispose 函数
fmt.Println(disposed) // 1
```

### 典型用法: 全局单例 vs 请求单例

- **全局单例**: 进程级 manager, 整个进程共享同一份依赖
- **请求单例**: 每个请求新建 manager, `defer Dispose` 在请求结束后自动释放

``` go
// 全局单例: 进程启动时创建一次
var global = betterdep.NewDependencyManager()

func GetDB() *DB {
    db, err := betterdep.Provide(global, &DBProvider)
    if err != nil {
        panic(err)
    }
    return db
}

// 请求单例: 每请求新建 manager, 请求结束统一释放
func handleRequest() {
    req := betterdep.NewDependencyManager()
    defer req.Dispose()

    cfg, err := betterdep.Provide(req, &ConfigProvider)
    if err != nil {
        log.Print(err)
        return
    }
    fmt.Println(cfg)
}
```

### 生产建议

- 依赖较多时, 启动阶段用 `PreRegister` 提前解析, 尽早暴露配置错误
- 持有资源(连接、文件、锁)的依赖务必返回 dispose 函数, 并确保 `Dispose` 一定会被调用(如 `defer`)
- 请求级作用域下, 每个请求都新建 manager 并 `defer Dispose()`, 避免资源泄漏
- 同一个 `Identifier` 在同一 manager 中只会被解析一次, 注意区分全局单例与请求单例的边界
