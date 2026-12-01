# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.316 µs · 0B · 0a | 8.272 µs · 0B · 0a | 5.353 µs · 0B · 0a | 1.55× | — | 2.271 µs · 1024B · 128a | 39.99 µs · 96289B · 388a | 18.94 µs · 14376B · 256a | 80.51 µs · 78016B · 770a | 15.25 µs · 5712B · 266a | — | 30.52 µs · 2308B · 276a |
| any-add-fused | 6.242 ms · 0B · 0a | 6.182 ms · 0B · 0a | 434.9 µs · 0B · 0a | 14.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.43 ms · 1600926B · 200021a |
| any-add-split | 8.871 ms · 0B · 0a | 8.837 ms · 0B · 0a | 435.9 µs · 0B · 0a | 20.3× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.47 ms · 1600934B · 200021a |
| binary-trees | 1.713 ms · 768B · 8a | 1.712 ms · 768B · 8a | 618 µs · 768B · 8a | 2.77× | — | 290.3 µs · 201936B · 8414a | 3.863 ms · 1468185B · 62877a | 10.27 ms · 6995667B · 92703a | 8.922 ms · 5198703B · 69052a | 27.07 ms · 19457596B · 280714a | — | 29.51 ms · 15128177B · 446106a |
| branch-tree | 1.002 µs · 0B · 0a | 19.56 ns · 0B · 0a | 90.74 ns · 0B · 0a | 11× | 625 ns · 16B · 1a | 160.5 ns · 0B · 0a | 44.63 µs · 95384B · 660a | 15.13 µs · 2464B · 9a | 26.46 µs · 1992B · 196a | 24.57 µs · 2168B · 203a | — | 20.61 µs · 1640B · 219a |
| checked-sum | 5.085 ms · 0B · 0a | 4.69 ms · 0B · 0a | 238.8 µs · 0B · 0a | 21.3× | — | 87.99 µs · 0B · 0a | 16.19 ms · 4090055B · 499991a | — | 32.21 ms · 4780624B · 597520a | 18.35 ms · 3982816B · 497781a | — | 16.14 ms · 1601004B · 200022a |
| closure-counter | 5.22 µs · 64B · 2a | 5.199 µs · 64B · 2a | 920 ns · 64B · 2a | 5.67× | — | 40.11 ns · 0B · 0a | 40.34 µs · 92272B · 261a | 12.96 µs · 152B · 3a | 19.18 µs · 1264B · 13a | 78.98 µs · 58312B · 659a | — | 93.39 µs · 35628B · 922a |
| coroutine-gen | 57.94 µs · 128B · 2a | 58.12 µs · 128B · 2a | 57.97 µs · 128B · 2a | 1× | — | 42.22 µs · 208B · 7a | — | 331.9 µs · 149936B · 649a | 598.9 µs · 330649B · 6719a | 202.2 µs · 91800B · 3646a | — | — |
| fannkuch | 661.9 µs · 34608B · 1442a | 625.8 µs · 34608B · 1442a | 213.8 µs · 34608B · 1442a | 3.1× | — | 35.48 µs · 17280B · 720a | 2.043 ms · 456578B · 25621a | 1.535 ms · 443135B · 1460a | 19.33 ms · 14005334B · 164946a | 3.376 ms · 1367678B · 16944a | — | 4.78 ms · 2501427B · 88439a |
| fnv1a64 | 116.7 µs · 16400B · 2049a | 116 µs · 16400B · 2049a | 1.148 µs · 16400B · 2049a | 102× | — | 902.6 ns · 0B · 0a | 163.5 µs · 120808B · 3838a | — | 1.511 ms · 608258B · 18475a | 393.4 µs · 162921B · 7429a | — | 153.2 µs · 17282B · 2074a |
| host-call | 454 µs · 41752B · 3080a | 466.9 µs · 41752B · 3080a | 469.1 µs · 41752B · 3080a | 0.968× | — | 3.315 µs · 0B · 0a | 181.4 µs · 139264B · 3073a | 135.1 µs · 22536B · 1079a | 798.1 µs · 158049B · 14585a | 108.7 µs · 14920B · 1799a | — | 583.1 µs · 340639B · 9231a |
| i64-wide-fib | 26.63 ms · 2913456B · 364178a | 19.87 ms · 1942304B · 242785a | 683.6 µs · 16B · 1a | 39× | — | 239.3 µs · 0B · 0a | 24.03 µs · 90520B · 52a | — | 161.5 ms · 64193352B · 1942306a | 347.7 ms · 253472816B · 4248842a | — | 134.3 ms · 98686650B · 2138708a |
| indirect-recursive-fib | 979.5 µs · 0B · 0a | 972.4 µs · 0B · 0a | 60.5 µs · 0B · 0a | 16.2× | 109.4 µs · 8B · 1a | 36.29 µs · 0B · 0a | 2.075 ms · 319346B · 28655a | 1.975 ms · 704B · 2a | 2.562 ms · 4680B · 39a | 11.35 ms · 10158188B · 109494a | — | 25.02 ms · 13061284B · 394061a |
| iterative-fib | 886.7 ns · 0B · 0a | 877 ns · 0B · 0a | 85.26 ns · 0B · 0a | 10.4× | 85.7 ns · 8B · 1a | 11.89 ns · 0B · 0a | 24.57 µs · 90592B · 61a | 1.146 µs · 160B · 0a | 4.269 µs · 368B · 20a | 6.133 µs · 2448B · 88a | — | 6.127 µs · 944B · 81a |
| mandelbrot | 227.6 µs · 0B · 0a | 191.1 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.2× | — | 6.322 µs · 0B · 0a | 973.1 µs · 292345B · 25008a | 477.4 µs · 169408B · 661a | 8.124 ms · 5558648B · 104191a | 1.517 ms · 324978B · 23643a | — | 1.531 ms · 365400B · 22513a |
| map-churn | 2.427 ms · 786608B · 49a | 2.423 ms · 786608B · 49a | 645.2 µs · 786608B · 49a | 3.76× | — | 686.4 µs · 19024B · 5a | — | 11.6 ms · 7213825B · 6564a | 16.24 ms · 2369304B · 176707a | — | — | 54.93 ms · 24395152B · 725811a |
| map-iter | 3.019 ms · 249040B · 24645a | 3.021 ms · 249040B · 24645a | 2.963 ms · 249040B · 24645a | 1.02× | — | 535 µs · 19024B · 5a | — | 12.3 ms · 6177859B · 26325a | 22.41 ms · 13957136B · 201529a | — | — | 6.044 ms · 972940B · 93724a |
| map-ops | 60.35 µs · 12976B · 4a | 60.33 µs · 12976B · 4a | 11.3 µs · 12976B · 4a | 5.34× | — | 10.79 µs · 4904B · 3a | — | 276.4 µs · 114328B · 198a | 390.2 µs · 66728B · 4078a | — | — | 1.188 ms · 501525B · 15813a |
| map-string | 6.541 ms · 174184B · 9244a | 6.567 ms · 174184B · 9244a | 2.086 ms · 791448B · 13011a | 3.14× | — | 1.111 ms · 52632B · 2112a | 8.289 ms · 1463600B · 126292a | 9.459 ms · 967181B · 9917a | 16.51 ms · 590601B · 59508a | 8.832 ms · 1037298B · 80209a | — | 9.328 ms · 1281240B · 94104a |
| mat-mul | 312.2 µs · 6216B · 6a | 311.2 µs · 6216B · 6a | 8.784 µs · 6216B · 6a | 35.5× | — | 5.348 µs · 6144B · 3a | 1.374 ms · 431714B · 34871a | 652.4 µs · 143168B · 478a | 1.197 ms · 61304B · 537a | 1.46 ms · 90712B · 9350a | — | 927.4 µs · 36615B · 6036a |
| n-body | 498.1 µs · 504B · 14a | 413.9 µs · 504B · 14a | 18.72 µs · 504B · 14a | 26.6× | — | 7.344 µs · 0B · 0a | 1.535 ms · 386897B · 35892a | 1.206 ms · 258914B · 2002a | 3.399 ms · 658435B · 81545a | 2.458 ms · 382714B · 34975a | — | 1.743 ms · 445459B · 20669a |
| n-queens | 274.5 µs · 120B · 6a | 317.3 µs · 120B · 6a | 31.69 µs · 120B · 6a | 8.66× | — | 6.001 µs · 0B · 0a | 971.1 µs · 234865B · 17784a | 567.8 µs · 14423B · 63a | 1.108 ms · 7424B · 35a | 1.449 ms · 410346B · 5147a | — | 2.022 ms · 765999B · 33371a |
| naive-checksum | 189 µs · 0B · 0a | 107.3 µs · 0B · 0a | 8.758 µs · 0B · 0a | 21.6× | — | 2.76 µs · 0B · 0a | 623.7 µs · 235753B · 18206a | 469.7 µs · 174768B · 682a | 902.8 µs · 155641B · 19402a | 808.4 µs · 163816B · 20409a | — | 311.6 µs · 8977B · 2071a |
| permutation-flips | 104 µs · 7680B · 128a | 103.7 µs · 7680B · 128a | 17.07 µs · 7680B · 128a | 6.09× | — | 1.875 ns · 0B · 0a | 556 µs · 292857B · 9856a | 233.6 µs · 78808B · 451a | 531.8 µs · 122504B · 765a | 496.9 µs · 111976B · 2368a | — | 1.07 µs · 528B · 13a |
| recursive-fib-20 | 575.5 µs · 0B · 0a | 580.6 µs · 0B · 0a | 47.24 µs · 0B · 0a | 12.2× | 42.71 µs · 8B · 1a | 21.48 µs · 0B · 0a | 1.972 ms · 319346B · 28655a | 2.164 ms · 704B · 2a | 2.998 ms · 4680B · 39a | 11.4 ms · 9807915B · 109494a | — | 10.77 ms · 8302669B · 192847a |
| recursive-fib-35 | 810.1 ms · 0B · 0a | 795.6 ms · 0B · 0a | 63.89 ms · 0B · 0a | 12.7× | 58.21 ms · 8B · 1a | 29.14 ms · 0B · 0a | 2.617 s · 312797568B · 39088168a | 2.959 s · 971008B · 3793a | 4.08 s · 375376B · 46373a | 15.59 s · 13378017216B · 149349954a | — | — |
| sieve | 15.17 µs · 1048B · 2a | 15.12 µs · 1048B · 2a | 919.6 ns · 1048B · 2a | 16.5× | 1.023 µs · 8B · 1a | 351.7 ns · 0B · 0a | 138.6 µs · 122504B · 1611a | 50.34 µs · 18416B · 44a | 84.24 µs · 1872B · 25a | 76.27 µs · 5704B · 30a | — | 81.71 µs · 4368B · 795a |
| sort-stress | 388.5 µs · 5136B · 512a | 370.2 µs · 5136B · 512a | 12.72 µs · 5136B · 512a | 30.5× | — | 5.795 µs · 1024B · 2a | 1.31 ms · 270945B · 19965a | 853.1 µs · 36568B · 365a | 1.803 ms · 49104B · 3621a | 1.77 ms · 23448B · 2034a | — | 927.9 µs · 17474B · 1708a |
| spectral-norm | 431.5 µs · 648B · 6a | 348.4 µs · 648B · 6a | 8.452 µs · 648B · 6a | 51× | — | 7.042 µs · 576B · 3a | 2.109 ms · 571370B · 54822a | 1.075 ms · 234784B · 925a | 2.513 ms · 275337B · 33729a | 4.653 ms · 2457139B · 52718a | — | 4.22 ms · 2447999B · 74233a |
| string-build | 614.7 µs · 85408B · 4107a | 600.6 µs · 85408B · 4107a | 559.5 µs · 85408B · 4107a | 1.1× | — | 356.9 µs · 855889B · 5001a | 2.413 ms · 2211272B · 36101a | 2.288 ms · 1078112B · 13859a | 3.168 ms · 1147382B · 26883a | 2.475 ms · 1326243B · 24469a | — | 3.07 ms · 2372788B · 41432a |
| string-compare | 1.003 ms · 21136B · 1284a | 1 ms · 21136B · 1284a | 217 µs · 21136B · 1284a | 4.62× | — | 63.78 µs · 9632B · 1585a | 1.689 ms · 296281B · 20528a | 1.137 ms · 59712B · 3431a | 2.337 ms · 50744B · 3848a | 1.837 ms · 209521B · 5520a | — | 2.367 ms · 503611B · 31846a |
| struct-tree-walk | 257.4 µs · 768B · 8a | 257.5 µs · 768B · 8a | 112 µs · 768B · 8a | 2.3× | — | 1.876 ns · 0B · 0a | 649.2 µs · 458378B · 5114a | 1.352 ms · 818512B · 11253a | 1.092 ms · 558960B · 6149a | 3.415 ms · 2570663B · 34797a | — | 1.249 µs · 600B · 17a |
| tail-ping-pong | 21.67 µs · 0B · 0a | 21.65 µs · 0B · 0a | 479.4 ns · 0B · 0a | 45.2× | — | 891.2 ns · 0B · 0a | 108.2 µs · 106112B · 2001a | 35.32 µs · 21856B · 85a | 111.9 µs · 13984B · 1726a | 119.3 µs · 14280B · 1731a | — | 560.1 µs · 348836B · 9016a |
| tail-sum | 21.67 µs · 0B · 0a | 21.57 µs · 0B · 0a | 674.1 ns · 0B · 0a | 32.1× | — | 305.7 ns · 0B · 0a | 112.1 µs · 106112B · 2001a | 35.52 µs · 21856B · 85a | 112.3 µs · 13984B · 1726a | 119.5 µs · 14280B · 1731a | — | 84.78 µs · 4608B · 1017a |
| typed-array-sum | 5.578 µs · 0B · 0a | 5.658 µs · 0B · 0a | 263.5 ns · 0B · 0a | 21.2× | 266.8 ns · 8B · 1a | 1.88 ns · 0B · 0a | 45.14 µs · 94208B · 513a | 8.267 µs · 3999B · 15a | 27.62 µs · 2080B · 238a | 17.33 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.4 µs · 18424B · 2046a | 105.1 µs · 18424B · 2046a | 1.299 µs · 18424B · 2046a | 81.2× | — | 360.7 ns · 0B · 0a | 103.7 µs · 107608B · 2188a | — | 995.2 µs · 447258B · 12736a | 432.8 µs · 199938B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
