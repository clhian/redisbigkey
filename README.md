# Redis Big Key Analyzer

一个用于安全扫描 Redis Big Key、内存分布和不过期 key 风险的 Go CLI 工具。

工具使用 `SCAN` 分批遍历 key，不使用 `KEYS`；对每个 key 通过 pipeline 查询 `TYPE`、`MEMORY USAGE`、`TTL`，输出终端摘要、CSV 明细和 Markdown 治理报告。

## 功能

- 识别 Top N 大 key。
- 统计 Redis 类型维度的 key 数、内存占用、不过期数量。
- 统计 key 前缀维度的 key 数、内存占用、不过期比例。
- 检查单 key、前缀内存、类型/前缀不过期比例风险。
- 扫描过程中实时输出已扫描 key 数，适合百万级 key 长时间运行。
- 输出 CSV 和 Markdown 报告，便于后续分析和推动治理。

## 环境要求

- Go 1.25 或更高版本。
- Redis 支持 `MEMORY USAGE` 命令。
- 当前版本面向单机/主从 Redis；Redis Cluster 暂未做 slot/master 自动遍历。

## 构建

```bash
go build -o redisbigkey .
```

也可以直接运行：

```bash
go run . --help
```

## 快速开始

建议线上首次运行使用较保守参数，并优先连接只读从库：

```bash
./redisbigkey \
  --addr '127.0.0.1:6379' \
  --password 'your_password' \
  --db 0 \
  --scan-count 500 \
  --pipeline-size 100 \
  --sleep-ms 20 \
  --top 100 \
  --prefix-depth 2 \
  --csv-dir ./reports
```

运行过程中会看到类似进度：

```text
扫描中: scanned=12345 stat=12300 deleted=20 errors=25 cursor=998877
```

字段含义：

- `scanned`：已经处理过的 key 数量。
- `stat`：成功统计类型、内存、TTL 的 key 数量。
- `deleted`：SCAN 后又被删除的 key 数量。
- `errors`：单 key 查询失败数量。
- `cursor`：Redis SCAN 游标，等于 `0` 表示扫描完成。

## 参数说明

| 参数 | 默认值 | 说明 |
| --- | ---: | --- |
| `--addr` | `127.0.0.1:6379` | Redis 地址。 |
| `--password` | 空 | Redis 密码。 |
| `--db` | `0` | Redis DB。 |
| `--scan-count` | `1000` | 每次 `SCAN` 的 COUNT 建议值。 |
| `--pipeline-size` | `200` | 每批 pipeline 查询的 key 数。 |
| `--sleep-ms` | `10` | 每轮 SCAN 后暂停毫秒数，用于降低线上压力。 |
| `--top` | `100` | 保留 Top N 大 key。 |
| `--prefix-depth` | `2` | 按 `:` 分隔后的前缀聚合层级。 |
| `--csv-dir` | `./reports` | 报告输出目录。 |
| `--big-key-bytes` | `1048576` | 单 key 超过该字节数标记为 Big Key 高风险。 |
| `--prefix-bytes` | `1073741824` | 单前缀总内存超过该字节数标记为高风险。 |
| `--no-expire-ratio` | `0.8` | 类型或前缀不过期比例达到该值标记为中风险。 |
| `--markdown` | `true` | 是否生成 Markdown 治理报告。 |

## 输出文件

默认输出到 `./reports`：

- `top_keys.csv`：Top 大 key 明细。
- `type_summary.csv`：按 Redis 类型聚合。
- `prefix_summary.csv`：按 key 前缀聚合。
- `report.md`：治理报告，包含扫描概览、风险摘要、Top 大 key、Top 前缀、类型分布和治理建议。

`top_keys.csv` 字段：

```text
key,type,bytes,ttl_seconds,expire_status
```

`type_summary.csv` 和 `prefix_summary.csv` 字段：

```text
name,count,bytes,no_expire_count
```

## 风险规则

当前内置风险分为：

| 风险类型 | 等级 | 触发条件 |
| --- | --- | --- |
| `big_key` | `high` | 单 key 内存大于等于 `--big-key-bytes`。 |
| `prefix_memory` | `high` | 单前缀总内存大于等于 `--prefix-bytes`。 |
| `prefix_no_expire` | `medium` | 单前缀不过期比例大于等于 `--no-expire-ratio`。 |
| `type_no_expire` | `medium` | 单 Redis 类型不过期比例大于等于 `--no-expire-ratio`。 |

阈值只是治理起点，不同业务可以按自身标准覆盖。例如把 Big Key 阈值调到 512 KiB：

```bash
./redisbigkey --big-key-bytes 524288
```

## 线上运行建议

- 优先连接只读从库，避免扫描影响主库写入延迟。
- 首次运行使用较小参数，例如 `--scan-count 500 --pipeline-size 100 --sleep-ms 20`。
- 运行期间观察 Redis CPU、延迟和慢日志。
- 如果实例 key 数很多，可以先按业务低峰期运行。
- 不建议在未知云厂商代理能力时直接高频扫描，先确认代理支持 `SCAN`、`MEMORY USAGE`、`TTL`。

## 前缀聚合规则

前缀默认按 `:` 切分。

例如：

```text
user:profile:10001
user:profile:10002
```

当 `--prefix-depth=2` 时，会聚合为：

```text
user:profile
```

如果 key 不包含 `:`，或层级不足，则使用完整 key 作为前缀。

## 测试

```bash
go test ./...
```

## 当前限制

- 不自动遍历 Redis Cluster 的所有 master 节点。
- 不分析集合内部元素大小或采样元素内容。
- 不支持断点续扫。
- `MEMORY USAGE` 统计的是 Redis 对该 key 的近似内存使用，适合治理排查，不等同于业务 value 原始大小。
