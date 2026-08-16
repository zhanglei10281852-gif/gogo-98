# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

排序键后面加 r 完全没有效果。sort -H -k 3nr shipments.tsv 给出的顺序是 7、35、120、120、120、1200，跟 -k 3n 一模一样，本来应该 1200 打头、7 收尾；-k 1r 也一样，还是 alpha、alpha、beta、delta、epsilon、gamma 这个升序。多键写法 -k 2,3nr 里第二个键的 r 同样无效，north 那三条依然按 120、120、120 的原顺序排。奇怪的是 explain -k 3nr 打出来的是 sort: column 3 (numeric, reversed)，也就是解析阶段确实认到了 reversed，只是排出来的顺序没有反过来。--check 也跟着一起错，把升序的输入判成已经按 3nr 有序。冒号写法 -k 3:n:r 的结果和 3nr 完全相同，所以不是写法解析的问题。我们靠 -k 3nr 出降序榜，现在拿到的是升序。请修复单个键上的反向修饰符不生效的问题，同时保持多键按给定顺序依次比较、lexical 与 numeric 与 version 与 length 四种模式、f 折叠大小写、数字里的千位逗号与前后空格、非数字排在数字之前、缺列视为空串、等值记录保持输入顺序的稳定性等既有行为不变，并保证全量测试通过。

## 含 Bug 版本

- 仓库：zhanglei10281852-gif/gogo-98
- 仓库地址：https://github.com/zhanglei10281852-gif/gogo-98.git
- parent SHA：b69a4ccf5113c87d613a41eb1785137710c78bcc

## 复现步骤

```bash
git clone -- https://github.com/zhanglei10281852-gif/gogo-98.git bug-repro
cd bug-repro
git checkout --detach b69a4ccf5113c87d613a41eb1785137710c78bcc
go test ./internal/sortkey -run "^TestReverseModifierOrdersOneKeyDownwards$" -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/sortkey -run "^TestReverseModifierOrdersOneKeyDownwards$" -count=1 -v
=== RUN   TestReverseModifierOrdersOneKeyDownwards
    reverse_test.go:16: Compare of 7 against 120 under 2nr = -1, want a positive result
--- FAIL: TestReverseModifierOrdersOneKeyDownwards (0.00s)
FAIL
FAIL	Cutlass/internal/sortkey	0.002s
FAIL

```

stderr：

```text
warning: internal/sortkey/reverse_test.go has type 100755, expected 100644
warning: internal/sortkey/reverse_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/sortkey -run "^TestReverseModifierOrdersOneKeyDownwards$" -count=1 -v
=== RUN   TestReverseModifierOrdersOneKeyDownwards
    reverse_test.go:16: Compare of 7 against 120 under 2nr = -1, want a positive result
--- FAIL: TestReverseModifierOrdersOneKeyDownwards (0.00s)
FAIL
FAIL	Cutlass/internal/sortkey	0.116s
FAIL

```

stderr：

```text
warning: internal/sortkey/reverse_test.go has type 100755, expected 100644
warning: internal/sortkey/reverse_test.go has type 100755, expected 100644

```

## 通过条件

在 2nr 这类规格下 Compare 对较小的数值返回正数，Sorted 给出降序结果，IsSorted 认可降序输入；sort -H -k 3nr 输出 1200 打头、7 收尾，-k 1r 给出逆字典序，-k 2,3nr 在同一个 region 内按数值降序，--check 对升序输入报 not ordered；lexical 与 numeric 与 version 与 length 四种模式、折叠大小写、千位逗号与空格、非数字与数字的相对位置、缺列视为空、等值记录的稳定顺序、Describe 与 Widest、冒号写法与紧凑写法等价、非法修饰符与非法列号被拒绝等既有行为不回归；定向测试、全量 go test ./... -count=1 与 go build ./... && go vet ./... 全部通过；校准与远端复跑均在 golang:1.22 linux/amd64 单架构完成。
