# minivm

[![CI](https://github.com/siyul-park/minivm/actions/workflows/ci.yml/badge.svg)](https://github.com/siyul-park/minivm/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/siyul-park/minivm/branch/main/graph/badge.svg)](https://codecov.io/gh/siyul-park/minivm)
[![Go Reference](https://pkg.go.dev/badge/github.com/siyul-park/minivm.svg)](https://pkg.go.dev/github.com/siyul-park/minivm)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

[English](README.md) · **한국어**

## Go에 내장하는 작은 바이트코드 VM

Go 안에서 동적 로직을 실행합니다. 자원 한도와 타입이 지정된 호스트 호출을 직접 정할 수 있고, 인터프리터가 의미론(semantics)의 기준입니다.

- **제한된 실행** — stack, heap, frame 깊이, fuel, hook, context.
- **Go 연동** — Go 값과 함수를 양방향으로 변환하고, 자주 호출되는 곳에는 타입이 지정된 `HostFunction` 경로를 씁니다.
- **Native tier** — 기본으로 켜져 있는 ARM64·Windows x86-64 실행. 처리하지 못하면 인터프리터가 이어받습니다.

```bash
go get github.com/siyul-park/minivm
```

> Go 1.27.5 이상이 필요합니다. VM 코어는 Go 표준 라이브러리만 사용합니다.

## 빠른 시작

`6 × 7`을 계산하는 바이트코드 프로그램을 만들어 실행합니다.

```go
prog, err := program.NewBuilder().
    Emit(instr.I32_CONST, 6).
    Emit(instr.I32_CONST, 7).
    Emit(instr.I32_MUL).
    Build()
if err != nil {
    log.Fatal(err)
}

vm, err := interp.New(prog) // verifies prog before it can run
if err != nil {
    log.Fatal(err)
}
defer vm.Close()

if err := vm.Run(context.Background()); err != nil {
    log.Fatal(err)
}

result, err := vm.Pop()
if err != nil {
    log.Fatal(err)
}
fmt.Println(result) // 42
```

minivm의 실행 모델은 숨기는 것이 없습니다. 바이트코드를 넣으면 검증된 런타임이 실행하고, 타입이 있는 값이 나옵니다. fuel과 heap은 기본적으로 무제한이므로, 신뢰할 수 없는 바이트코드에는 `interp.WithFuel`과 `interp.WithHeapLimit`를 설정하고 취소 가능한 context를 넘기세요. 여기 있는 모든 예제의 실행 가능한 버전은 [`interp/example_test.go`](interp/example_test.go)에 있습니다.

## 왜 minivm인가

| 기능 | 얻는 것 |
|---|---|
| 내장형 런타임 | 일급 함수, local, global, closure, ref, 문자열, 배열, 구조체, map, continuation, 구조화된 error |
| 호스트 연동 | 타입이 지정된 `HostFunction` 호출, 그리고 일반 Go 값을 위한 `Marshal`과 `Unmarshal` |
| 자원 제어 | stack, heap, frame, fuel, context, hook, debugger 제어 |
| 계층형 실행 | stack code, register code, 그리고 계속 뜨거운 코드를 위한 native code |
| 안전한 실행 허용 | 실행 전 정적 바이트코드 검증 |

### 어디에 쓰나

- 호스트 정책 안에서 사용자가 정의한 동작을 실행하는 **스크립팅 엔진**
- 재배포 없이 런타임의 결정을 바꾸는 **룰 엔진**
- 작은 실행 계층이 필요한 **DSL 런타임**
- 확장 로직을 호스트 애플리케이션과 분리하는 **플러그인 시스템**

## 바이트코드에서 Go 호출

`Marshal`은 일반 Go 함수를 VM 함수로 바꿉니다. 첫 파라미터가 `context.Context`이면 실행 중인 context를 받고, 마지막 `error` 결과는 VM error가 됩니다.

```go
add := func(ctx context.Context, a, b int64) (int64, error) { return a + b, nil }
typ := &types.FunctionType{
    Params:  []types.Type{types.TypeI64(), types.TypeI64()},
    Returns: []types.Type{types.TypeI64()},
}
prog, err := program.NewBuilder().
    Globals(typ).
    Emit(instr.I64_CONST, 2).
    Emit(instr.I64_CONST, 3).
    Emit(instr.GLOBAL_GET, 0).
    Emit(instr.CALL).
    Build()
if err != nil {
    log.Fatal(err)
}

vm, err := interp.New(prog)
if err != nil {
    log.Fatal(err)
}
defer vm.Close()

fn, err := vm.Marshal(add)
if err != nil {
    log.Fatal(err)
}
addr, err := vm.Alloc(fn) // the caller owns this reference
if err != nil {
    log.Fatal(err)
}
if err := vm.SetGlobal(0, types.BoxRef(addr)); err != nil { // the global takes it
    log.Fatal(err)
}
if err := vm.Run(context.Background()); err != nil {
    log.Fatal(err)
}
result, err := vm.Pop()
if err != nil {
    log.Fatal(err)
}
fmt.Println(result) // 5
```

자주 호출되는 곳에는 `interp.NewHostFunction`을 쓰세요. 리플렉션 없이 `[]types.Boxed`인 `params`를 받아 `results`를 직접 채웁니다.

## Go에서 바이트코드 호출

`Unmarshal`은 VM 함수를 타입이 지정된 Go 함수로 바꿉니다.

```go
ctx := context.Background()

// addr holds a VM function; see ExampleRegistry_Unmarshal in interp/example_test.go for the full setup.
var inc func(context.Context, int64) (int64, error)
if err := vm.Unmarshal(types.BoxRef(addr), &inc); err != nil {
    log.Fatal(err)
}
n, err := inc(ctx, 41)
if err != nil {
    log.Fatal(err)
}
fmt.Println(n) // 42
```

함수 타입에는 마지막 결과로 `error`를 선언하세요. 선언하지 않으면 호출이 실패할 때 panic이 발생합니다. 변환 표, API별 소유권, 호출이 거부되는 경우, 저수준 `HostFunction` 경로는 [Host Integration](docs/host-integration.md)을 참고하세요.

## 성능

실행 의미의 기준은 stack 실행입니다. native 실행은 기본으로 켜져 있고 `interp.WithThreshold`로 조정하거나 끌 수 있습니다. 측정값과 재현 방법은 [Benchmarks](docs/benchmarks.md)에 있습니다.

## 런타임 도구

### 신뢰할 수 없는 바이트코드 검증

`interp.New`와 `interp.NewPool`은 프로그램의 스냅샷을 검증하고 그 스냅샷만 실행합니다. 스냅샷이 무엇을 담는지는 [Verification](docs/verification.md)에 있습니다. 인터프리터를 만들지 않고 바이트코드만 검사하려면 이렇게 합니다.

```go
if err := program.Verify(prog); err != nil {
    log.Fatal(err)
}
```

검증기는 잘못된 제어 흐름, 올바르지 않은 stack 동작, 타입 불일치를 거부합니다.

### 바이트코드 최적화

```go
prog, err := optimize.New(optimize.O2).Optimize(prog)
if err != nil {
    log.Fatal(err)
}
```

바이트코드 최적화기는 실행 전에 프로그램을 다시 씁니다. 검증은 하지 않아서 잘못된 입력에는 panic이 날 수 있으니, 먼저 `program.Verify`를 실행하세요. 최적화 단계에는 constant folding과 dead-code elimination부터 common-subexpression elimination, promotion, loop-invariant hoisting까지 있습니다.

### 실행 제어

```go
vm, err := interp.New(prog,
    interp.WithStack(4096),
    interp.WithHeap(512),
    interp.WithFrame(256),
    interp.WithFuel(10_000),
    interp.WithTick(128),
)
if err != nil {
    log.Fatal(err)
}
defer vm.Close()
```

정책 검사에는 hook을 씁니다. 명령어 단위 breakpoint와 stepping은 `debug.New`에 `WithHook(dbg.Hook)`과 `WithTick(1)`을 함께 지정하세요([Debugging](docs/debugging.md)).

## 아키텍처

```text
Program → Verify → optimize? → interp.New (verify) → interpreter ⇄ native
```

stack 인터프리터는 의미론의 기준이며 그 자체로 완전한 실행 엔진입니다. ARM64와 Windows x86-64에서는 프로그램이 컴파일 비용을 회수할 만큼 오래 실행되면(`WithThreshold`) JIT가 hot function을 native로 실행합니다. native가 지원하지 않는 경로는 stack 실행으로 돌아갑니다.

명령어 집합은 WebAssembly에서 영감을 받았지만 의도적으로 독자 설계했습니다. 1바이트 opcode에 고정 폭 또는 길이 접두 operand를 씁니다.

- [Architecture](docs/architecture.md)
- [Instruction Set](docs/instruction-set.md)
- [JIT Internals](docs/jit-internals.md)
- [Memory Model](docs/memory-model.md)

## 현황

stack 인터프리터, 검증기, 최적화기(`optimize.O1`–`O3`), debugger, profiler는 Go가 지원하는 모든 플랫폼에서 동작합니다. native tier는 ARM64의 macOS와 Linux, x86-64의 Windows에서 동작합니다([Compatibility](docs/compatibility.md)). 현재 우선순위는 [Roadmap](docs/roadmap.md)에 있습니다.

## 문서

| 문서 | 용도 |
|---|---|
| [Documentation Index](docs/README.md) | 전체 프로젝트 문서 둘러보기 |
| [Compatibility](docs/compatibility.md) | Go, 플랫폼, CGO, build tag 지원 확인 |
| [Host Integration](docs/host-integration.md) | 바이트코드를 Go 값·함수와 연결 |
| [Verification](docs/verification.md) | 정적 실행 허용 검사와 한계 |
| [Debugging](docs/debugging.md) | breakpoint, stepping, 상태 확인 |
| [Testing](docs/testing.md) | 실행 가능한 명세와 gate |
| [Benchmarks](docs/benchmarks.md) | 성능과 할당 측정 재현 |

## 라이선스

[MIT](LICENSE)
