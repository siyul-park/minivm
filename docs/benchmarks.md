# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.308 µs · 0B · 0a | 6.308 µs · 0B · 0a | 3.903 µs · 0B · 0a | 1.62× | — | 1.889 µs · 1024B · 128a | 25.83 µs · 96288B · 388a | 13.97 µs · 14376B · 256a | 56.99 µs · 78016B · 770a | 10.55 µs · 5712B · 266a | — | 23.08 µs · 2308B · 276a |
| any-add-fused | 4.641 ms · 0B · 0a | 4.628 ms · 0B · 0a | 117.1 µs · 0B · 0a | 39.6× | — | 31.41 µs · 0B · 0a | — | — | — | — | — | 9.844 ms · 1600912B · 200021a |
| any-add-split | 6.425 ms · 0B · 0a | 4.637 ms · 0B · 0a | 115.2 µs · 0B · 0a | 55.8× | — | 31.4 µs · 0B · 0a | — | — | — | — | — | 9.929 ms · 1600915B · 200021a |
| async-gather | 157.6 µs · 97400B · 429a | 157.1 µs · 97400B · 429a | 161.9 µs · 168104B · 1362a | 0.973× | — | 189 µs · 3381B · 66a | — | 1.362 ms · 7219452B · 3249a | 1.062 ms · 777238B · 9707a | 326.2 µs · 186106B · 4529a | — | 316.7 µs · 60320B · 2660a |
| binary-trees | 1.209 ms · 768B · 8a | 1.206 ms · 768B · 8a | 448.2 µs · 768B · 8a | 2.7× | — | 228.7 µs · 201936B · 8414a | 3.013 ms · 1468184B · 62877a | 8.448 ms · 6995674B · 92703a | 7.071 ms · 5198699B · 69052a | 21.07 ms · 19457603B · 280714a | — | 22.31 ms · 15128174B · 446106a |
| branch-tree | 827.4 ns · 0B · 0a | 15.02 ns · 0B · 0a | 78.66 ns · 0B · 0a | 10.5× | 642.3 ns · 16B · 1a | 109.8 ns · 0B · 0a | 33.52 µs · 95384B · 660a | 11.19 µs · 2464B · 9a | 20.4 µs · 1992B · 196a | 17.21 µs · 2168B · 203a | — | 14.46 µs · 1640B · 219a |
| channel-pingpong | 347.2 µs · 60600B · 2081a | 355 µs · 60600B · 2081a | 436.1 µs · 60600B · 2081a | 0.796× | — | 176 µs · 260B · 3a | — | — | — | — | — | 306 µs · 34963B · 3117a |
| checked-sum | 4.011 ms · 0B · 0a | 3.729 ms · 0B · 0a | 255.2 µs · 0B · 0a | 15.7× | — | 70.36 µs · 0B · 0a | 12.51 ms · 4090060B · 499991a | — | 23.65 ms · 4780619B · 597520a | 12.84 ms · 3982820B · 497781a | — | 11.06 ms · 1600948B · 200022a |
| closure-counter | 4.33 µs · 64B · 2a | 4.327 µs · 64B · 2a | 673.2 ns · 64B · 2a | 6.43× | — | 43.29 ns · 0B · 0a | 30.89 µs · 92272B · 261a | 11.07 µs · 151B · 3a | 14.03 µs · 1264B · 13a | 59.07 µs · 58312B · 659a | — | 68.83 µs · 35628B · 922a |
| coroutine-gen | 41.26 µs · 240B · 3a | 41.37 µs · 240B · 3a | 6.618 µs · 240B · 3a | 6.23× | — | 42.71 µs · 208B · 7a | — | 243.3 µs · 149936B · 649a | 448.4 µs · 330650B · 6719a | 144.7 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 106.5 µs · 672B · 6a | 107.5 µs · 688B · 6a | 36.09 µs · 672B · 6a | 2.95× | — | 90.54 µs · 400B · 13a | — | 538.4 µs · 299928B · 1300a | 2.246 ms · 1822977B · 27767a | 864.5 µs · 772900B · 14463a | — | — |
| fannkuch | 523 µs · 34608B · 1442a | 504 µs · 34608B · 1442a | 125.5 µs · 34608B · 1442a | 4.17× | — | 25.27 µs · 17280B · 720a | 1.577 ms · 456579B · 25621a | 1.196 ms · 443136B · 1460a | 14.84 ms · 14005342B · 164946a | 2.504 ms · 1367677B · 16944a | — | 3.474 ms · 2501415B · 88439a |
| fnv1a64 | 85.16 µs · 16400B · 2049a | 84.77 µs · 16400B · 2049a | 1.131 µs · 16400B · 2049a | 75.3× | — | 953.9 ns · 0B · 0a | 131.3 µs · 120808B · 3838a | — | 1.089 ms · 608280B · 18475a | 268.2 µs · 162921B · 7429a | — | 105.4 µs · 17282B · 2074a |
| host-call | 61.46 µs · 0B · 0a | 61.57 µs · 0B · 0a | 61.66 µs · 0B · 0a | 0.997× | — | 3.516 µs · 0B · 0a | 130.7 µs · 139264B · 3073a | 94.86 µs · 22536B · 1079a | 568.2 µs · 158048B · 14585a | 78.43 µs · 14920B · 1799a | — | 424.3 µs · 340634B · 9231a |
| i64-wide-fib | 18.02 ms · 2913440B · 364178a | 13.98 ms · 1942288B · 242785a | 449.8 µs · 16B · 1a | 40.1× | — | 244.7 µs · 0B · 0a | 20.51 µs · 90520B · 52a | — | 136.7 ms · 64193349B · 1942305a | 258.9 ms · 253472904B · 4248839a | — | 95.07 ms · 98686592B · 2138708a |
| indirect-recursive-fib | 728.9 µs · 0B · 0a | 729.9 µs · 0B · 0a | 44.06 µs · 0B · 0a | 16.5× | 80.43 µs · 8B · 1a | 29.28 µs · 0B · 0a | 1.476 ms · 319346B · 28655a | 1.592 ms · 704B · 2a | 1.801 ms · 4680B · 39a | 8.748 ms · 10158189B · 109494a | — | 18.57 ms · 13061320B · 394061a |
| iterative-fib | 712.3 ns · 0B · 0a | 709.8 ns · 0B · 0a | 68.68 ns · 0B · 0a | 10.4× | 76.58 ns · 8B · 1a | 12.22 ns · 0B · 0a | 19.7 µs · 90592B · 61a | 880.3 ns · 160B · 0a | 3.392 µs · 368B · 20a | 4.505 µs · 2448B · 88a | — | 4.274 µs · 944B · 81a |
| mandelbrot | 191.4 µs · 0B · 0a | 158 µs · 0B · 0a | 10.53 µs · 0B · 0a | 18.2× | — | 6.341 µs · 0B · 0a | 739.9 µs · 292345B · 25008a | 371.7 µs · 169408B · 661a | 6.13 ms · 5558670B · 104191a | 1.102 ms · 324978B · 23643a | — | 975.3 µs · 365395B · 22513a |
| map-churn | 1.941 ms · 786608B · 49a | 1.937 ms · 786608B · 49a | 548.3 µs · 786608B · 49a | 3.54× | — | 534.9 µs · 19024B · 5a | — | 9.118 ms · 7213786B · 6563a | 11.43 ms · 2369297B · 176707a | — | — | 38.78 ms · 24395124B · 725811a |
| map-items | 1.845 ms · 163232B · 4228a | 1.819 ms · 163232B · 4228a | 586.9 µs · 169984B · 4580a | 3.14× | — | 278.8 µs · 57584B · 929a | 5.071 ms · 4080458B · 69972a | — | 72.17 ms · 82246916B · 954372a | 6.118 ms · 3412833B · 134876a | — | 4.995 ms · 1747170B · 139270a |
| map-iter | 1.36 ms · 58320B · 101a | 1.359 ms · 58320B · 101a | 210.2 µs · 58320B · 101a | 6.47× | — | 391.5 µs · 19024B · 5a | — | 9.328 ms · 6177884B · 26325a | 16.03 ms · 13957105B · 201529a | — | — | 4.408 ms · 972920B · 93724a |
| map-ops | 51.37 µs · 12976B · 4a | 50.77 µs · 12976B · 4a | 10.24 µs · 12976B · 4a | 5.02× | — | 8.537 µs · 4904B · 3a | — | 209.5 µs · 114328B · 198a | 282.8 µs · 66728B · 4078a | — | — | 833.5 µs · 501516B · 15813a |
| map-string | 4.949 ms · 174184B · 9244a | 4.943 ms · 174184B · 9244a | 1.449 ms · 593104B · 12534a | 3.42× | — | 842.6 µs · 52632B · 2112a | 6.526 ms · 1463605B · 126292a | 7.44 ms · 967080B · 9916a | 12.09 ms · 590598B · 59508a | 6.323 ms · 1037297B · 80209a | — | 6.685 ms · 1281190B · 94103a |
| mat-mul | 246.6 µs · 6216B · 6a | 246.3 µs · 6216B · 6a | 7.279 µs · 6216B · 6a | 33.9× | — | 4.937 µs · 6144B · 3a | 1.031 ms · 431715B · 34871a | 497.7 µs · 143168B · 478a | 905 µs · 61304B · 537a | 1.036 ms · 90712B · 9350a | — | 614.3 µs · 36612B · 6036a |
| n-body | 398.4 µs · 504B · 14a | 333.3 µs · 504B · 14a | 14.14 µs · 504B · 14a | 28.2× | — | 5.804 µs · 0B · 0a | 1.11 ms · 386898B · 35892a | 853.9 µs · 258913B · 2002a | 2.593 ms · 658437B · 81545a | 1.743 ms · 382714B · 34975a | — | 1.187 ms · 445462B · 20669a |
| n-queens | 230.1 µs · 120B · 6a | 258.6 µs · 120B · 6a | 22.54 µs · 120B · 6a | 10.2× | — | 4.289 µs · 0B · 0a | 743.3 µs · 234865B · 17784a | 433.4 µs · 14423B · 63a | 853.4 µs · 7424B · 35a | 1.073 ms · 410347B · 5147a | — | 1.422 ms · 765999B · 33371a |
| naive-checksum | 162.9 µs · 0B · 0a | 95.39 µs · 0B · 0a | 10.13 µs · 0B · 0a | 16.1× | — | 2.575 µs · 0B · 0a | 468.8 µs · 235753B · 18206a | 393.4 µs · 174768B · 682a | 643 µs · 155641B · 19402a | 582 µs · 163817B · 20409a | — | 228.2 µs · 8976B · 2071a |
| parallel-fanout | 2.008 ms · 30280B · 461a | 2.024 ms · 30280B · 461a | 368 µs · 30224B · 459a | 5.46× | — | 271.3 µs · 432B · 10a | 31.83 ms · 10262772B · 1271576a | 24.62 ms · 12562176B · 49071a | 39.13 ms · 10460906B · 1307575a | 33.97 ms · 10461934B · 1307592a | — | 7.403 ms · 1056120B · 262413a |
| permutation-flips | 85.53 µs · 7680B · 128a | 86.06 µs · 7680B · 128a | 13.12 µs · 7680B · 128a | 6.52× | — | 2.057 ns · 0B · 0a | 421.3 µs · 292857B · 9856a | 178 µs · 78808B · 451a | 399.3 µs · 122504B · 765a | 374.4 µs · 111976B · 2368a | — | 760.5 ns · 528B · 13a |
| recursive-fib-20 | 427.4 µs · 0B · 0a | 441.6 µs · 0B · 0a | 31.43 µs · 0B · 0a | 13.6× | 43.15 µs · 8B · 1a | 22.38 µs · 0B · 0a | 1.423 ms · 319345B · 28655a | 1.603 ms · 704B · 2a | 2.028 ms · 4680B · 39a | 8.515 ms · 9807913B · 109494a | — | 8.129 ms · 8302648B · 192847a |
| recursive-fib-35 | 581.7 ms · 0B · 0a | 594.6 ms · 0B · 0a | 42.23 ms · 0B · 0a | 13.8× | 58.83 ms · 8B · 1a | 30.75 ms · 0B · 0a | 1.888 s · 312797360B · 39088167a | 2.192 s · 971008B · 3793a | 2.761 s · 375360B · 46373a | 11.61 s · 13378022656B · 149349989a | — | — |
| sieve | 12.21 µs · 1048B · 2a | 12.16 µs · 1048B · 2a | 711.4 ns · 1048B · 2a | 17.2× | 708.9 ns · 8B · 1a | 287.6 ns · 0B · 0a | 100.5 µs · 122504B · 1611a | 39.18 µs · 18416B · 44a | 64.04 µs · 1872B · 25a | 56.43 µs · 5704B · 30a | — | 56.37 µs · 4368B · 795a |
| sort-stress | 319.9 µs · 5136B · 512a | 303.8 µs · 5136B · 512a | 9.372 µs · 5136B · 512a | 34.1× | — | 4.188 µs · 1024B · 2a | 991.8 µs · 270945B · 19965a | 658.9 µs · 36568B · 365a | 1.253 ms · 49104B · 3621a | 1.304 ms · 23448B · 2034a | — | 667 µs · 17475B · 1708a |
| spectral-norm | 338.6 µs · 648B · 6a | 287 µs · 648B · 6a | 8.693 µs · 648B · 6a | 39× | — | 3.918 µs · 576B · 3a | 1.497 ms · 571371B · 54822a | 838.9 µs · 234784B · 925a | 1.888 ms · 275337B · 33729a | 3.438 ms · 2457139B · 52718a | — | 2.987 ms · 2448012B · 74233a |
| string-build | 466.7 µs · 85408B · 4107a | 459.9 µs · 85408B · 4107a | 358.7 µs · 85408B · 4107a | 1.3× | — | 286.6 µs · 855889B · 5001a | 1.75 ms · 2211274B · 36101a | 1.7 ms · 1078111B · 13859a | 2.377 ms · 1147383B · 26883a | 1.776 ms · 1326243B · 24469a | — | 2.146 ms · 2372764B · 41432a |
| string-compare | 784.6 µs · 21136B · 1284a | 782.7 µs · 21136B · 1284a | 146 µs · 21136B · 1284a | 5.38× | — | 53.43 µs · 9632B · 1585a | 1.28 ms · 296281B · 20528a | 861.1 µs · 59711B · 3431a | 1.776 ms · 50744B · 3848a | 1.337 ms · 209521B · 5520a | — | 1.59 ms · 503606B · 31846a |
| struct-tree-walk | 177.9 µs · 768B · 8a | 179.3 µs · 768B · 8a | 81.02 µs · 768B · 8a | 2.2× | — | 2.089 ns · 0B · 0a | 530.4 µs · 458378B · 5114a | 1.105 ms · 818512B · 11253a | 860.5 µs · 558962B · 6149a | 2.615 ms · 2570667B · 34797a | — | 875.5 ns · 600B · 17a |
| tail-ping-pong | 16.86 µs · 0B · 0a | 16.89 µs · 0B · 0a | 409.7 ns · 0B · 0a | 41.1× | — | 788.2 ns · 0B · 0a | 81.58 µs · 106112B · 2001a | 26.52 µs · 21856B · 85a | 86.78 µs · 13984B · 1726a | 91.13 µs · 14280B · 1731a | — | 388.7 µs · 348832B · 9016a |
| tail-sum | 16.85 µs · 0B · 0a | 17.58 µs · 0B · 0a | 578 ns · 0B · 0a | 29.1× | — | 325.4 ns · 0B · 0a | 82.52 µs · 106112B · 2001a | 26.58 µs · 21856B · 85a | 82.98 µs · 13984B · 1726a | 90.19 µs · 14280B · 1731a | — | 58.47 µs · 4608B · 1017a |
| typed-array-sum | 4.52 µs · 0B · 0a | 4.512 µs · 0B · 0a | 236 ns · 0B · 0a | 19.2× | 186.9 ns · 8B · 1a | 2.064 ns · 0B · 0a | 33.2 µs · 94208B · 513a | 6.15 µs · 4000B · 15a | 19.76 µs · 2080B · 238a | 13.22 µs · 2496B · 246a | — | — |
| xorshift-i64 | 75.05 µs · 18424B · 2046a | 75.04 µs · 18424B · 2046a | 1.157 µs · 18424B · 2046a | 64.9× | — | 354.2 ns · 0B · 0a | 77.03 µs · 107608B · 2188a | — | 715.6 µs · 447262B · 12735a | 297 µs · 199938B · 7772a | — | 68 µs · 13545B · 1317a |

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
