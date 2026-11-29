# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.204 µs · 0B · 0a | 8.189 µs · 0B · 0a | 5.356 µs · 0B · 0a | 1.53× | — | 2.194 µs · 1024B · 128a | 37.93 µs · 96288B · 388a | 17.99 µs · 14376B · 256a | 72.91 µs · 78016B · 770a | 14.47 µs · 5712B · 266a | — | 30.88 µs · 2308B · 276a |
| binary-trees | 1.711 ms · 768B · 8a | 1.713 ms · 768B · 8a | 617.3 µs · 768B · 8a | 2.77× | — | 325.8 µs · 201936B · 8414a | 4.31 ms · 1468198B · 62877a | 10.93 ms · 6995875B · 92703a | 9.032 ms · 5198691B · 69052a | 27.86 ms · 19457602B · 280714a | — | 28.87 ms · 15128172B · 446106a |
| branch-tree | 950.3 ns · 0B · 0a | 16.16 ns · 0B · 0a | 84.66 ns · 0B · 0a | 11.2× | 627.9 ns · 16B · 1a | 161.2 ns · 0B · 0a | 46.15 µs · 95384B · 660a | 15.21 µs · 2464B · 9a | 26.39 µs · 1992B · 196a | 23.89 µs · 2168B · 203a | — | 20.48 µs · 1640B · 219a |
| checked-sum | 5.098 ms · 0B · 0a | 4.68 ms · 0B · 0a | 238.8 µs · 0B · 0a | 21.3× | — | 87.95 µs · 0B · 0a | 16.09 ms · 4090061B · 499991a | — | 31.9 ms · 4780633B · 597520a | 17.4 ms · 3982818B · 497781a | — | 16.1 ms · 1600979B · 200022a |
| closure-counter | 5.154 µs · 64B · 2a | 5.197 µs · 64B · 2a | 909.5 ns · 64B · 2a | 5.67× | — | 40.46 ns · 0B · 0a | 40.75 µs · 92272B · 261a | 13.05 µs · 151B · 3a | 18.98 µs · 1264B · 13a | 81.27 µs · 58312B · 659a | — | 90.42 µs · 35629B · 922a |
| coroutine-gen | 58.04 µs · 128B · 2a | 58.12 µs · 128B · 2a | 58.22 µs · 128B · 2a | 0.997× | — | 42.17 µs · 208B · 7a | — | 330.8 µs · 149936B · 649a | 613.9 µs · 330649B · 6719a | 200.8 µs · 91800B · 3646a | — | — |
| fannkuch | 657.6 µs · 34608B · 1442a | 630.2 µs · 34608B · 1442a | 218.5 µs · 34608B · 1442a | 3.01× | — | 36.27 µs · 17280B · 720a | 2.027 ms · 456578B · 25621a | 1.558 ms · 443135B · 1460a | 19.95 ms · 14005352B · 164946a | 3.374 ms · 1367676B · 16944a | — | 4.775 ms · 2501436B · 88439a |
| fnv1a64 | 114 µs · 16400B · 2049a | 113.6 µs · 16400B · 2049a | 1.15 µs · 16400B · 2049a | 99.2× | — | 902.3 ns · 0B · 0a | 163 µs · 120808B · 3838a | — | 1.43 ms · 608261B · 18475a | 390.6 µs · 162920B · 7429a | — | 154.1 µs · 17282B · 2074a |
| host-call | 459.1 µs · 41752B · 3080a | 475.9 µs · 41752B · 3080a | 474.8 µs · 41752B · 3080a | 0.967× | — | 3.312 µs · 0B · 0a | 180.3 µs · 139264B · 3073a | 130 µs · 22536B · 1079a | 780 µs · 158048B · 14585a | 106.2 µs · 14920B · 1799a | — | 571.6 µs · 340640B · 9231a |
| i64-wide-fib | 26.72 ms · 2913456B · 364178a | 20.18 ms · 1942304B · 242785a | 680.1 µs · 16B · 1a | 39.3× | — | 239 µs · 0B · 0a | 24.55 µs · 90520B · 52a | — | 156 ms · 64193280B · 1942305a | 350 ms · 253472704B · 4248840a | — | 127.2 ms · 98686581B · 2138708a |
| indirect-recursive-fib | 972.2 µs · 0B · 0a | 971 µs · 0B · 0a | 60.51 µs · 0B · 0a | 16.1× | 99.22 µs · 8B · 1a | 34.79 µs · 0B · 0a | 2.068 ms · 319345B · 28655a | 1.949 ms · 703B · 2a | 2.468 ms · 4680B · 39a | 11.69 ms · 10158193B · 109494a | — | 24.25 ms · 13061320B · 394061a |
| iterative-fib | 888.2 ns · 0B · 0a | 876.3 ns · 0B · 0a | 82.12 ns · 0B · 0a | 10.8× | 85.46 ns · 8B · 1a | 12.47 ns · 0B · 0a | 24.43 µs · 90592B · 61a | 1.16 µs · 159B · 0a | 4.234 µs · 368B · 20a | 6.529 µs · 2448B · 88a | — | 6.206 µs · 944B · 81a |
| mandelbrot | 227.3 µs · 0B · 0a | 191.2 µs · 0B · 0a | 11.29 µs · 0B · 0a | 20.1× | — | 6.348 µs · 0B · 0a | 969.6 µs · 292346B · 25008a | 489.2 µs · 169408B · 661a | 8.183 ms · 5558652B · 104191a | 1.503 ms · 324978B · 23643a | — | 1.525 ms · 365399B · 22513a |
| map-churn | 2.452 ms · 786608B · 49a | 2.457 ms · 786608B · 49a | 651.8 µs · 786608B · 49a | 3.76× | — | 686.2 µs · 19024B · 5a | — | 11.52 ms · 7213814B · 6563a | 15.59 ms · 2369294B · 176707a | — | — | 54.71 ms · 24395160B · 725811a |
| map-iter | 3.077 ms · 249040B · 24645a | 3.052 ms · 249040B · 24645a | 3.082 ms · 249040B · 24645a | 0.999× | — | 536.2 µs · 19024B · 5a | — | 12.59 ms · 6177877B · 26325a | 23 ms · 13957106B · 201529a | — | — | 5.982 ms · 972940B · 93724a |
| map-ops | 60.81 µs · 12976B · 4a | 60.72 µs · 12976B · 4a | 11.58 µs · 12976B · 4a | 5.25× | — | 10.94 µs · 4904B · 3a | — | 281.9 µs · 114327B · 198a | 378.8 µs · 66728B · 4078a | — | — | 1.126 ms · 501523B · 15813a |
| map-string | 6.476 ms · 174184B · 9244a | 6.521 ms · 174184B · 9244a | 2.098 ms · 788648B · 14421a | 3.09× | — | 1.113 ms · 52632B · 2112a | 8.229 ms · 1463603B · 126292a | 9.511 ms · 967116B · 9917a | 16.06 ms · 590610B · 59508a | 8.777 ms · 1037333B · 80210a | — | 9.332 ms · 1281230B · 94104a |
| mat-mul | 312.6 µs · 6216B · 6a | 313.5 µs · 6216B · 6a | 8.577 µs · 6216B · 6a | 36.4× | — | 5.466 µs · 6144B · 3a | 1.4 ms · 431714B · 34871a | 669.9 µs · 143168B · 478a | 1.209 ms · 61304B · 537a | 1.454 ms · 90712B · 9350a | — | 925.6 µs · 36614B · 6036a |
| n-body | 500.1 µs · 504B · 14a | 412.2 µs · 504B · 14a | 18.91 µs · 504B · 14a | 26.4× | — | 7.362 µs · 0B · 0a | 1.518 ms · 386897B · 35892a | 1.219 ms · 258913B · 2002a | 3.275 ms · 658435B · 81545a | 2.433 ms · 382714B · 34975a | — | 1.752 ms · 445466B · 20669a |
| n-queens | 277.9 µs · 120B · 6a | 278.4 µs · 120B · 6a | 31.75 µs · 120B · 6a | 8.75× | — | 6.007 µs · 0B · 0a | 951.6 µs · 234865B · 17784a | 569.4 µs · 14423B · 63a | 1.092 ms · 7424B · 35a | 1.431 ms · 410345B · 5147a | — | 2.01 ms · 766003B · 33371a |
| naive-checksum | 189.3 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.733 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 603.8 µs · 235753B · 18206a | 479.6 µs · 174768B · 682a | 870.6 µs · 155640B · 19402a | 770 µs · 163816B · 20409a | — | 311.1 µs · 8977B · 2071a |
| permutation-flips | 103.1 µs · 7680B · 128a | 103.1 µs · 7680B · 128a | 17.23 µs · 7680B · 128a | 5.98× | — | 1.877 ns · 0B · 0a | 569.9 µs · 292858B · 9856a | 235.4 µs · 78808B · 451a | 528 µs · 122504B · 765a | 500.7 µs · 111976B · 2368a | — | 1.019 µs · 528B · 13a |
| recursive-fib-20 | 580.6 µs · 0B · 0a | 581.3 µs · 0B · 0a | 47.3 µs · 0B · 0a | 12.3× | 42.78 µs · 8B · 1a | 21.55 µs · 0B · 0a | 1.966 ms · 319346B · 28655a | 2.175 ms · 704B · 2a | 3.031 ms · 4680B · 39a | 11.54 ms · 9807922B · 109494a | — | 11.56 ms · 8302699B · 192848a |
| recursive-fib-35 | 792.8 ms · 0B · 0a | 791.7 ms · 0B · 0a | 63.94 ms · 0B · 0a | 12.4× | 58.2 ms · 8B · 1a | 29.17 ms · 0B · 0a | 2.557 s · 312797408B · 39088168a | 2.968 s · 971008B · 3793a | 4.021 s · 375376B · 46373a | 16.01 s · 13378019200B · 149349978a | — | — |
| sieve | 15.22 µs · 1048B · 2a | 15.24 µs · 1048B · 2a | 956.3 ns · 1048B · 2a | 15.9× | 1.033 µs · 8B · 1a | 371.9 ns · 0B · 0a | 143.2 µs · 122504B · 1611a | 51.19 µs · 18416B · 44a | 83.97 µs · 1872B · 25a | 77.34 µs · 5704B · 30a | — | 80.99 µs · 4368B · 795a |
| sort-stress | 386.8 µs · 5136B · 512a | 369.7 µs · 5136B · 512a | 12.84 µs · 5136B · 512a | 30.1× | — | 5.401 µs · 1024B · 2a | 1.255 ms · 270945B · 19965a | 845.6 µs · 36568B · 365a | 1.785 ms · 49104B · 3621a | 1.772 ms · 23448B · 2034a | — | 927.1 µs · 17475B · 1708a |
| spectral-norm | 437.2 µs · 648B · 6a | 348.4 µs · 648B · 6a | 8.626 µs · 648B · 6a | 50.7× | — | 7.042 µs · 576B · 3a | 2.098 ms · 571370B · 54822a | 1.083 ms · 234784B · 925a | 2.461 ms · 275337B · 33729a | 4.667 ms · 2457137B · 52718a | — | 4.248 ms · 2448006B · 74233a |
| string-build | 610.7 µs · 85408B · 4107a | 590.7 µs · 85408B · 4107a | 475.4 µs · 85408B · 4107a | 1.28× | — | 372.6 µs · 855890B · 5001a | 2.433 ms · 2211274B · 36101a | 2.358 ms · 1078111B · 13859a | 3.164 ms · 1147382B · 26883a | 2.509 ms · 1326242B · 24469a | — | 3.153 ms · 2372786B · 41432a |
| string-compare | 995.2 µs · 21136B · 1284a | 994 µs · 21136B · 1284a | 218.7 µs · 21136B · 1284a | 4.55× | — | 63.05 µs · 9632B · 1585a | 1.694 ms · 296282B · 20528a | 1.131 ms · 59712B · 3431a | 2.335 ms · 50744B · 3848a | 1.846 ms · 209521B · 5520a | — | 2.39 ms · 503613B · 31846a |
| struct-tree-walk | 257.8 µs · 768B · 8a | 258 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.33× | — | 1.864 ns · 0B · 0a | 648.2 µs · 458379B · 5114a | 1.404 ms · 818511B · 11253a | 1.099 ms · 558960B · 6149a | 3.513 ms · 2570664B · 34797a | — | 1.2 µs · 600B · 17a |
| tail-ping-pong | 21.72 µs · 0B · 0a | 21.69 µs · 0B · 0a | 483 ns · 0B · 0a | 45× | — | 891.1 ns · 0B · 0a | 108.9 µs · 106112B · 2001a | 35.86 µs · 21856B · 85a | 111.2 µs · 13984B · 1726a | 116.2 µs · 14280B · 1731a | — | 554.1 µs · 348834B · 9016a |
| tail-sum | 21.76 µs · 0B · 0a | 21.67 µs · 0B · 0a | 662.4 ns · 0B · 0a | 32.8× | — | 302.6 ns · 0B · 0a | 111.3 µs · 106112B · 2001a | 36.49 µs · 21856B · 85a | 111.3 µs · 13984B · 1726a | 115.9 µs · 14280B · 1731a | — | 83.86 µs · 4608B · 1017a |
| typed-array-sum | 5.675 µs · 0B · 0a | 5.714 µs · 0B · 0a | 264.1 ns · 0B · 0a | 21.5× | 266.7 ns · 8B · 1a | 1.863 ns · 0B · 0a | 45.29 µs · 94208B · 513a | 8.638 µs · 4000B · 15a | 27.34 µs · 2080B · 238a | 17.16 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104 µs · 18424B · 2046a | 105.1 µs · 18424B · 2046a | 1.341 µs · 18424B · 2046a | 77.6× | — | 356.1 ns · 0B · 0a | 104.9 µs · 107608B · 2188a | — | 982.6 µs · 447257B · 12736a | 431.1 µs · 199938B · 7772a | — | 102.2 µs · 13545B · 1317a |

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
