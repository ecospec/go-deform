# go-deform 性能评测

本文的数字全部可以复现：

```bash
./benchmarks/run.sh                       # 横向竞品 + 优化前后对比，COUNT=10
COUNT=20 ./benchmarks/run.sh              # 更窄的置信区间
SKIP_COMPETITORS=1 ./benchmarks/run.sh    # 只跑 go-deform 优化前后对比
```

- 不需要数据库。所有库都通过 `database/sql` 访问内存假驱动 [`benchmarks/fakedb`](benchmarks/fakedb/fakedb.go)，它对任何查询返回同样的确定性结果集。因此差异只来自库本身：构建 SQL、处理参数、映射行。接真实数据库时，网络和服务端耗时对所有库是等量叠加的。
- 竞品评测是独立 Go 模块 [`benchmarks/`](benchmarks)，核心库仍保持零第三方依赖。
- 原始数据与 benchstat 输出位于 [`benchmarks/results/`](benchmarks/results)。

## 测试环境

| 项 | 值 |
|---|---|
| CPU | Apple M1 Max（10 核） |
| Go | go1.27.4 darwin/arm64 |
| 样本 | 每项 `-count 10`，benchstat 报告中位数 ± 95% 置信区间 |
| 竞品版本 | squirrel v1.5.4、goqu v9.27.0、go-jet v2.16.1、gorm v1.31.1 + driver/postgres、bun v1.3.0、sqlx v1.4.0（以 [`benchmarks/go.mod`](benchmarks/go.mod) 为准） |

> [!NOTE]
> 笔记本环境下单次运行有 ±5–15% 的漂移。下面的结论只采用 benchstat 判定为显著（p < 0.05）的差异。

## 1. 横向竞品对比

### 1.1 查询构建：每次迭代新建查询并渲染成 SQL

每次迭代都用新参数从头构建查询，并渲染出 SQL 文本（以及能分离的绑定参数）。这就是一个请求处理函数每次查询要付出的代价。可复用对象（方言、`*gorm.DB`、`*bun.DB`）只创建一次。四种查询形状对所有库都相同，`go test -run TestBuildOutputs -v ./benchmarks` 会打印各库生成的 SQL，可以核对是否等价。

单位为 ns/op，越小越好。括号内是相对 deform 的倍数。

| 场景 | **deform** | bun | gorm (DryRun) | goqu | jet | squirrel |
|---|---:|---:|---:|---:|---:|---:|
| SelectSimple | **799** | 1017 (1.3×) | 2420 (3.0×) | 2539 (3.2×) | 2777 (3.5×) | 4500 (5.6×) |
| SelectComplex | 1598 | **1330 (0.83×)** | 5014 (3.1×) | 5948 (3.7×) | 6843 (4.3×) | 9283 (5.8×) |
| Insert | 718 | **573 (0.80×)** | 2201 (3.1×) | 1465 (2.0×) | 1370 (1.9×) | 2612 (3.6×) |
| Update | **611** | 641 (1.05×) | 2345 (3.8×) | 1893 (3.1×) | 1531 (2.5×) | 3114 (5.1×) |

内存分配次数（allocs/op）：

| 场景 | **deform** | bun | gorm | goqu | jet | squirrel |
|---|---:|---:|---:|---:|---:|---:|
| SelectSimple | **14** | 22 | 62 | 97 | 69 | 89 |
| SelectComplex | **25** | **25** | 114 | 260 | 173 | 170 |
| Insert | 17 | **11** | 39 | 58 | 40 | 54 |
| Update | **15** | 16 | 43 | 72 | 46 | 67 |

结论：
- deform 比 squirrel、goqu、jet、gorm 快约 2–6 倍，分配次数少 2–10 倍。
- bun 和 deform 处在同一档：SelectSimple 和 Update 上 deform 更快，SelectComplex 和 Insert 上 bun 更快。原因之一是 bun 把参数直接插值进 SQL 文本，不生成占位符，也不返回参数切片。它的输出见 `TestBuildOutputs`，和其它库并不完全对等。

### 1.2 端到端查询：构建、执行、把全部行映射到结构体切片

查询为 `SELECT id, name, balance FROM auth.users WHERE balance > ?`。fakedb 分别返回 1 行和 1000 行。`database/sql` 列是手写 `rows.Scan`，作为所有库的下限参照。sqlx 和手写版本使用预先写好的 SQL 字符串，不需要构建查询；其它库每次迭代都要构建查询。

| 场景 | database/sql（手写） | sqlx | **deform** | bun | goqu | gorm | jet |
|---|---:|---:|---:|---:|---:|---:|---:|
| 1 行 | 485 ns | 854 ns | **1.41 µs** | 2.14 µs | 2.86 µs | 3.62 µs | 5.49 µs |
| 1000 行 | 108 µs | 206 µs | **128 µs** | 199 µs | 463 µs | 393 µs | 808 µs |
| 1000 行 allocs | 1761 | 3766 | **1777** | 2773 | 7827 | 6805 | 10860 |

