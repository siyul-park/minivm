# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.23 µs · 0B · 0a | 8.212 µs · 0B · 0a | 5.371 µs · 0B · 0a | 1.53× | — | 2.364 µs · 1024B · 128a | 42.58 µs · 96288B · 388a | 20.02 µs · 14376B · 256a | 69.32 µs · 78016B · 770a | 14.39 µs · 5712B · 266a | — | 30.44 µs · 2308B · 276a |
| binary-trees | 1.649 ms · 768B · 8a | 1.644 ms · 768B · 8a | 559.4 µs · 768B · 8a | 2.95× | — | 291.7 µs · 201940B · 8414a | 3.949 ms · 1468186B · 62877a | 10.44 ms · 6995692B · 92703a | 8.833 ms · 5198699B · 69052a | 27.08 ms · 19457595B · 280714a | — | 30.56 ms · 15128179B · 446106a |
| branch-tree | 957.6 ns · 0B · 0a | 19.33 ns · 0B · 0a | 86.04 ns · 0B · 0a | 11.1× | 625.6 ns · 16B · 1a | 160.8 ns · 0B · 0a | 46.24 µs · 95384B · 660a | 15.24 µs · 2464B · 9a | 26.46 µs · 1992B · 196a | 24.15 µs · 2168B · 203a | — | 20.45 µs · 1640B · 219a |
| closure-counter | 5.208 µs · 64B · 2a | 5.15 µs · 64B · 2a | 897.9 ns · 64B · 2a | 5.8× | — | 40.5 ns · 0B · 0a | 40.22 µs · 92272B · 261a | 12.95 µs · 152B · 3a | 19.01 µs · 1264B · 13a | 79.84 µs · 58312B · 659a | — | 93.14 µs · 35628B · 922a |
| coroutine-gen | 57.85 µs · 128B · 2a | 58.11 µs · 128B · 2a | 57.97 µs · 128B · 2a | 0.998× | — | 42.91 µs · 208B · 7a | — | 331.9 µs · 149936B · 649a | 606.7 µs · 330649B · 6719a | 201.1 µs · 91800B · 3646a | — | — |
| fannkuch | 654.1 µs · 34608B · 1442a | 629.8 µs · 34608B · 1442a | 223.4 µs · 34608B · 1442a | 2.93× | — | 35.24 µs · 17280B · 720a | 2.047 ms · 456579B · 25621a | 1.521 ms · 443136B · 1460a | 19.55 ms · 14005345B · 164946a | 3.41 ms · 1367681B · 16944a | — | 4.855 ms · 2501450B · 88439a |
| fnv1a64 | 116.9 µs · 16400B · 2049a | 117.8 µs · 16400B · 2049a | 1.14 µs · 16400B · 2049a | 103× | — | 902.5 ns · 0B · 0a | 162.4 µs · 120808B · 3838a | — | 1.463 ms · 608252B · 18475a | 395.5 µs · 162921B · 7429a | — | 153.2 µs · 17282B · 2074a |
| host-call | 462.4 µs · 41752B · 3080a | 474 µs · 41752B · 3080a | 472.1 µs · 41752B · 3080a | 0.979× | — | 3.313 µs · 0B · 0a | 179.6 µs · 139264B · 3073a | 130.7 µs · 22536B · 1079a | 826.8 µs · 158048B · 14585a | 106.6 µs · 14920B · 1799a | — | 592.3 µs · 340637B · 9231a |
| i64-wide-fib | 27.21 ms · 2913456B · 364178a | 20.24 ms · 1942304B · 242785a | 679.4 µs · 16B · 1a | 40.1× | — | 239.2 µs · 0B · 0a | 22.39 µs · 90520B · 52a | — | 156.4 ms · 64193296B · 1942305a | 348.1 ms · 253472800B · 4248841a | — | 134.7 ms · 98686656B · 2138708a |
| indirect-recursive-fib | 970.4 µs · 0B · 0a | 973.7 µs · 0B · 0a | 60.5 µs · 0B · 0a | 16× | 100.1 µs · 8B · 1a | 34.92 µs · 0B · 0a | 2.086 ms · 319346B · 28655a | 1.95 ms · 703B · 2a | 2.519 ms · 4680B · 39a | 11.48 ms · 10158185B · 109494a | — | 25.56 ms · 13061364B · 394062a |
| iterative-fib | 883.1 ns · 0B · 0a | 876.2 ns · 0B · 0a | 82.92 ns · 0B · 0a | 10.7× | 85.6 ns · 8B · 1a | 12.41 ns · 0B · 0a | 23.83 µs · 90592B · 61a | 1.158 µs · 159B · 0a | 4.26 µs · 368B · 20a | 6.027 µs · 2448B · 88a | — | 6.165 µs · 944B · 81a |
| mandelbrot | 227.6 µs · 0B · 0a | 191.3 µs · 0B · 0a | 11.23 µs · 0B · 0a | 20.3× | — | 6.326 µs · 0B · 0a | 961.7 µs · 292346B · 25008a | 479.8 µs · 169408B · 661a | 8.035 ms · 5558650B · 104191a | 1.491 ms · 324978B · 23643a | — | 1.544 ms · 365400B · 22513a |
| map-churn | 2.42 ms · 786608B · 49a | 2.417 ms · 786608B · 49a | 609.7 µs · 786608B · 49a | 3.97× | — | 684.5 µs · 19024B · 5a | — | 11.87 ms · 7213806B · 6563a | 15.86 ms · 2369296B · 176707a | — | — | 56.49 ms · 24395149B · 725811a |
| map-iter | 3.046 ms · 249040B · 24645a | 3.044 ms · 249040B · 24645a | 2.997 ms · 249040B · 24645a | 1.02× | — | 534.3 µs · 19024B · 5a | — | 12.63 ms · 6177881B · 26325a | 22.64 ms · 13957126B · 201529a | — | — | 5.956 ms · 972944B · 93724a |
| map-ops | 60.27 µs · 12976B · 4a | 60.25 µs · 12976B · 4a | 11.32 µs · 12976B · 4a | 5.33× | — | 10.84 µs · 4904B · 3a | — | 278.4 µs · 114328B · 198a | 385.5 µs · 66728B · 4078a | — | — | 1.158 ms · 501517B · 15813a |
| map-string | 6.505 ms · 174184B · 9244a | 6.543 ms · 174184B · 9244a | 2.087 ms · 597312B · 12867a | 3.12× | — | 1.113 ms · 52632B · 2112a | 8.28 ms · 1463603B · 126292a | 9.405 ms · 967158B · 9917a | 16.08 ms · 590606B · 59508a | 8.891 ms · 1037350B · 80210a | — | 9.345 ms · 1281231B · 94104a |
| mat-mul | 311.6 µs · 6216B · 6a | 310.7 µs · 6216B · 6a | 8.492 µs · 6216B · 6a | 36.7× | — | 5.392 µs · 6144B · 3a | 1.384 ms · 431714B · 34871a | 681.7 µs · 143168B · 478a | 1.209 ms · 61304B · 537a | 1.46 ms · 90712B · 9350a | — | 937.3 µs · 36614B · 6036a |
| n-body | 496.7 µs · 504B · 14a | 412.5 µs · 504B · 14a | 18.77 µs · 504B · 14a | 26.5× | — | 7.354 µs · 0B · 0a | 1.537 ms · 386897B · 35892a | 1.221 ms · 258913B · 2002a | 3.392 ms · 658435B · 81545a | 2.474 ms · 382714B · 34975a | — | 1.743 ms · 445473B · 20669a |
| n-queens | 278.1 µs · 120B · 6a | 287.9 µs · 120B · 6a | 31.83 µs · 120B · 6a | 8.74× | — | 6.011 µs · 0B · 0a | 962.5 µs · 234864B · 17784a | 568.1 µs · 14423B · 63a | 1.094 ms · 7424B · 35a | 1.435 ms · 410346B · 5147a | — | 2.023 ms · 766009B · 33371a |
| naive-checksum | 189.3 µs · 0B · 0a | 108.2 µs · 0B · 0a | 8.724 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 613.2 µs · 235753B · 18206a | 477.7 µs · 174768B · 682a | 891.9 µs · 155640B · 19402a | 796 µs · 163816B · 20409a | — | 310.4 µs · 8977B · 2071a |
| permutation-flips | 104 µs · 7680B · 128a | 103.6 µs · 7680B · 128a | 17.05 µs · 7680B · 128a | 6.1× | — | 1.9 ns · 0B · 0a | 560.6 µs · 292858B · 9856a | 233.4 µs · 78808B · 451a | 525.1 µs · 122504B · 765a | 495.5 µs · 111976B · 2368a | — | 1.014 µs · 528B · 13a |
| recursive-fib-20 | 579.5 µs · 0B · 0a | 582.2 µs · 0B · 0a | 47.09 µs · 0B · 0a | 12.3× | 42.72 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.974 ms · 319345B · 28655a | 2.182 ms · 704B · 2a | 2.954 ms · 4680B · 39a | 11.35 ms · 9807909B · 109494a | — | 11.37 ms · 8302723B · 192848a |
| recursive-fib-35 | 792.6 ms · 0B · 0a | 803.5 ms · 0B · 0a | 63.82 ms · 0B · 0a | 12.4× | 58.19 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.601 s · 312797568B · 39088169a | 3.082 s · 971008B · 3793a | 4.031 s · 375376B · 46373a | 15.64 s · 13378018576B · 149349969a | — | — |
| sieve | 15.31 µs · 1048B · 2a | 15.24 µs · 1048B · 2a | 919.8 ns · 1048B · 2a | 16.6× | 1.04 µs · 8B · 1a | 371.9 ns · 0B · 0a | 139 µs · 122504B · 1611a | 50.56 µs · 18416B · 44a | 84.06 µs · 1872B · 25a | 77.65 µs · 5704B · 30a | — | 80.63 µs · 4368B · 795a |
| sort-stress | 387.1 µs · 5136B · 512a | 370.8 µs · 5136B · 512a | 12.73 µs · 5136B · 512a | 30.4× | — | 5.353 µs · 1024B · 2a | 1.3 ms · 270945B · 19965a | 856.7 µs · 36568B · 365a | 1.794 ms · 49104B · 3621a | 1.778 ms · 23448B · 2034a | — | 921.5 µs · 17473B · 1708a |
| spectral-norm | 433.4 µs · 648B · 6a | 353.1 µs · 648B · 6a | 8.305 µs · 648B · 6a | 52.2× | — | 7.047 µs · 576B · 3a | 2.057 ms · 571371B · 54822a | 1.083 ms · 234784B · 925a | 2.438 ms · 275337B · 33729a | 4.751 ms · 2457132B · 52718a | — | 4.249 ms · 2448005B · 74233a |
| string-build | 612.7 µs · 85408B · 4107a | 602 µs · 85408B · 4107a | 475.4 µs · 85408B · 4107a | 1.29× | — | 373.8 µs · 855888B · 5001a | 2.506 ms · 2211272B · 36101a | 2.344 ms · 1078112B · 13859a | 3.179 ms · 1147383B · 26883a | 2.51 ms · 1326242B · 24469a | — | 3.145 ms · 2372792B · 41432a |
| string-compare | 994 µs · 21136B · 1284a | 992.3 µs · 21136B · 1284a | 218.5 µs · 21136B · 1284a | 4.55× | — | 64.75 µs · 9632B · 1585a | 1.669 ms · 296281B · 20528a | 1.135 ms · 59712B · 3431a | 2.326 ms · 50744B · 3848a | 1.849 ms · 209521B · 5520a | — | 2.373 ms · 503613B · 31846a |
| struct-tree-walk | 247.5 µs · 768B · 8a | 247.6 µs · 768B · 8a | 101.9 µs · 768B · 8a | 2.43× | — | 1.9 ns · 0B · 0a | 648.9 µs · 458378B · 5114a | 1.357 ms · 818512B · 11253a | 1.096 ms · 558960B · 6149a | 3.535 ms · 2570664B · 34797a | — | 1.219 µs · 600B · 17a |
| tail-ping-pong | 21.64 µs · 0B · 0a | 21.61 µs · 0B · 0a | 470.5 ns · 0B · 0a | 46× | — | 890.5 ns · 0B · 0a | 108.9 µs · 106112B · 2001a | 37.2 µs · 21856B · 85a | 113.1 µs · 13984B · 1726a | 118.1 µs · 14280B · 1731a | — | 560.4 µs · 348833B · 9016a |
| tail-sum | 21.51 µs · 0B · 0a | 21.88 µs · 0B · 0a | 658.9 ns · 0B · 0a | 32.6× | — | 302.7 ns · 0B · 0a | 108.3 µs · 106112B · 2001a | 35.84 µs · 21856B · 85a | 113.1 µs · 13984B · 1726a | 117.3 µs · 14280B · 1731a | — | 84.39 µs · 4608B · 1017a |
| typed-array-sum | 5.688 µs · 0B · 0a | 5.693 µs · 0B · 0a | 267.2 ns · 0B · 0a | 21.3× | 261.1 ns · 8B · 1a | 1.876 ns · 0B · 0a | 45.26 µs · 94208B · 513a | 8.386 µs · 4000B · 15a | 27.74 µs · 2080B · 238a | 17.39 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.2 µs · 18424B · 2046a | 106.8 µs · 18424B · 2046a | 1.363 µs · 18424B · 2046a | 78.7× | — | 356.1 ns · 0B · 0a | 105.2 µs · 107608B · 2188a | — | 1.003 ms · 447253B · 12735a | 440.8 µs · 199938B · 7772a | — | 101.8 µs · 13545B · 1317a |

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
