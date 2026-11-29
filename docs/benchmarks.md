# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.203 µs · 0B · 0a | 8.198 µs · 0B · 0a | 5.319 µs · 0B · 0a | 1.54× | — | 2.278 µs · 1024B · 128a | 36.53 µs · 96289B · 388a | 16.89 µs · 14376B · 256a | 69.33 µs · 78016B · 770a | 14.23 µs · 5712B · 266a | — | 31.49 µs · 2308B · 276a |
| binary-trees | 1.639 ms · 768B · 8a | 1.658 ms · 768B · 8a | 561.1 µs · 768B · 8a | 2.92× | — | 297 µs · 201936B · 8414a | 4.086 ms · 1468188B · 62877a | 10.59 ms · 6995668B · 92703a | 8.92 ms · 5198699B · 69052a | 27 ms · 19457608B · 280714a | — | 29.79 ms · 15128181B · 446106a |
| branch-tree | 944.8 ns · 0B · 0a | 19.55 ns · 0B · 0a | 87.66 ns · 0B · 0a | 10.8× | 627.4 ns · 16B · 1a | 160.3 ns · 0B · 0a | 44.53 µs · 95384B · 660a | 15.15 µs · 2463B · 9a | 26.95 µs · 1992B · 196a | 24.5 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| closure-counter | 5.157 µs · 64B · 2a | 5.161 µs · 64B · 2a | 911.4 ns · 64B · 2a | 5.66× | — | 40.11 ns · 0B · 0a | 39.29 µs · 92272B · 261a | 12.94 µs · 151B · 3a | 19.16 µs · 1264B · 13a | 78.05 µs · 58312B · 659a | — | 93.99 µs · 35628B · 922a |
| coroutine-gen | 58.51 µs · 128B · 2a | 58.66 µs · 128B · 2a | 58.56 µs · 128B · 2a | 0.999× | — | 42.54 µs · 208B · 7a | — | 334.1 µs · 149936B · 649a | 593.8 µs · 330649B · 6719a | 197.5 µs · 91800B · 3646a | — | — |
| fannkuch | 666.8 µs · 34608B · 1442a | 638.8 µs · 34608B · 1442a | 223.6 µs · 34608B · 1442a | 2.98× | — | 35.5 µs · 17280B · 720a | 2.028 ms · 456578B · 25621a | 1.528 ms · 443136B · 1460a | 19.32 ms · 14005336B · 164946a | 3.389 ms · 1367678B · 16944a | — | 4.926 ms · 2501444B · 88439a |
| fnv1a64 | 118 µs · 16400B · 2049a | 118.5 µs · 16400B · 2049a | 1.122 µs · 16400B · 2049a | 105× | — | 902.5 ns · 0B · 0a | 165.1 µs · 120808B · 3838a | — | 1.489 ms · 608248B · 18475a | 390.4 µs · 162921B · 7429a | — | 156.1 µs · 17283B · 2074a |
| host-call | 460.4 µs · 41752B · 3080a | 477.3 µs · 41752B · 3080a | 475.5 µs · 41752B · 3080a | 0.968× | — | 3.312 µs · 0B · 0a | 178.7 µs · 139264B · 3073a | 132.3 µs · 22536B · 1079a | 824.4 µs · 158048B · 14585a | 109 µs · 14920B · 1799a | — | 603 µs · 340638B · 9231a |
| i64-wide-fib | 27.4 ms · 2913456B · 364178a | 20.85 ms · 1942304B · 242785a | 679.9 µs · 16B · 1a | 40.3× | — | 238.6 µs · 0B · 0a | 21.93 µs · 90520B · 52a | — | 155.8 ms · 64193360B · 1942306a | 347.9 ms · 253472768B · 4248839a | — | 136.1 ms · 98686613B · 2138708a |
| indirect-recursive-fib | 974.3 µs · 0B · 0a | 972.9 µs · 0B · 0a | 60.49 µs · 0B · 0a | 16.1× | 99.3 µs · 8B · 1a | 34.88 µs · 0B · 0a | 2.156 ms · 319346B · 28655a | 1.953 ms · 703B · 2a | 2.559 ms · 4680B · 39a | 11.23 ms · 10158185B · 109494a | — | 25.69 ms · 13061321B · 394061a |
| iterative-fib | 885.3 ns · 0B · 0a | 878.9 ns · 0B · 0a | 78.86 ns · 0B · 0a | 11.2× | 86.37 ns · 8B · 1a | 11.91 ns · 0B · 0a | 23.43 µs · 90592B · 61a | 1.141 µs · 160B · 0a | 4.247 µs · 368B · 20a | 6.021 µs · 2448B · 88a | — | 6.257 µs · 944B · 81a |
| mandelbrot | 227.9 µs · 0B · 0a | 191.4 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.3× | — | 6.32 µs · 0B · 0a | 967.7 µs · 292346B · 25008a | 484.9 µs · 169408B · 661a | 8.103 ms · 5558661B · 104191a | 1.499 ms · 324978B · 23643a | — | 1.56 ms · 365403B · 22513a |
| map-churn | 2.49 ms · 786608B · 49a | 2.491 ms · 786608B · 49a | 673.9 µs · 786608B · 49a | 3.69× | — | 688 µs · 19024B · 5a | — | 11.42 ms · 7213812B · 6563a | 15.91 ms · 2369294B · 176707a | — | — | 56.12 ms · 24395141B · 725811a |
| map-iter | 3.027 ms · 249040B · 24645a | 3.024 ms · 249040B · 24645a | 2.983 ms · 249040B · 24645a | 1.01× | — | 536 µs · 19024B · 5a | — | 12.31 ms · 6177856B · 26325a | 22.84 ms · 13957107B · 201529a | — | — | 6.126 ms · 972942B · 93724a |
| map-ops | 60.92 µs · 12976B · 4a | 60.64 µs · 12976B · 4a | 11.87 µs · 12976B · 4a | 5.13× | — | 11.12 µs · 4904B · 3a | — | 276.9 µs · 114328B · 198a | 389 µs · 66728B · 4078a | — | — | 1.223 ms · 501521B · 15813a |
| map-string | 6.55 ms · 174184B · 9244a | 6.523 ms · 174184B · 9244a | 2.092 ms · 673512B · 12074a | 3.13× | — | 1.117 ms · 52632B · 2112a | 8.404 ms · 1463603B · 126292a | 9.478 ms · 967110B · 9917a | 16.48 ms · 590606B · 59508a | 8.877 ms · 1037313B · 80210a | — | 9.454 ms · 1281206B · 94103a |
| mat-mul | 310.8 µs · 6216B · 6a | 310.7 µs · 6216B · 6a | 8.656 µs · 6216B · 6a | 35.9× | — | 5.45 µs · 6144B · 3a | 1.386 ms · 431714B · 34871a | 657.4 µs · 143168B · 478a | 1.215 ms · 61304B · 537a | 1.438 ms · 90713B · 9350a | — | 925.3 µs · 36614B · 6036a |
| n-body | 498.4 µs · 504B · 14a | 412.9 µs · 504B · 14a | 17.8 µs · 504B · 14a | 28× | — | 7.347 µs · 0B · 0a | 1.539 ms · 386899B · 35892a | 1.219 ms · 258913B · 2002a | 3.428 ms · 658435B · 81545a | 2.449 ms · 382714B · 34975a | — | 1.763 ms · 445462B · 20669a |
| n-queens | 278 µs · 120B · 6a | 277.6 µs · 120B · 6a | 31.68 µs · 120B · 6a | 8.77× | — | 5.99 µs · 0B · 0a | 968.1 µs · 234865B · 17784a | 569.5 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.446 ms · 410346B · 5147a | — | 2.075 ms · 766001B · 33371a |
| naive-checksum | 188.2 µs · 0B · 0a | 108 µs · 0B · 0a | 8.771 µs · 0B · 0a | 21.5× | — | 2.759 µs · 0B · 0a | 627.6 µs · 235753B · 18206a | 481.4 µs · 174768B · 682a | 876.1 µs · 155640B · 19402a | 756.5 µs · 163817B · 20409a | — | 311.1 µs · 8977B · 2071a |
| permutation-flips | 103.3 µs · 7680B · 128a | 103.2 µs · 7680B · 128a | 16.98 µs · 7680B · 128a | 6.09× | — | 1.864 ns · 0B · 0a | 568.9 µs · 292857B · 9856a | 234.6 µs · 78808B · 451a | 528.9 µs · 122504B · 765a | 495.2 µs · 111976B · 2368a | — | 1.01 µs · 528B · 13a |
| recursive-fib-20 | 574.9 µs · 0B · 0a | 582.5 µs · 0B · 0a | 47.27 µs · 0B · 0a | 12.2× | 42.77 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.96 ms · 319345B · 28655a | 2.198 ms · 703B · 2a | 2.979 ms · 4680B · 39a | 11.59 ms · 9807928B · 109494a | — | 10.57 ms · 8302697B · 192848a |
| recursive-fib-35 | 785.1 ms · 0B · 0a | 790.9 ms · 0B · 0a | 63.88 ms · 0B · 0a | 12.3× | 58.21 ms · 8B · 1a | 29.03 ms · 0B · 0a | 2.637 s · 312797344B · 39088167a | 2.956 s · 971008B · 3793a | 4.047 s · 375360B · 46373a | 15.56 s · 13378019840B · 149349998a | — | — |
| sieve | 15.16 µs · 1048B · 2a | 15.05 µs · 1048B · 2a | 939.2 ns · 1048B · 2a | 16.1× | 1.039 µs · 8B · 1a | 350.8 ns · 0B · 0a | 139 µs · 122504B · 1611a | 50.3 µs · 18416B · 44a | 84.16 µs · 1872B · 25a | 76.14 µs · 5704B · 30a | — | 81.94 µs · 4368B · 795a |
| sort-stress | 390.3 µs · 5136B · 512a | 373 µs · 5136B · 512a | 12.8 µs · 5136B · 512a | 30.5× | — | 5.806 µs · 1024B · 2a | 1.314 ms · 270945B · 19965a | 844.1 µs · 36567B · 365a | 1.797 ms · 49104B · 3621a | 1.769 ms · 23448B · 2034a | — | 930.9 µs · 17475B · 1708a |
| spectral-norm | 433.3 µs · 648B · 6a | 349.3 µs · 648B · 6a | 8.527 µs · 648B · 6a | 50.8× | — | 7.062 µs · 576B · 3a | 2.114 ms · 571371B · 54822a | 1.077 ms · 234784B · 925a | 2.511 ms · 275337B · 33729a | 4.662 ms · 2457136B · 52718a | — | 4.349 ms · 2448010B · 74233a |
| string-build | 619.9 µs · 85408B · 4107a | 613.8 µs · 85408B · 4107a | 556.6 µs · 85408B · 4107a | 1.11× | — | 361.8 µs · 855889B · 5001a | 2.44 ms · 2211274B · 36101a | 2.304 ms · 1078111B · 13859a | 3.144 ms · 1147381B · 26883a | 2.483 ms · 1326241B · 24469a | — | 3.082 ms · 2372803B · 41432a |
| string-compare | 1.001 ms · 21136B · 1284a | 1.002 ms · 21136B · 1284a | 219.6 µs · 21136B · 1284a | 4.56× | — | 64.29 µs · 9632B · 1585a | 1.682 ms · 296281B · 20528a | 1.129 ms · 59712B · 3431a | 2.33 ms · 50744B · 3848a | 1.839 ms · 209521B · 5520a | — | 2.426 ms · 503611B · 31846a |
| struct-tree-walk | 248.4 µs · 768B · 8a | 246.6 µs · 768B · 8a | 101.6 µs · 768B · 8a | 2.45× | — | 1.864 ns · 0B · 0a | 644.4 µs · 458379B · 5114a | 1.39 ms · 818511B · 11253a | 1.074 ms · 558961B · 6149a | 3.445 ms · 2570664B · 34797a | — | 1.251 µs · 600B · 17a |
| tail-ping-pong | 21.75 µs · 0B · 0a | 21.66 µs · 0B · 0a | 467.8 ns · 0B · 0a | 46.5× | — | 891.3 ns · 0B · 0a | 107.2 µs · 106112B · 2001a | 35.64 µs · 21856B · 85a | 114.5 µs · 13984B · 1726a | 117.2 µs · 14280B · 1731a | — | 565.9 µs · 348831B · 9016a |
| tail-sum | 21.48 µs · 0B · 0a | 21.73 µs · 0B · 0a | 667 ns · 0B · 0a | 32.2× | — | 301.1 ns · 0B · 0a | 109.6 µs · 106112B · 2001a | 36.09 µs · 21856B · 85a | 114.2 µs · 13984B · 1726a | 116.9 µs · 14280B · 1731a | — | 84.3 µs · 4608B · 1017a |
| typed-array-sum | 5.631 µs · 0B · 0a | 5.655 µs · 0B · 0a | 257.1 ns · 0B · 0a | 21.9× | 267.6 ns · 8B · 1a | 1.895 ns · 0B · 0a | 45.25 µs · 94208B · 513a | 8.28 µs · 3999B · 15a | 27.93 µs · 2080B · 238a | 17.36 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108 µs · 18424B · 2046a | 107.7 µs · 18424B · 2046a | 1.334 µs · 18424B · 2046a | 81× | — | 360.2 ns · 0B · 0a | 102.8 µs · 107608B · 2188a | — | 1.014 ms · 447252B · 12735a | 433.2 µs · 199938B · 7772a | — | 101.7 µs · 13545B · 1317a |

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
