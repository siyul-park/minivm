# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.329 µs · 0B · 0a | 8.301 µs · 0B · 0a | 5.28 µs · 0B · 0a | 1.58× | — | 2.222 µs · 1024B · 128a | 37.43 µs · 96288B · 388a | 17.37 µs · 14376B · 256a | 75.37 µs · 78016B · 770a | 14.81 µs · 5712B · 266a | — | 31.21 µs · 2308B · 276a |
| any-add-fused | 5.792 ms · 0B · 0a | 5.724 ms · 0B · 0a | 145.5 µs · 0B · 0a | 39.8× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.63 ms · 1600925B · 200021a |
| any-add-split | 8.13 ms · 0B · 0a | 5.743 ms · 0B · 0a | 146.1 µs · 0B · 0a | 55.7× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.76 ms · 1600964B · 200021a |
| binary-trees | 1.733 ms · 768B · 8a | 1.73 ms · 768B · 8a | 615.3 µs · 768B · 8a | 2.82× | — | 296.7 µs · 201936B · 8414a | 3.979 ms · 1468183B · 62877a | 10.41 ms · 6995666B · 92703a | 9.152 ms · 5198697B · 69052a | 27.64 ms · 19457575B · 280714a | — | 30.6 ms · 15128168B · 446106a |
| branch-tree | 965.7 ns · 0B · 0a | 18.87 ns · 0B · 0a | 91.29 ns · 0B · 0a | 10.6× | 626.1 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.82 µs · 95385B · 660a | 15.82 µs · 2464B · 9a | 26.88 µs · 1992B · 196a | 24.88 µs · 2168B · 203a | — | 20.75 µs · 1640B · 219a |
| checked-sum | 5.07 ms · 0B · 0a | 4.711 ms · 0B · 0a | 238.5 µs · 0B · 0a | 21.3× | — | 87.97 µs · 0B · 0a | 15.91 ms · 4090048B · 499991a | — | 32.37 ms · 4780625B · 597520a | 18.26 ms · 3982813B · 497781a | — | 16.46 ms · 1601001B · 200022a |
| closure-counter | 5.182 µs · 64B · 2a | 5.198 µs · 64B · 2a | 924 ns · 64B · 2a | 5.61× | — | 40.11 ns · 0B · 0a | 41.44 µs · 92272B · 261a | 13.21 µs · 152B · 3a | 19.4 µs · 1264B · 13a | 80.83 µs · 58312B · 659a | — | 93.96 µs · 35628B · 922a |
| coroutine-gen | 56.2 µs · 128B · 2a | 56.3 µs · 128B · 2a | 56.2 µs · 128B · 2a | 1× | — | 43.05 µs · 208B · 7a | — | 330.4 µs · 149936B · 649a | 605.8 µs · 330650B · 6719a | 201.9 µs · 91800B · 3646a | — | — |
| fannkuch | 661.9 µs · 34608B · 1442a | 631.7 µs · 34608B · 1442a | 213.4 µs · 34608B · 1442a | 3.1× | — | 35.6 µs · 17280B · 720a | 2.073 ms · 456578B · 25621a | 1.549 ms · 443137B · 1460a | 19.39 ms · 14005353B · 164946a | 3.379 ms · 1367677B · 16944a | — | 4.881 ms · 2501424B · 88439a |
| fnv1a64 | 119.2 µs · 16400B · 2049a | 119.9 µs · 16400B · 2049a | 1.144 µs · 16400B · 2049a | 104× | — | 902.7 ns · 0B · 0a | 162.1 µs · 120808B · 3838a | — | 1.502 ms · 608253B · 18475a | 405.7 µs · 162921B · 7429a | — | 156.6 µs · 17282B · 2074a |
| host-call | 79.37 µs · 0B · 0a | 79.7 µs · 0B · 0a | 79.68 µs · 0B · 0a | 0.996× | — | 3.313 µs · 0B · 0a | 182.1 µs · 139264B · 3073a | 135.3 µs · 22536B · 1079a | 849.5 µs · 158048B · 14585a | 110.4 µs · 14920B · 1799a | — | 611.2 µs · 340635B · 9231a |
| i64-wide-fib | 27.67 ms · 2913456B · 364178a | 20.81 ms · 1942304B · 242785a | 681.4 µs · 16B · 1a | 40.6× | — | 238.8 µs · 0B · 0a | 22.99 µs · 90520B · 52a | — | 162.4 ms · 64193256B · 1942305a | 347.2 ms · 253473008B · 4248841a | — | 133.8 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 975.3 µs · 0B · 0a | 975.5 µs · 0B · 0a | 60.47 µs · 0B · 0a | 16.1× | 99.22 µs · 8B · 1a | 35.07 µs · 0B · 0a | 2.1 ms · 319345B · 28655a | 1.943 ms · 704B · 2a | 2.572 ms · 4680B · 39a | 11.61 ms · 10158189B · 109494a | — | 26.43 ms · 13061313B · 394061a |
| iterative-fib | 885.2 ns · 0B · 0a | 878.3 ns · 0B · 0a | 84.93 ns · 0B · 0a | 10.4× | 86.24 ns · 8B · 1a | 11.91 ns · 0B · 0a | 26.04 µs · 90592B · 61a | 1.15 µs · 160B · 0a | 4.3 µs · 368B · 20a | 6.202 µs · 2448B · 88a | — | 6.258 µs · 944B · 81a |
| mandelbrot | 228.1 µs · 0B · 0a | 190.5 µs · 0B · 0a | 11.25 µs · 0B · 0a | 20.3× | — | 6.35 µs · 0B · 0a | 963.3 µs · 292345B · 25008a | 485.6 µs · 169408B · 661a | 8.202 ms · 5558658B · 104191a | 1.523 ms · 324978B · 23643a | — | 1.574 ms · 365395B · 22513a |
| map-churn | 2.437 ms · 786608B · 49a | 2.433 ms · 786608B · 49a | 641.1 µs · 786608B · 49a | 3.8× | — | 685.5 µs · 19024B · 5a | — | 11.44 ms · 7213833B · 6564a | 15.92 ms · 2369293B · 176707a | — | — | 55.54 ms · 24395120B · 725811a |
| map-iter | 3.042 ms · 249040B · 24645a | 3.032 ms · 249040B · 24645a | 2.984 ms · 249040B · 24645a | 1.02× | — | 535 µs · 19024B · 5a | — | 12.34 ms · 6177856B · 26325a | 22.83 ms · 13957110B · 201529a | — | — | 6.192 ms · 972936B · 93724a |
| map-ops | 60.43 µs · 12976B · 4a | 60.58 µs · 12976B · 4a | 11.4 µs · 12976B · 4a | 5.3× | — | 10.87 µs · 4904B · 3a | — | 276.2 µs · 114328B · 198a | 391.1 µs · 66728B · 4078a | — | — | 1.216 ms · 501516B · 15813a |
| map-string | 6.55 ms · 174184B · 9244a | 6.586 ms · 174184B · 9244a | 2.075 ms · 564416B · 11899a | 3.16× | — | 1.113 ms · 52632B · 2112a | 8.413 ms · 1463606B · 126292a | 9.451 ms · 967160B · 9917a | 16.49 ms · 590598B · 59508a | 8.938 ms · 1037300B · 80209a | — | 9.558 ms · 1281228B · 94104a |
| mat-mul | 313.4 µs · 6216B · 6a | 312.1 µs · 6216B · 6a | 8.503 µs · 6216B · 6a | 36.9× | — | 5.407 µs · 6144B · 3a | 1.391 ms · 431714B · 34871a | 657.3 µs · 143168B · 478a | 1.195 ms · 61304B · 537a | 1.478 ms · 90712B · 9350a | — | 927.3 µs · 36615B · 6036a |
| n-body | 502.9 µs · 504B · 14a | 415.8 µs · 504B · 14a | 18.74 µs · 504B · 14a | 26.8× | — | 7.343 µs · 0B · 0a | 1.552 ms · 386898B · 35892a | 1.214 ms · 258913B · 2002a | 3.414 ms · 658435B · 81545a | 2.456 ms · 382715B · 34975a | — | 1.79 ms · 445467B · 20669a |
| n-queens | 276.6 µs · 120B · 6a | 319.9 µs · 120B · 6a | 31.32 µs · 120B · 6a | 8.83× | — | 5.991 µs · 0B · 0a | 972.4 µs · 234865B · 17784a | 582.2 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.449 ms · 410346B · 5147a | — | 2.022 ms · 766006B · 33371a |
| naive-checksum | 189.1 µs · 0B · 0a | 108.4 µs · 0B · 0a | 8.732 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 621.6 µs · 235753B · 18206a | 473.2 µs · 174768B · 682a | 909.7 µs · 155640B · 19402a | 800.4 µs · 163817B · 20409a | — | 312.3 µs · 8977B · 2071a |
| permutation-flips | 104.8 µs · 7680B · 128a | 104.8 µs · 7680B · 128a | 17.11 µs · 7680B · 128a | 6.13× | — | 1.865 ns · 0B · 0a | 563.8 µs · 292857B · 9856a | 234.1 µs · 78808B · 451a | 532.4 µs · 122504B · 765a | 500.9 µs · 111976B · 2368a | — | 1.081 µs · 528B · 13a |
| recursive-fib-20 | 576 µs · 0B · 0a | 581.9 µs · 0B · 0a | 47.21 µs · 0B · 0a | 12.2× | 42.71 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.991 ms · 319345B · 28655a | 2.161 ms · 704B · 2a | 2.995 ms · 4680B · 39a | 11.7 ms · 9807918B · 109494a | — | 11.62 ms · 8302725B · 192848a |
| recursive-fib-35 | 785.6 ms · 0B · 0a | 791.5 ms · 0B · 0a | 63.84 ms · 0B · 0a | 12.3× | 58.22 ms · 8B · 1a | 29.17 ms · 0B · 0a | 2.683 s · 312797248B · 39088167a | 3.053 s · 971008B · 3793a | 4.078 s · 375360B · 46373a | 15.9 s · 13378016288B · 149349951a | — | — |
| sieve | 15.15 µs · 1048B · 2a | 15.07 µs · 1048B · 2a | 905 ns · 1048B · 2a | 16.7× | 1.043 µs · 8B · 1a | 350.8 ns · 0B · 0a | 138.9 µs · 122504B · 1611a | 50.75 µs · 18416B · 44a | 84.03 µs · 1872B · 25a | 76.4 µs · 5704B · 30a | — | 81.78 µs · 4368B · 795a |
| sort-stress | 390.2 µs · 5136B · 512a | 372.5 µs · 5136B · 512a | 12.88 µs · 5136B · 512a | 30.3× | — | 5.789 µs · 1024B · 2a | 1.315 ms · 270945B · 19965a | 855.4 µs · 36567B · 365a | 1.802 ms · 49104B · 3621a | 1.771 ms · 23448B · 2034a | — | 927.3 µs · 17473B · 1708a |
| spectral-norm | 427.6 µs · 648B · 6a | 344.6 µs · 648B · 6a | 8.746 µs · 648B · 6a | 48.9× | — | 7.066 µs · 576B · 3a | 2.119 ms · 571371B · 54822a | 1.076 ms · 234784B · 925a | 2.536 ms · 275337B · 33729a | 4.719 ms · 2457135B · 52718a | — | 4.344 ms · 2448031B · 74233a |
| string-build | 632.3 µs · 85408B · 4107a | 605.6 µs · 85408B · 4107a | 536.3 µs · 85408B · 4107a | 1.18× | — | 364.6 µs · 855890B · 5001a | 2.424 ms · 2211274B · 36101a | 2.309 ms · 1078112B · 13859a | 3.176 ms · 1147384B · 26883a | 2.647 ms · 1326247B · 24469a | — | 3.166 ms · 2372790B · 41432a |
| string-compare | 995.5 µs · 21136B · 1284a | 992.9 µs · 21136B · 1284a | 214.7 µs · 21136B · 1284a | 4.64× | — | 64.34 µs · 9632B · 1585a | 1.7 ms · 296281B · 20528a | 1.142 ms · 59712B · 3431a | 2.338 ms · 50744B · 3848a | 1.872 ms · 209521B · 5520a | — | 2.41 ms · 503612B · 31846a |
| struct-tree-walk | 258.9 µs · 768B · 8a | 258.9 µs · 768B · 8a | 111.6 µs · 768B · 8a | 2.32× | — | 1.864 ns · 0B · 0a | 651.6 µs · 458378B · 5114a | 1.383 ms · 818512B · 11253a | 1.103 ms · 558960B · 6149a | 3.52 ms · 2570665B · 34797a | — | 1.269 µs · 600B · 17a |
| tail-ping-pong | 21.7 µs · 0B · 0a | 21.64 µs · 0B · 0a | 469.9 ns · 0B · 0a | 46.2× | — | 891.6 ns · 0B · 0a | 110.2 µs · 106112B · 2001a | 35.54 µs · 21855B · 85a | 112.8 µs · 13984B · 1726a | 120.2 µs · 14280B · 1731a | — | 569.8 µs · 348836B · 9016a |
| tail-sum | 21.71 µs · 0B · 0a | 21.54 µs · 0B · 0a | 675 ns · 0B · 0a | 32.2× | — | 300.9 ns · 0B · 0a | 108.3 µs · 106112B · 2001a | 35.49 µs · 21856B · 85a | 113.7 µs · 13984B · 1726a | 120.1 µs · 14280B · 1731a | — | 85.71 µs · 4608B · 1017a |
| typed-array-sum | 5.71 µs · 0B · 0a | 5.673 µs · 0B · 0a | 262.1 ns · 0B · 0a | 21.8× | 266.3 ns · 8B · 1a | 1.864 ns · 0B · 0a | 45.23 µs · 94208B · 513a | 8.346 µs · 4000B · 15a | 27.37 µs · 2080B · 238a | 17.42 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.8 µs · 18424B · 2046a | 105.7 µs · 18424B · 2046a | 1.294 µs · 18424B · 2046a | 82.5× | — | 360.2 ns · 0B · 0a | 103.1 µs · 107608B · 2188a | — | 1.02 ms · 447250B · 12735a | 442.7 µs · 199937B · 7772a | — | 104 µs · 13545B · 1317a |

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