结论：
- 读 1000 行时，deform 比手写 `database/sql` 只多约 19%，分配次数几乎相同（1777 对 1761）。它比 sqlx、bun 快约 1.6 倍，比 gorm、goqu 快 3–3.6 倍，比 jet 快约 6 倍。原因是 deform 的行映射复用一组带类型的扫描槽位，没有反射。
- 读单行时，主要开销变成构建查询（约 0.8 µs）。deform 仍是所有带查询构建器的库里最快的，但比预写 SQL 的 sqlx 慢。

## 2. go-deform 优化前后对比

- **基线**：`4243831`，即优化开始前的最后一个提交。
- **对照**：当前分支。

公开 API 没有变，所以同一份 [`bench_test.go`](bench_test.go) 能同时在两个版本上编译，两边跑的是完全相同的基准代码。`run.sh` 把两边的测试二进制交替运行，消除热漂移。

| 基准 | 优化前 | 优化后 | 变化 | allocs 前 → 后 |
|---|---:|---:|---:|---:|
| SelectBuild_Simple（复用查询对象，只编译） | 656 ns | 354 ns | **−46%（1.85×）** | 6 → 2 |
| SelectBuild_ComplexCTELateral | 2.02 µs | 1.32 µs | **−34%（1.52×）** | 15 → 3 |
| SelectConstructAndBuild_Simple（新建 + 编译，真实请求路径） | 1.27 µs | 0.80 µs | **−37%（1.59×）** | 32 → 14 |
| InsertConstructAndBuild | 949 ns | 688 ns | **−28%（1.38×）** | 28 → 17 |
| UpdateConstructAndBuild | 880 ns | 606 ns | **−31%（1.45×）** | 26 → 15 |
| SelectScan_1000Rows | 28.9 µs | 30.0 µs | 无显著差异（p=0.09） | 24 → 21 |
| SelectIter_1000Rows | 20.5 µs | 21.6 µs | +5%（约 1 ns/行） | 13 → 10 |
| HandWrittenScan_1000Rows（对照组，不经过 deform） | 40.4 µs | 39.3 µs | 无显著差异 | 2012 → 2012 |

> [!NOTE]
> 数据来自 [`results/self.benchstat.txt`](benchmarks/results/self.benchstat.txt)，两边交替运行各 10 轮。行扫描路径在优化前就已经接近下限：每行只做一次 `rows.Scan`，并复用扫描槽位。这次优化集中在构建和编译路径。`SelectIter` 慢了 5%，折合约每行 1 ns；另一轮交替测试中两边差异不显著（p=0.44）。它可能来自读取循环被抽成泛型共享函数 `scanRows` 后的代码布局变化，在笔记本噪声下暂时无法确认。

### 2.1 关于"提升 100 倍"

**这次没有做到 100 倍，现实中也做不到。** 而且有一种能"刷"出 100 倍的手段，这次刻意没有采用。

- 优化后，简单查询的编译只剩 2 次堆分配：最终的 SQL `string` 一次、调用方持有的参数切片一次，约 350 ns。要快 100 倍就得降到约 3.5 ns，比一次堆分配还便宜。这在物理上不可能。
- 扫描 1000 行时，deform 已经和手写 `database/sql` 处在同一量级（1.19×），没有百倍的空间。
- 唯一能让微基准数字暴涨的办法，是对不可变查询缓存编译好的 SQL：`SelectBuild_*` 基准反复编译同一个查询对象，缓存命中后只需几纳秒。但真实请求每次都会用新参数构建新查询，这种缓存对真实负载没有任何收益，只会让评测失真。所以这次没有采用，竞品评测也统一使用"每次新建查询"的口径。
- 接真实数据库时，单次查询的往返是 0.1–1 ms 量级，构建器的 0.3–1 µs 只占 0.1–1%。构建器再快 100 倍，对端到端延迟的影响也小于 1%。真正能产生数量级差异的是 SQL 本身、索引、连接池和批量化。

## 3. 优化内容

| 优化 | 效果 |
|---|---|
| `ast.Writer` 的表作用域从 `map` + `maps.Clone` 改为可截断的切片栈；`PushScope` 不再返回闭包 | 每条 SELECT 少 2–3 次分配 |
| 参数在池化的暂存切片里累积，最后一次性按精确长度拷贝给调用方 | 参数切片从多次扩容变为 1 次分配，且仍不与池共享 |
| 比较、算术、排序、`IN`、`ILIKE`、`IS DISTINCT FROM` 等直接传底层 `ast.Node`，不再把 `ScalarExpr` 装箱成接口；渲染期不再临时创建 `compare` 闭包 | 构建期和编译期各少若干分配 |
| `And`/`Or` 在 0 或 1 个有效条件时不分配切片 | `Where` 少 1–2 次分配 |
| 投影规划的列和扫描槽工厂改用内联缓冲（≤8 列只分配 1 次）；工厂改为零大小类型，不再捕获泛型字典 | `Select` 少约 8 次分配 |
| 连续引用同一张表的列时，复用已渲染的表限定前缀（作用域变化时失效） | 编译再快约 6–10% |
| 引号转义改为 `IndexByte` 循环，不再调用 `strings.ReplaceAll` | 减少标识符写入开销 |
| 单行 `INSERT` 用独立的 `values` 字段，不再每次 `Set` 都重建 `[][]ast.Node` | 每个 `Set` 少 1 次分配 |
