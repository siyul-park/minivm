# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.944 µs · 0B · 0a | 8.929 µs · 0B · 0a | 5.334 µs · 0B · 0a | 1.68× | — | 2.259 µs · 1024B · 128a | 36.59 µs · 96288B · 388a | 17.06 µs · 14376B · 256a | 68.09 µs · 78016B · 770a | 14.34 µs · 5712B · 266a | — | 30.94 µs · 2308B · 276a |
| binary-trees | 1.965 ms · 768B · 8a | 1.979 ms · 768B · 8a | 597.5 µs · 768B · 8a | 3.29× | — | 290.1 µs · 201936B · 8414a | 3.795 ms · 1468184B · 62877a | 10.42 ms · 6995674B · 92703a | 8.852 ms · 5198695B · 69052a | 27.22 ms · 19457606B · 280714a | — | 29.92 ms · 15128166B · 446106a |
| branch-tree | 1.388 µs · 0B · 0a | 18.94 ns · 0B · 0a | 85.82 ns · 0B · 0a | 16.2× | 627.9 ns · 16B · 1a | 160.7 ns · 0B · 0a | 44.45 µs · 95384B · 660a | 15.43 µs · 2464B · 9a | 26.43 µs · 1992B · 196a | 24.02 µs · 2168B · 203a | — | 20.53 µs · 1640B · 219a |
| closure-counter | 5.543 µs · 64B · 2a | 5.749 µs · 64B · 2a | 919.6 ns · 64B · 2a | 6.03× | — | 40.13 ns · 0B · 0a | 41.72 µs · 92272B · 261a | 12.89 µs · 151B · 3a | 19.2 µs · 1264B · 13a | 79.92 µs · 58312B · 659a | — | 91.09 µs · 35628B · 922a |
| coroutine-gen | 78.69 µs · 128B · 2a | 78.93 µs · 128B · 2a | 78.72 µs · 128B · 2a | 1× | — | 42.3 µs · 208B · 7a | — | 330.5 µs · 149936B · 649a | 598.3 µs · 330650B · 6719a | 198.7 µs · 91800B · 3646a | — | — |
| fannkuch | 832.6 µs · 34608B · 1442a | 815.6 µs · 34608B · 1442a | 221.7 µs · 34608B · 1442a | 3.76× | — | 36.69 µs · 17280B · 720a | 2.024 ms · 456578B · 25621a | 1.542 ms · 443136B · 1460a | 18.71 ms · 14005362B · 164946a | 3.336 ms · 1367677B · 16944a | — | 4.857 ms · 2501439B · 88439a |
| fnv1a64 | 124.6 µs · 16400B · 2049a | 124.1 µs · 16400B · 2049a | 1.163 µs · 16400B · 2049a | 107× | — | 902.4 ns · 0B · 0a | 162.9 µs · 120808B · 3838a | — | 1.45 ms · 608259B · 18475a | 389.5 µs · 162921B · 7429a | — | 155.3 µs · 17282B · 2074a |
| host-call | 467.1 µs · 41752B · 3080a | 478 µs · 41752B · 3080a | 474.7 µs · 41752B · 3080a | 0.984× | — | 3.313 µs · 0B · 0a | 177.3 µs · 139264B · 3073a | 136 µs · 22536B · 1079a | 797.1 µs · 158048B · 14585a | 108.1 µs · 14920B · 1799a | — | 595.3 µs · 340640B · 9231a |
| i64-wide-fib | 28.76 ms · 2913440B · 364178a | 20.96 ms · 1942304B · 242785a | 681.4 µs · 16B · 1a | 42.2× | — | 238.7 µs · 0B · 0a | 22.35 µs · 90520B · 52a | — | 159.3 ms · 64193336B · 1942305a | 337.8 ms · 253472848B · 4248842a | — | 128 ms · 98686608B · 2138708a |
| indirect-recursive-fib | 1.187 ms · 0B · 0a | 1.185 ms · 0B · 0a | 60.48 µs · 0B · 0a | 19.6× | 98.85 µs · 8B · 1a | 34.76 µs · 0B · 0a | 2.111 ms · 319345B · 28655a | 1.946 ms · 704B · 2a | 2.547 ms · 4680B · 39a | 11.13 ms · 10158187B · 109494a | — | 25.53 ms · 13061299B · 394061a |
| iterative-fib | 1.133 µs · 0B · 0a | 1.071 µs · 0B · 0a | 83.04 ns · 0B · 0a | 13.6× | 86.85 ns · 8B · 1a | 11.91 ns · 0B · 0a | 24.2 µs · 90592B · 61a | 1.15 µs · 160B · 0a | 4.278 µs · 368B · 20a | 6.088 µs · 2448B · 88a | — | 6.186 µs · 944B · 81a |
| mandelbrot | 291.4 µs · 0B · 0a | 248.9 µs · 0B · 0a | 11.25 µs · 0B · 0a | 25.9× | — | 6.321 µs · 0B · 0a | 952.1 µs · 292345B · 25008a | 485 µs · 169408B · 661a | 8.022 ms · 5558649B · 104191a | 1.509 ms · 324978B · 23643a | — | 1.55 ms · 365400B · 22513a |
| map-ops | 70.48 µs · 8816B · 3a | 70.42 µs · 8816B · 3a | 10.82 µs · 8816B · 3a | 6.51× | — | 10.81 µs · 4904B · 3a | — | 275.1 µs · 114327B · 198a | 385.8 µs · 66728B · 4078a | — | — | 1.193 ms · 501524B · 15813a |
| mat-mul | 375.8 µs · 6216B · 6a | 377.6 µs · 6216B · 6a | 8.575 µs · 6216B · 6a | 43.8× | — | 5.492 µs · 6144B · 3a | 1.367 ms · 431714B · 34871a | 673.1 µs · 143168B · 478a | 1.22 ms · 61304B · 537a | 1.452 ms · 90713B · 9350a | — | 930.6 µs · 36612B · 6036a |
| n-body | 614.6 µs · 504B · 14a | 583.3 µs · 504B · 14a | 19.1 µs · 504B · 14a | 32.2× | — | 7.352 µs · 0B · 0a | 1.529 ms · 386897B · 35892a | 1.221 ms · 258913B · 2002a | 3.423 ms · 658435B · 81545a | 2.453 ms · 382714B · 34975a | — | 1.752 ms · 445466B · 20669a |
| n-queens | 427.3 µs · 120B · 6a | 429.6 µs · 120B · 6a | 31.7 µs · 120B · 6a | 13.5× | — | 5.993 µs · 0B · 0a | 950.9 µs · 234865B · 17784a | 579.5 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.438 ms · 410345B · 5147a | — | 2.035 ms · 766005B · 33371a |
| naive-checksum | 253.3 µs · 0B · 0a | 142.8 µs · 0B · 0a | 8.74 µs · 0B · 0a | 29× | — | 2.759 µs · 0B · 0a | 622.6 µs · 235753B · 18206a | 479.6 µs · 174768B · 682a | 900.6 µs · 155640B · 19402a | 809 µs · 163817B · 20409a | — | 312.9 µs · 8977B · 2071a |
| permutation-flips | 129.1 µs · 7680B · 128a | 129 µs · 7680B · 128a | 17.26 µs · 7680B · 128a | 7.48× | — | 1.87 ns · 0B · 0a | 558.6 µs · 292858B · 9856a | 233.9 µs · 78807B · 451a | 523.9 µs · 122504B · 765a | 494.7 µs · 111976B · 2368a | — | 1.03 µs · 528B · 13a |
| recursive-fib-20 | 715 µs · 0B · 0a | 716.7 µs · 0B · 0a | 47.49 µs · 0B · 0a | 15.1× | 42.76 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.963 ms · 319346B · 28655a | 2.171 ms · 704B · 2a | 2.961 ms · 4680B · 39a | 11.26 ms · 9807918B · 109494a | — | 11.32 ms · 8302732B · 192848a |
| recursive-fib-35 | 967 ms · 0B · 0a | 978.7 ms · 0B · 0a | 63.94 ms · 0B · 0a | 15.1× | 58.19 ms · 8B · 1a | 29.04 ms · 0B · 0a | 2.632 s · 312797456B · 39088168a | 3.02 s · 971008B · 3793a | 4.032 s · 375360B · 46373a | 15.42 s · 13378018656B · 149349975a | — | — |
| sieve | 20.32 µs · 1048B · 2a | 20.26 µs · 1048B · 2a | 926.1 ns · 1048B · 2a | 21.9× | 1.038 µs · 8B · 1a | 351.1 ns · 0B · 0a | 137.4 µs · 122504B · 1611a | 50.99 µs · 18416B · 44a | 84.34 µs · 1872B · 25a | 76.41 µs · 5704B · 30a | — | 81.25 µs · 4368B · 795a |
| sort-stress | 504.6 µs · 5136B · 512a | 507.6 µs · 5136B · 512a | 12.79 µs · 5136B · 512a | 39.4× | — | 5.827 µs · 1024B · 2a | 1.31 ms · 270945B · 19965a | 857.6 µs · 36568B · 365a | 1.794 ms · 49104B · 3621a | 1.784 ms · 23448B · 2034a | — | 928.2 µs · 17476B · 1708a |
| spectral-norm | 532.6 µs · 648B · 6a | 459.7 µs · 648B · 6a | 8.387 µs · 648B · 6a | 63.5× | — | 7.042 µs · 576B · 3a | 2.067 ms · 571371B · 54822a | 1.084 ms · 234784B · 925a | 2.489 ms · 275337B · 33729a | 4.707 ms · 2457134B · 52718a | — | 4.194 ms · 2448017B · 74233a |
| string-build | 730.8 µs · 85408B · 4107a | 723.1 µs · 85408B · 4107a | 478.6 µs · 85408B · 4107a | 1.53× | — | 367.9 µs · 855891B · 5001a | 2.366 ms · 2211275B · 36101a | 2.304 ms · 1078110B · 13859a | 3.094 ms · 1147384B · 26883a | 2.459 ms · 1326243B · 24469a | — | 3.085 ms · 2372783B · 41432a |
| string-compare | 1.084 ms · 21136B · 1284a | 1.093 ms · 21136B · 1284a | 221.3 µs · 21136B · 1284a | 4.9× | — | 64.6 µs · 9632B · 1585a | 1.685 ms · 296281B · 20528a | 1.15 ms · 59712B · 3431a | 2.316 ms · 50744B · 3848a | 1.815 ms · 209521B · 5520a | — | 2.382 ms · 503612B · 31846a |
| struct-tree-walk | 283.4 µs · 768B · 8a | 283 µs · 768B · 8a | 107.7 µs · 768B · 8a | 2.63× | — | 1.893 ns · 0B · 0a | 646.2 µs · 458379B · 5114a | 1.364 ms · 818513B · 11253a | 1.068 ms · 558961B · 6149a | 3.427 ms · 2570660B · 34797a | — | 1.204 µs · 600B · 17a |
| tail-ping-pong | 29.36 µs · 0B · 0a | 29.28 µs · 0B · 0a | 479.9 ns · 0B · 0a | 61.2× | — | 891.4 ns · 0B · 0a | 106.1 µs · 106112B · 2001a | 35.36 µs · 21856B · 85a | 113.2 µs · 13984B · 1726a | 116.7 µs · 14280B · 1731a | — | 559.7 µs · 348835B · 9016a |
| tail-sum | 29.33 µs · 0B · 0a | 29.34 µs · 0B · 0a | 678.8 ns · 0B · 0a | 43.2× | — | 301.6 ns · 0B · 0a | 106.7 µs · 106112B · 2001a | 35.59 µs · 21856B · 85a | 112.4 µs · 13984B · 1726a | 117.2 µs · 14280B · 1731a | — | 84.75 µs · 4608B · 1017a |
| typed-array-sum | 7.365 µs · 0B · 0a | 7.383 µs · 0B · 0a | 261.4 ns · 0B · 0a | 28.2× | 267 ns · 8B · 1a | 1.864 ns · 0B · 0a | 43.66 µs · 94208B · 513a | 8.283 µs · 4000B · 15a | 27.41 µs · 2080B · 238a | 17.51 µs · 2496B · 246a | — | — |
| xorshift-i64 | 112.6 µs · 18424B · 2046a | 112.6 µs · 18424B · 2046a | 1.31 µs · 18424B · 2046a | 85.9× | — | 361.1 ns · 0B · 0a | 101.8 µs · 107608B · 2188a | — | 993.2 µs · 447252B · 12735a | 426.7 µs · 199938B · 7772a | — | 101.2 µs · 13545B · 1317a |

<!-- benchmark-table:end -->

## Method

The timed loop excludes fixture loading, compilation, module construction, function lookup, and correctness checks where the runtime permits it. `quick`, `standard`, and `deep` use 100 ms, 300 ms, and 1 s target times; `—` denotes an unavailable or intentionally inapplicable runtime.

CI publishes this table from a shared `ubuntu-24.04-arm` runner: `standard` on each code push to `main`, `deep` weekly. Read it as ratios between runtimes in one run. Differences between two runs include runner noise, and numbers from another machine are not comparable. Use `make benchmark-diff` to judge a change.

## Ownership

- `benchmarks/registry` owns benchmark metadata and runtime source attachment.
- `benchmarks/fixtures` owns benchmark source and native implementations.
- `benchmarks/cmd/benchreport` owns this generated table.

## Related

- `../benchmarks/README.md` — fixture, registry, runtime, and measurement contract
- `writing.md` — Markdown document rules
- `testing.md` — test structure and validation
