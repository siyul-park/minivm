# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.929 µs · 0B · 0a | 8.919 µs · 0B · 0a | 5.364 µs · 0B · 0a | 1.66× | — | 2.37 µs · 1024B · 128a | 38.07 µs · 96289B · 388a | 17.43 µs · 14376B · 256a | 71.9 µs · 78016B · 770a | 14.65 µs · 5712B · 266a | — | 31.59 µs · 2308B · 276a |
| binary-trees | 1.97 ms · 768B · 8a | 1.957 ms · 768B · 8a | 597.1 µs · 768B · 8a | 3.3× | — | 299.9 µs · 201936B · 8414a | 3.892 ms · 1468184B · 62877a | 10.77 ms · 6995688B · 92703a | 9.139 ms · 5198701B · 69052a | 28.12 ms · 19457602B · 280714a | — | 31.13 ms · 15128168B · 446106a |
| branch-tree | 1.347 µs · 0B · 0a | 19.61 ns · 0B · 0a | 89.89 ns · 0B · 0a | 15× | 627 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.61 µs · 95384B · 660a | 15.3 µs · 2464B · 9a | 26.67 µs · 1992B · 196a | 24.4 µs · 2168B · 203a | — | 20.57 µs · 1640B · 219a |
| closure-counter | 5.547 µs · 64B · 2a | 5.501 µs · 64B · 2a | 923.5 ns · 64B · 2a | 6.01× | — | 40.14 ns · 0B · 0a | 42.79 µs · 92272B · 261a | 12.9 µs · 151B · 3a | 19.28 µs · 1264B · 13a | 79.89 µs · 58312B · 659a | — | 93.08 µs · 35628B · 922a |
| coroutine-gen | 78.97 µs · 128B · 2a | 78.75 µs · 128B · 2a | 78.81 µs · 128B · 2a | 1× | — | 42.85 µs · 208B · 7a | — | 331.8 µs · 149936B · 649a | 607.9 µs · 330649B · 6719a | 205.5 µs · 91800B · 3646a | — | — |
| fannkuch | 833.4 µs · 34608B · 1442a | 819.5 µs · 34608B · 1442a | 228 µs · 34608B · 1442a | 3.66× | — | 35.87 µs · 17280B · 720a | 2.02 ms · 456578B · 25621a | 1.551 ms · 443137B · 1460a | 19.71 ms · 14005322B · 164946a | 3.391 ms · 1367677B · 16944a | — | 4.905 ms · 2501441B · 88439a |
| fnv1a64 | 127.7 µs · 16400B · 2049a | 127.9 µs · 16400B · 2049a | 1.141 µs · 16400B · 2049a | 112× | — | 903 ns · 0B · 0a | 164.8 µs · 120808B · 3838a | — | 1.479 ms · 608255B · 18475a | 403.2 µs · 162921B · 7429a | — | 157 µs · 17281B · 2074a |
| host-call | 462.5 µs · 41752B · 3080a | 476.4 µs · 41752B · 3080a | 474.2 µs · 41752B · 3080a | 0.975× | — | 3.314 µs · 0B · 0a | 184.1 µs · 139264B · 3073a | 135.7 µs · 22536B · 1079a | 801.9 µs · 158049B · 14585a | 108.4 µs · 14920B · 1799a | — | 603.4 µs · 340637B · 9231a |
| i64-wide-fib | 28.8 ms · 2913456B · 364178a | 21.1 ms · 1942304B · 242785a | 679.9 µs · 16B · 1a | 42.4× | — | 238.8 µs · 0B · 0a | 23.72 µs · 90520B · 52a | — | 157.9 ms · 64193408B · 1942306a | 346.1 ms · 253472688B · 4248840a | — | 133.6 ms · 98686688B · 2138709a |
| indirect-recursive-fib | 1.198 ms · 0B · 0a | 1.188 ms · 0B · 0a | 60.48 µs · 0B · 0a | 19.8× | 98.89 µs · 8B · 1a | 35.07 µs · 0B · 0a | 2.119 ms · 319346B · 28655a | 1.953 ms · 703B · 2a | 2.551 ms · 4680B · 39a | 11.43 ms · 10158180B · 109494a | — | 24.8 ms · 13061285B · 394061a |
| iterative-fib | 1.13 µs · 0B · 0a | 1.069 µs · 0B · 0a | 85.77 ns · 0B · 0a | 13.2× | 87.32 ns · 8B · 1a | 11.91 ns · 0B · 0a | 24.55 µs · 90592B · 61a | 1.152 µs · 160B · 0a | 4.285 µs · 368B · 20a | 6.223 µs · 2448B · 88a | — | 6.196 µs · 944B · 81a |
| mandelbrot | 291 µs · 0B · 0a | 249.2 µs · 0B · 0a | 11.24 µs · 0B · 0a | 25.9× | — | 6.324 µs · 0B · 0a | 985.7 µs · 292345B · 25008a | 490.1 µs · 169408B · 661a | 8.311 ms · 5558645B · 104191a | 1.505 ms · 324978B · 23643a | — | 1.559 ms · 365402B · 22513a |
| map-ops | 70.43 µs · 8816B · 3a | 70.86 µs · 8816B · 3a | 11.04 µs · 8816B · 3a | 6.38× | — | 11.04 µs · 4904B · 3a | — | 284.4 µs · 114328B · 198a | 388 µs · 66728B · 4078a | — | — | 1.208 ms · 501525B · 15813a |
| mat-mul | 376.7 µs · 6216B · 6a | 376.1 µs · 6216B · 6a | 8.81 µs · 6216B · 6a | 42.8× | — | 5.585 µs · 6144B · 3a | 1.364 ms · 431714B · 34871a | 678 µs · 143168B · 478a | 1.229 ms · 61304B · 537a | 1.456 ms · 90712B · 9350a | — | 928.7 µs · 36613B · 6036a |
| n-body | 613.3 µs · 504B · 14a | 583 µs · 504B · 14a | 19.02 µs · 504B · 14a | 32.2× | — | 7.348 µs · 0B · 0a | 1.519 ms · 386898B · 35892a | 1.23 ms · 258914B · 2002a | 3.385 ms · 658436B · 81545a | 2.454 ms · 382715B · 34975a | — | 1.785 ms · 445465B · 20669a |
| n-queens | 429.1 µs · 120B · 6a | 429 µs · 120B · 6a | 31.69 µs · 120B · 6a | 13.5× | — | 6.019 µs · 0B · 0a | 945.3 µs · 234865B · 17784a | 576.4 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.456 ms · 410346B · 5147a | — | 2.03 ms · 766004B · 33371a |
| naive-checksum | 252.6 µs · 0B · 0a | 142.4 µs · 0B · 0a | 8.747 µs · 0B · 0a | 28.9× | — | 2.759 µs · 0B · 0a | 620 µs · 235753B · 18206a | 482.3 µs · 174768B · 682a | 869.3 µs · 155641B · 19402a | 774.8 µs · 163816B · 20409a | — | 312.9 µs · 8978B · 2071a |
| permutation-flips | 129.9 µs · 7680B · 128a | 129.3 µs · 7680B · 128a | 17.22 µs · 7680B · 128a | 7.55× | — | 1.87 ns · 0B · 0a | 585.3 µs · 292858B · 9856a | 245 µs · 78808B · 451a | 539.9 µs · 122504B · 765a | 496.7 µs · 111976B · 2368a | — | 1.025 µs · 528B · 13a |
| recursive-fib-20 | 717.1 µs · 0B · 0a | 716.9 µs · 0B · 0a | 47.6 µs · 0B · 0a | 15.1× | 42.75 µs · 8B · 1a | 21.52 µs · 0B · 0a | 1.966 ms · 319345B · 28655a | 2.175 ms · 704B · 2a | 2.955 ms · 4680B · 39a | 11.72 ms · 9807923B · 109494a | — | 11.08 ms · 8302676B · 192847a |
| recursive-fib-35 | 968.1 ms · 0B · 0a | 978.1 ms · 0B · 0a | 64.01 ms · 0B · 0a | 15.1× | 58.23 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.653 s · 312797376B · 39088167a | 2.965 s · 971008B · 3793a | 4.041 s · 375360B · 46373a | 15.79 s · 13378016224B · 149349959a | — | — |
| sieve | 20.4 µs · 1048B · 2a | 20.35 µs · 1048B · 2a | 925.8 ns · 1048B · 2a | 22× | 1.037 µs · 8B · 1a | 350.8 ns · 0B · 0a | 137.6 µs · 122504B · 1611a | 50.84 µs · 18415B · 44a | 84.29 µs · 1872B · 25a | 76.47 µs · 5704B · 30a | — | 80.99 µs · 4368B · 795a |
| sort-stress | 503.6 µs · 5136B · 512a | 508.6 µs · 5136B · 512a | 12.87 µs · 5136B · 512a | 39.1× | — | 5.797 µs · 1024B · 2a | 1.308 ms · 270945B · 19965a | 855.1 µs · 36567B · 365a | 1.796 ms · 49104B · 3621a | 1.781 ms · 23448B · 2034a | — | 926.4 µs · 17474B · 1708a |
| spectral-norm | 531.8 µs · 648B · 6a | 460.5 µs · 648B · 6a | 8.405 µs · 648B · 6a | 63.3× | — | 7.048 µs · 576B · 3a | 2.107 ms · 571371B · 54822a | 1.088 ms · 234784B · 925a | 2.517 ms · 275337B · 33729a | 4.732 ms · 2457133B · 52718a | — | 4.222 ms · 2448005B · 74233a |
| string-build | 738.3 µs · 85408B · 4107a | 733.3 µs · 85408B · 4107a | 483.7 µs · 85408B · 4107a | 1.53× | — | 374.8 µs · 855891B · 5001a | 2.405 ms · 2211277B · 36101a | 2.311 ms · 1078112B · 13859a | 3.117 ms · 1147388B · 26883a | 2.477 ms · 1326242B · 24469a | — | 3.137 ms · 2372808B · 41432a |
| string-compare | 1.088 ms · 21136B · 1284a | 1.089 ms · 21136B · 1284a | 222.8 µs · 21136B · 1284a | 4.88× | — | 64.71 µs · 9632B · 1585a | 1.693 ms · 296282B · 20528a | 1.136 ms · 59712B · 3431a | 2.319 ms · 50744B · 3848a | 1.828 ms · 209521B · 5520a | — | 2.417 ms · 503605B · 31846a |
| struct-tree-walk | 281.9 µs · 768B · 8a | 282.4 µs · 768B · 8a | 107.7 µs · 768B · 8a | 2.62× | — | 1.893 ns · 0B · 0a | 657.5 µs · 458380B · 5114a | 1.375 ms · 818513B · 11253a | 1.099 ms · 558961B · 6149a | 3.525 ms · 2570664B · 34797a | — | 1.238 µs · 600B · 17a |
| tail-ping-pong | 29.36 µs · 0B · 0a | 29.35 µs · 0B · 0a | 486.8 ns · 0B · 0a | 60.3× | — | 891.5 ns · 0B · 0a | 110.3 µs · 106112B · 2001a | 35.76 µs · 21856B · 85a | 114.2 µs · 13984B · 1726a | 118.1 µs · 14280B · 1731a | — | 541.9 µs · 348835B · 9016a |
| tail-sum | 29.43 µs · 0B · 0a | 29.49 µs · 0B · 0a | 672.2 ns · 0B · 0a | 43.8× | — | 300.8 ns · 0B · 0a | 108.6 µs · 106112B · 2001a | 35.64 µs · 21856B · 85a | 113.5 µs · 13984B · 1726a | 117.8 µs · 14280B · 1731a | — | 84.75 µs · 4608B · 1017a |
| typed-array-sum | 7.374 µs · 0B · 0a | 7.37 µs · 0B · 0a | 268.5 ns · 0B · 0a | 27.5× | 267.2 ns · 8B · 1a | 1.866 ns · 0B · 0a | 45.61 µs · 94208B · 513a | 8.445 µs · 4000B · 15a | 27.75 µs · 2080B · 238a | 17.63 µs · 2496B · 246a | — | — |
| xorshift-i64 | 114 µs · 18424B · 2046a | 113.6 µs · 18424B · 2046a | 1.381 µs · 18424B · 2046a | 82.6× | — | 361.4 ns · 0B · 0a | 104.2 µs · 107608B · 2188a | — | 1.013 ms · 447250B · 12735a | 444.5 µs · 199937B · 7772a | — | 101.9 µs · 13546B · 1317a |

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
