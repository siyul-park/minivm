# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.162 µs · 0B · 0a | 8.121 µs · 0B · 0a | 5.323 µs · 0B · 0a | 1.53× | — | 2.25 µs · 1024B · 128a | 37.27 µs · 96289B · 388a | 18.19 µs · 14376B · 256a | 73.79 µs · 78016B · 770a | 14.74 µs · 5712B · 266a | — | 30.93 µs · 2308B · 276a |
| any-add-fused | 5.796 ms · 0B · 0a | 5.799 ms · 0B · 0a | 145.6 µs · 0B · 0a | 39.8× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1600913B · 200021a |
| any-add-split | 8.205 ms · 0B · 0a | 5.774 ms · 0B · 0a | 147.6 µs · 0B · 0a | 55.6× | — | 42.97 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600995B · 200021a |
| binary-trees | 1.696 ms · 768B · 8a | 1.69 ms · 768B · 8a | 618.9 µs · 768B · 8a | 2.74× | — | 298 µs · 201936B · 8414a | 3.913 ms · 1468183B · 62877a | 10.5 ms · 6995680B · 92703a | 9.03 ms · 5198694B · 69052a | 27.36 ms · 19457600B · 280714a | — | 30.1 ms · 15128176B · 446106a |
| branch-tree | 983.2 ns · 0B · 0a | 19.01 ns · 0B · 0a | 87.19 ns · 0B · 0a | 11.3× | 624.2 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.35 µs · 95384B · 660a | 15.21 µs · 2464B · 9a | 26.52 µs · 1992B · 196a | 24.54 µs · 2168B · 203a | — | 20.59 µs · 1640B · 219a |
| checked-sum | 5.085 ms · 0B · 0a | 4.7 ms · 0B · 0a | 238.7 µs · 0B · 0a | 21.3× | — | 87.96 µs · 0B · 0a | 15.82 ms · 4090056B · 499991a | — | 31.72 ms · 4780617B · 597520a | 18.21 ms · 3982822B · 497781a | — | 16.1 ms · 1601033B · 200022a |
| closure-counter | 5.187 µs · 64B · 2a | 5.14 µs · 64B · 2a | 931.8 ns · 64B · 2a | 5.57× | — | 40.44 ns · 0B · 0a | 40.96 µs · 92272B · 261a | 12.88 µs · 151B · 3a | 19.31 µs · 1264B · 13a | 80.89 µs · 58312B · 659a | — | 93.17 µs · 35629B · 922a |
| coroutine-gen | 55.72 µs · 128B · 2a | 56.21 µs · 128B · 2a | 55.63 µs · 128B · 2a | 1× | — | 42.14 µs · 208B · 7a | — | 337.2 µs · 149936B · 649a | 611.8 µs · 330649B · 6719a | 203.3 µs · 91800B · 3646a | — | — |
| fannkuch | 657.4 µs · 34608B · 1442a | 622.3 µs · 34608B · 1442a | 217.1 µs · 34608B · 1442a | 3.03× | — | 35.98 µs · 17280B · 720a | 2.075 ms · 456578B · 25621a | 1.548 ms · 443136B · 1460a | 19.38 ms · 14005354B · 164946a | 3.41 ms · 1367678B · 16944a | — | 4.852 ms · 2501424B · 88439a |
| fnv1a64 | 115.5 µs · 16400B · 2049a | 115.6 µs · 16400B · 2049a | 1.149 µs · 16400B · 2049a | 101× | — | 902.4 ns · 0B · 0a | 164.7 µs · 120808B · 3838a | — | 1.509 ms · 608253B · 18475a | 401.4 µs · 162921B · 7429a | — | 153.6 µs · 17282B · 2074a |
| host-call | 470.1 µs · 41752B · 3080a | 473.4 µs · 41752B · 3080a | 473.6 µs · 41752B · 3080a | 0.993× | — | 3.313 µs · 0B · 0a | 184.6 µs · 139264B · 3073a | 136.9 µs · 22536B · 1079a | 828.3 µs · 158048B · 14585a | 109.3 µs · 14920B · 1799a | — | 588.9 µs · 340636B · 9231a |
| i64-wide-fib | 26.92 ms · 2913456B · 364178a | 19.98 ms · 1942304B · 242785a | 680 µs · 16B · 1a | 39.6× | — | 239.1 µs · 0B · 0a | 22.74 µs · 90520B · 52a | — | 160.8 ms · 64193304B · 1942305a | 348.1 ms · 253472576B · 4248840a | — | 134.9 ms · 98686586B · 2138708a |
| indirect-recursive-fib | 971.6 µs · 0B · 0a | 973.6 µs · 0B · 0a | 60.5 µs · 0B · 0a | 16.1× | 99.13 µs · 8B · 1a | 35.02 µs · 0B · 0a | 2.106 ms · 319346B · 28655a | 1.938 ms · 704B · 2a | 2.579 ms · 4680B · 39a | 11.5 ms · 10158198B · 109494a | — | 24.19 ms · 13061288B · 394061a |
| iterative-fib | 889.4 ns · 0B · 0a | 873.1 ns · 0B · 0a | 81.35 ns · 0B · 0a | 10.9× | 85.17 ns · 8B · 1a | 12.48 ns · 0B · 0a | 22.85 µs · 90592B · 61a | 1.143 µs · 160B · 0a | 4.311 µs · 368B · 20a | 6.12 µs · 2448B · 88a | — | 6.173 µs · 944B · 81a |
| mandelbrot | 228.3 µs · 0B · 0a | 190.5 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.3× | — | 6.329 µs · 0B · 0a | 959.3 µs · 292345B · 25008a | 478.7 µs · 169408B · 661a | 8.22 ms · 5558651B · 104191a | 1.532 ms · 324978B · 23643a | — | 1.538 ms · 365397B · 22513a |
| map-churn | 2.405 ms · 786608B · 49a | 2.407 ms · 786608B · 49a | 646.5 µs · 786608B · 49a | 3.72× | — | 684.9 µs · 19024B · 5a | — | 11.53 ms · 7213799B · 6563a | 15.88 ms · 2369293B · 176707a | — | — | 54.96 ms · 24395146B · 725811a |
| map-iter | 3.011 ms · 249040B · 24645a | 3.001 ms · 249040B · 24645a | 2.964 ms · 249040B · 24645a | 1.02× | — | 535.5 µs · 19024B · 5a | — | 12.2 ms · 6177859B · 26325a | 22.45 ms · 13957133B · 201529a | — | — | 6.001 ms · 972937B · 93724a |
| map-ops | 61 µs · 12976B · 4a | 60.91 µs · 12976B · 4a | 11.25 µs · 12976B · 4a | 5.42× | — | 10.82 µs · 4904B · 3a | — | 274 µs · 114328B · 198a | 382.1 µs · 66728B · 4078a | — | — | 1.186 ms · 501520B · 15813a |
| map-string | 6.505 ms · 174184B · 9244a | 6.501 ms · 174184B · 9244a | 2.113 ms · 573968B · 14760a | 3.08× | — | 1.113 ms · 52632B · 2112a | 8.301 ms · 1463605B · 126292a | 9.409 ms · 967110B · 9916a | 16.32 ms · 590600B · 59508a | 8.921 ms · 1037336B · 80210a | — | 9.315 ms · 1281247B · 94104a |
| mat-mul | 310.7 µs · 6216B · 6a | 309.3 µs · 6216B · 6a | 8.407 µs · 6216B · 6a | 37× | — | 5.444 µs · 6144B · 3a | 1.37 ms · 431714B · 34871a | 652.8 µs · 143168B · 478a | 1.203 ms · 61304B · 537a | 1.463 ms · 90712B · 9350a | — | 926.9 µs · 36614B · 6036a |
| n-body | 497.8 µs · 504B · 14a | 413.7 µs · 504B · 14a | 18.58 µs · 504B · 14a | 26.8× | — | 7.358 µs · 0B · 0a | 1.558 ms · 386898B · 35892a | 1.207 ms · 258913B · 2002a | 3.363 ms · 658436B · 81545a | 2.472 ms · 382714B · 34975a | — | 1.774 ms · 445467B · 20669a |
| n-queens | 278.1 µs · 120B · 6a | 328.4 µs · 120B · 6a | 31.32 µs · 120B · 6a | 8.88× | — | 6.019 µs · 0B · 0a | 972.2 µs · 234865B · 17784a | 568.3 µs · 14423B · 63a | 1.104 ms · 7424B · 35a | 1.436 ms · 410345B · 5147a | — | 2.031 ms · 766009B · 33371a |
| naive-checksum | 189.2 µs · 0B · 0a | 108.1 µs · 0B · 0a | 8.763 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 619.6 µs · 235753B · 18206a | 471.8 µs · 174767B · 682a | 914.5 µs · 155640B · 19402a | 810.3 µs · 163817B · 20409a | — | 311 µs · 8977B · 2071a |
| permutation-flips | 104.4 µs · 7680B · 128a | 104.2 µs · 7680B · 128a | 17.19 µs · 7680B · 128a | 6.07× | — | 1.865 ns · 0B · 0a | 571.1 µs · 292857B · 9856a | 233.6 µs · 78808B · 451a | 527.7 µs · 122504B · 765a | 498.2 µs · 111976B · 2368a | — | 1.07 µs · 528B · 13a |
| recursive-fib-20 | 583.1 µs · 0B · 0a | 584.9 µs · 0B · 0a | 47.16 µs · 0B · 0a | 12.4× | 42.76 µs · 8B · 1a | 21.65 µs · 0B · 0a | 1.982 ms · 319346B · 28655a | 2.162 ms · 704B · 2a | 2.992 ms · 4680B · 39a | 11.42 ms · 9807917B · 109494a | — | 11.15 ms · 8302726B · 192848a |
| recursive-fib-35 | 794.2 ms · 0B · 0a | 797 ms · 0B · 0a | 64.05 ms · 0B · 0a | 12.4× | 58.23 ms · 8B · 1a | 29.27 ms · 0B · 0a | 2.596 s · 312797200B · 39088167a | 2.938 s · 971008B · 3793a | 4.069 s · 375360B · 46373a | 15.59 s · 13378018560B · 149349976a | — | — |
| sieve | 15.05 µs · 1048B · 2a | 15.1 µs · 1048B · 2a | 876.6 ns · 1048B · 2a | 17.2× | 1.021 µs · 8B · 1a | 371.7 ns · 0B · 0a | 138 µs · 122504B · 1611a | 50.24 µs · 18416B · 44a | 84.56 µs · 1872B · 25a | 76.14 µs · 5704B · 30a | — | 81.5 µs · 4368B · 795a |
| sort-stress | 388.6 µs · 5136B · 512a | 372.5 µs · 5136B · 512a | 12.74 µs · 5136B · 512a | 30.5× | — | 5.36 µs · 1024B · 2a | 1.314 ms · 270945B · 19965a | 853.4 µs · 36568B · 365a | 1.805 ms · 49104B · 3621a | 1.785 ms · 23448B · 2034a | — | 928 µs · 17475B · 1708a |
| spectral-norm | 426.7 µs · 648B · 6a | 352.5 µs · 648B · 6a | 8.329 µs · 648B · 6a | 51.2× | — | 7.062 µs · 576B · 3a | 2.117 ms · 571371B · 54822a | 1.079 ms · 234784B · 925a | 2.494 ms · 275337B · 33729a | 4.691 ms · 2457134B · 52718a | — | 4.245 ms · 2448002B · 74233a |
| string-build | 617.2 µs · 85408B · 4107a | 606.8 µs · 85408B · 4107a | 557.5 µs · 85408B · 4107a | 1.11× | — | 360.3 µs · 855889B · 5001a | 2.369 ms · 2211274B · 36101a | 2.327 ms · 1078111B · 13859a | 3.129 ms · 1147382B · 26883a | 2.429 ms · 1326243B · 24469a | — | 3.1 ms · 2372780B · 41432a |
| string-compare | 1 ms · 21136B · 1284a | 998.6 µs · 21136B · 1284a | 221.5 µs · 21136B · 1284a | 4.52× | — | 64.95 µs · 9632B · 1585a | 1.704 ms · 296281B · 20528a | 1.139 ms · 59712B · 3431a | 2.337 ms · 50745B · 3848a | 1.791 ms · 209520B · 5520a | — | 2.418 ms · 503612B · 31846a |
| struct-tree-walk | 257 µs · 768B · 8a | 256.5 µs · 768B · 8a | 111.1 µs · 768B · 8a | 2.31× | — | 1.869 ns · 0B · 0a | 640.3 µs · 458378B · 5114a | 1.349 ms · 818512B · 11253a | 1.081 ms · 558960B · 6149a | 3.437 ms · 2570665B · 34797a | — | 1.244 µs · 600B · 17a |
| tail-ping-pong | 21.64 µs · 0B · 0a | 21.54 µs · 0B · 0a | 474.7 ns · 0B · 0a | 45.6× | — | 891 ns · 0B · 0a | 108.2 µs · 106112B · 2001a | 35.19 µs · 21856B · 85a | 110.8 µs · 13984B · 1726a | 120.2 µs · 14280B · 1731a | — | 561.3 µs · 348831B · 9016a |
| tail-sum | 21.66 µs · 0B · 0a | 21.85 µs · 0B · 0a | 667.6 ns · 0B · 0a | 32.4× | — | 302.6 ns · 0B · 0a | 106.5 µs · 106112B · 2001a | 35.34 µs · 21855B · 85a | 110.4 µs · 13984B · 1726a | 120.2 µs · 14280B · 1731a | — | 85.04 µs · 4608B · 1017a |
| typed-array-sum | 5.636 µs · 0B · 0a | 5.67 µs · 0B · 0a | 265 ns · 0B · 0a | 21.3× | 261.8 ns · 8B · 1a | 1.864 ns · 0B · 0a | 44.02 µs · 94208B · 513a | 8.325 µs · 4000B · 15a | 27.74 µs · 2080B · 238a | 17.44 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.3 µs · 18424B · 2046a | 107 µs · 18424B · 2046a | 1.277 µs · 18424B · 2046a | 83.2× | — | 356.2 ns · 0B · 0a | 102.1 µs · 107608B · 2188a | — | 1.01 ms · 447255B · 12736a | 436.2 µs · 199937B · 7772a | — | 103.4 µs · 13545B · 1317a |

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
