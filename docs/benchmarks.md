# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.535 µs · 0B · 0a | 8.543 µs · 0B · 0a | 5.251 µs · 0B · 0a | 1.63× | — | 2.163 µs · 1024B · 128a | 37.77 µs · 96288B · 388a | 17.52 µs · 14375B · 256a | 72.51 µs · 78016B · 770a | 14.31 µs · 5712B · 266a | — | 30.78 µs · 2308B · 276a |
| any-add-fused | 5.872 ms · 0B · 0a | 5.896 ms · 0B · 0a | 144.8 µs · 0B · 0a | 40.5× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.63 ms · 1600925B · 200021a |
| any-add-split | 8.395 ms · 0B · 0a | 5.894 ms · 0B · 0a | 147.2 µs · 0B · 0a | 57× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.58 ms · 1600986B · 200021a |
| async-gather | 220.3 µs · 106696B · 1143a | 220.7 µs · 106696B · 1143a | 221.7 µs · 165520B · 1796a | 0.993× | — | 217.2 µs · 3383B · 66a | — | 1.941 ms · 7219451B · 3249a | 1.389 ms · 777237B · 9707a | 431.8 µs · 186106B · 4529a | — | — |
| binary-trees | 1.771 ms · 768B · 8a | 1.776 ms · 768B · 8a | 608.9 µs · 768B · 8a | 2.91× | — | 305.2 µs · 201936B · 8414a | 3.89 ms · 1468185B · 62877a | 10.46 ms · 6995676B · 92703a | 9.156 ms · 5198702B · 69052a | 27.62 ms · 19457594B · 280714a | — | 28.1 ms · 15128185B · 446106a |
| branch-tree | 1.035 µs · 0B · 0a | 19.1 ns · 0B · 0a | 103.1 ns · 0B · 0a | 10× | 625.6 ns · 16B · 1a | 160.4 ns · 0B · 0a | 46.2 µs · 95384B · 660a | 15.22 µs · 2464B · 9a | 26.87 µs · 1992B · 196a | 24.61 µs · 2168B · 203a | — | 20.75 µs · 1640B · 219a |
| channel-pingpong | 546.4 µs · 133984B · 5168a | 539.5 µs · 133984B · 5168a | 566.7 µs · 133984B · 5168a | 0.964× | — | 187.5 µs · 264B · 3a | — | — | — | — | — | 403.1 µs · 34963B · 3117a |
| checked-sum | 5.336 ms · 0B · 0a | 4.966 ms · 0B · 0a | 238.9 µs · 0B · 0a | 22.3× | — | 87.95 µs · 0B · 0a | 15.65 ms · 4090054B · 499991a | — | 31.73 ms · 4780617B · 597520a | 17.75 ms · 3982819B · 497781a | — | 16.18 ms · 1600948B · 200021a |
| closure-counter | 5.374 µs · 64B · 2a | 5.333 µs · 64B · 2a | 907.5 ns · 64B · 2a | 5.92× | — | 40.11 ns · 0B · 0a | 41.21 µs · 92272B · 261a | 12.86 µs · 151B · 3a | 19.25 µs · 1264B · 13a | 83.45 µs · 58312B · 659a | — | 88.16 µs · 35628B · 922a |
| coroutine-gen | 56.12 µs · 240B · 3a | 56.22 µs · 240B · 3a | 9.688 µs · 240B · 3a | 5.79× | — | 42.73 µs · 208B · 7a | — | 332.9 µs · 149936B · 649a | 615.9 µs · 330649B · 6719a | 204.6 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.8 µs · 672B · 6a | 151.8 µs · 688B · 6a | 48.33 µs · 672B · 6a | 3.1× | — | 86.41 µs · 400B · 13a | — | 758.2 µs · 299928B · 1300a | 3.096 ms · 1822977B · 27767a | 1.222 ms · 772901B · 14463a | — | — |
| fannkuch | 674 µs · 34608B · 1442a | 638.6 µs · 34608B · 1442a | 181.7 µs · 34608B · 1442a | 3.71× | — | 36.6 µs · 17280B · 720a | 2.038 ms · 456578B · 25621a | 1.561 ms · 443135B · 1460a | 20.41 ms · 14005347B · 164946a | 3.429 ms · 1367678B · 16944a | — | 4.783 ms · 2501442B · 88439a |
| fnv1a64 | 113.4 µs · 16400B · 2049a | 113.1 µs · 16400B · 2049a | 1.139 µs · 16400B · 2049a | 99.6× | — | 902.7 ns · 0B · 0a | 165.5 µs · 120808B · 3838a | — | 1.475 ms · 608272B · 18475a | 400.7 µs · 162921B · 7429a | — | 153.9 µs · 17282B · 2074a |
| host-call | 80.34 µs · 0B · 0a | 80.35 µs · 0B · 0a | 80.36 µs · 0B · 0a | 1× | — | 3.313 µs · 0B · 0a | 198.5 µs · 139264B · 3073a | 129.7 µs · 22536B · 1079a | 794.6 µs · 158048B · 14585a | 105.6 µs · 14920B · 1799a | — | 555.9 µs · 340640B · 9231a |
| i64-wide-fib | 26.66 ms · 2913456B · 364178a | 20.01 ms · 1942304B · 242785a | 680.9 µs · 16B · 1a | 39.1× | — | 239 µs · 0B · 0a | 24.61 µs · 90520B · 52a | — | 159 ms · 64193392B · 1942305a | 358.8 ms · 253472880B · 4248840a | — | 126.7 ms · 98686629B · 2138708a |
| indirect-recursive-fib | 1.007 ms · 0B · 0a | 1.024 ms · 0B · 0a | 60.53 µs · 0B · 0a | 16.6× | 108.4 µs · 8B · 1a | 35.21 µs · 0B · 0a | 2.069 ms · 319345B · 28655a | 1.948 ms · 703B · 2a | 2.55 ms · 4680B · 39a | 12.03 ms · 10158181B · 109494a | — | 23.99 ms · 13061293B · 394061a |
| iterative-fib | 935 ns · 0B · 0a | 928.1 ns · 0B · 0a | 92.98 ns · 0B · 0a | 10.1× | 84.46 ns · 8B · 1a | 11.91 ns · 0B · 0a | 23.02 µs · 90592B · 61a | 1.158 µs · 160B · 0a | 4.242 µs · 368B · 20a | 6.246 µs · 2448B · 88a | — | 6.159 µs · 944B · 81a |
| mandelbrot | 236.8 µs · 0B · 0a | 197.2 µs · 0B · 0a | 11.29 µs · 0B · 0a | 21× | — | 6.33 µs · 0B · 0a | 970 µs · 292345B · 25008a | 485.9 µs · 169408B · 661a | 8.484 ms · 5558660B · 104191a | 1.479 ms · 324979B · 23643a | — | 1.532 ms · 365406B · 22513a |
| map-churn | 2.516 ms · 786608B · 49a | 2.522 ms · 786608B · 49a | 655.7 µs · 786608B · 49a | 3.84× | — | 689 µs · 19024B · 5a | — | 11.62 ms · 7213826B · 6564a | 15.54 ms · 2369307B · 176707a | — | — | 51.11 ms · 24395141B · 725811a |
| map-items | 2.466 ms · 163232B · 4228a | 2.465 ms · 163232B · 4228a | 832.4 µs · 169984B · 4580a | 2.96× | — | 349.9 µs · 57584B · 929a | 6.596 ms · 4080457B · 69972a | — | 103.2 ms · 82246941B · 954372a | 7.389 ms · 3412839B · 134877a | — | 7.247 ms · 1747180B · 139270a |
| map-iter | 1.937 ms · 58320B · 101a | 1.929 ms · 58320B · 101a | 277.7 µs · 58320B · 101a | 6.98× | — | 535.8 µs · 19024B · 5a | — | 12.55 ms · 6177866B · 26325a | 23.63 ms · 13957134B · 201529a | — | — | 5.982 ms · 972945B · 93724a |
| map-ops | 64.36 µs · 12976B · 4a | 64.42 µs · 12976B · 4a | 12.39 µs · 12976B · 4a | 5.19× | — | 11.42 µs · 4904B · 3a | — | 283.2 µs · 114328B · 198a | 386.4 µs · 66728B · 4078a | — | — | 1.097 ms · 501518B · 15813a |
| map-string | 6.648 ms · 174184B · 9244a | 6.714 ms · 174184B · 9244a | 1.986 ms · 402704B · 10071a | 3.35× | — | 1.119 ms · 52632B · 2112a | 8.319 ms · 1463606B · 126292a | 9.571 ms · 967178B · 9917a | 16.29 ms · 590599B · 59508a | 8.865 ms · 1037306B · 80209a | — | 9.319 ms · 1281233B · 94104a |
| mat-mul | 347.5 µs · 6216B · 6a | 325.3 µs · 6216B · 6a | 9.121 µs · 6216B · 6a | 38.1× | — | 5.821 µs · 6144B · 3a | 1.369 ms · 431714B · 34871a | 667.6 µs · 143168B · 478a | 1.226 ms · 61304B · 537a | 1.465 ms · 90712B · 9350a | — | 923.9 µs · 36615B · 6036a |
| n-body | 513.7 µs · 504B · 14a | 430.5 µs · 504B · 14a | 18.62 µs · 504B · 14a | 27.6× | — | 7.35 µs · 0B · 0a | 1.513 ms · 386898B · 35892a | 1.223 ms · 258913B · 2002a | 3.357 ms · 658435B · 81545a | 2.408 ms · 382714B · 34975a | — | 1.748 ms · 445464B · 20669a |
| n-queens | 288.5 µs · 120B · 6a | 332 µs · 120B · 6a | 31.27 µs · 120B · 6a | 9.23× | — | 6.019 µs · 0B · 0a | 942.5 µs · 234865B · 17784a | 570 µs · 14423B · 63a | 1.108 ms · 7424B · 35a | 1.455 ms · 410346B · 5147a | — | 2.031 ms · 766002B · 33371a |
| naive-checksum | 195.3 µs · 0B · 0a | 112.1 µs · 0B · 0a | 8.701 µs · 0B · 0a | 22.5× | — | 2.759 µs · 0B · 0a | 616.6 µs · 235753B · 18206a | 481.7 µs · 174768B · 682a | 860.7 µs · 155641B · 19402a | 780.6 µs · 163817B · 20409a | — | 313 µs · 8977B · 2071a |
| permutation-flips | 106.4 µs · 7680B · 128a | 106.4 µs · 7680B · 128a | 15.84 µs · 7680B · 128a | 6.72× | — | 1.864 ns · 0B · 0a | 578 µs · 292858B · 9856a | 237.4 µs · 78808B · 451a | 540.6 µs · 122504B · 765a | 497.7 µs · 111976B · 2368a | — | 999.8 ns · 528B · 13a |
| recursive-fib-20 | 609.1 µs · 0B · 0a | 620 µs · 0B · 0a | 47.45 µs · 0B · 0a | 12.8× | 42.74 µs · 8B · 1a | 21.49 µs · 0B · 0a | 1.956 ms · 319345B · 28655a | 2.16 ms · 704B · 2a | 2.974 ms · 4680B · 39a | 11.84 ms · 9807907B · 109494a | — | 10.59 ms · 8302680B · 192847a |
| recursive-fib-35 | 822.4 ms · 0B · 0a | 838.6 ms · 0B · 0a | 64.42 ms · 0B · 0a | 12.8× | 58.22 ms · 8B · 1a | 29.43 ms · 0B · 0a | 2.572 s · 312797600B · 39088169a | 2.989 s · 971008B · 3793a | 4.047 s · 375376B · 46373a | 16.05 s · 13378022656B · 149350012a | — | — |
| sieve | 15.64 µs · 1048B · 2a | 15.63 µs · 1048B · 2a | 949 ns · 1048B · 2a | 16.5× | 1.033 µs · 8B · 1a | 350.9 ns · 0B · 0a | 142.5 µs · 122504B · 1611a | 50.98 µs · 18416B · 44a | 84.18 µs · 1872B · 25a | 76.75 µs · 5704B · 30a | — | 81.72 µs · 4368B · 795a |
| sort-stress | 394.4 µs · 5136B · 512a | 377.9 µs · 5136B · 512a | 12.67 µs · 5136B · 512a | 31.1× | — | 5.827 µs · 1024B · 2a | 1.279 ms · 270945B · 19965a | 849.8 µs · 36568B · 365a | 1.792 ms · 49104B · 3621a | 1.774 ms · 23448B · 2034a | — | 924 µs · 17474B · 1708a |
| spectral-norm | 440.2 µs · 648B · 6a | 356.7 µs · 648B · 6a | 8.248 µs · 648B · 6a | 53.4× | — | 7.042 µs · 576B · 3a | 2.046 ms · 571370B · 54822a | 1.116 ms · 234784B · 925a | 2.476 ms · 275338B · 33729a | 4.766 ms · 2457140B · 52718a | — | 4.123 ms · 2448007B · 74233a |
| string-build | 621.7 µs · 85408B · 4107a | 603.8 µs · 85408B · 4107a | 508 µs · 85408B · 4107a | 1.22× | — | 373.9 µs · 855889B · 5001a | 2.502 ms · 2211272B · 36101a | 2.408 ms · 1078110B · 13859a | 3.239 ms · 1147384B · 26883a | 2.553 ms · 1326244B · 24469a | — | 3.112 ms · 2372773B · 41432a |
| string-compare | 1.11 ms · 21136B · 1284a | 1.03 ms · 21136B · 1284a | 201.9 µs · 21136B · 1284a | 5.5× | — | 62.36 µs · 9632B · 1585a | 1.683 ms · 296283B · 20528a | 1.131 ms · 59712B · 3431a | 2.327 ms · 50744B · 3848a | 1.81 ms · 209521B · 5520a | — | 2.359 ms · 503614B · 31846a |
| struct-tree-walk | 265.9 µs · 768B · 8a | 265.7 µs · 768B · 8a | 111.2 µs · 768B · 8a | 2.39× | — | 1.864 ns · 0B · 0a | 657.3 µs · 458379B · 5114a | 1.391 ms · 818513B · 11253a | 1.092 ms · 558962B · 6149a | 3.448 ms · 2570665B · 34797a | — | 1.169 µs · 600B · 17a |
| tail-ping-pong | 22.09 µs · 0B · 0a | 22.18 µs · 0B · 0a | 458.8 ns · 0B · 0a | 48.1× | — | 891.3 ns · 0B · 0a | 110.5 µs · 106112B · 2001a | 35.69 µs · 21856B · 85a | 111.1 µs · 13984B · 1726a | 116.5 µs · 14280B · 1731a | — | 542.9 µs · 348832B · 9016a |
| tail-sum | 22.11 µs · 0B · 0a | 22.1 µs · 0B · 0a | 660.7 ns · 0B · 0a | 33.5× | — | 300.9 ns · 0B · 0a | 112 µs · 106112B · 2001a | 35.62 µs · 21856B · 85a | 111.1 µs · 13984B · 1726a | 115.3 µs · 14280B · 1731a | — | 84.79 µs · 4608B · 1017a |
| typed-array-sum | 5.865 µs · 0B · 0a | 5.894 µs · 0B · 0a | 288.7 ns · 0B · 0a | 20.3× | 264.9 ns · 8B · 1a | 1.87 ns · 0B · 0a | 44.52 µs · 94208B · 513a | 8.346 µs · 4000B · 15a | 27.09 µs · 2080B · 238a | 17.3 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.8 µs · 18424B · 2046a | 104.5 µs · 18424B · 2046a | 1.362 µs · 18424B · 2046a | 77.7× | — | 360.3 ns · 0B · 0a | 104 µs · 107608B · 2188a | — | 1.02 ms · 447270B · 12736a | 439.7 µs · 199938B · 7772a | — | 101.8 µs · 13545B · 1317a |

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
